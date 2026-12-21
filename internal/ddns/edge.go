package ddns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	esa "github.com/alibabacloud-go/esa-20240910/v2/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tc "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/http"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
)

// Scoped to a single task run. Never share site IDs or origin snapshots across accounts.
type edgeProvider struct {
	name         string
	sites        map[string]edgeSite
	origins      map[string]*edgeOrigin
	choices      map[string]OriginChoice
	discovered   bool
	discoveryErr error
}
type edgeSite struct {
	ZoneId string
	SiteId int64
}
type edgeOrigin struct {
	ips  []string
	save func(context.Context, string) error
}

func IsEdgeProvider(name string) bool {
	return name == "esa" || name == "edgeone"
}

func newEdgeProvider(name string) *edgeProvider {
	return &edgeProvider{name: name, sites: make(map[string]edgeSite), origins: make(map[string]*edgeOrigin)}
}
func (p *edgeProvider) Name() string { return p.name }
func (p *edgeProvider) Verify(ctx context.Context, c Credentials) error {
	return p.discover(ctx, c)
}

type params = map[string]any

func filterEdge(name, value string) []params {
	return []params{{"Name": name, "Values": []string{value}}}
}
func teo(ctx context.Context, c Credentials, action string, in params, out any) error {
	client := new(common.Client).Init("").WithCredential(common.NewCredential(c.Token, c.Secret)).WithProfile(profile.NewClientProfile())
	req := tc.NewCommonRequest("teo", "2022-09-01", action)
	req.SetContext(ctx)
	if err := req.SetActionParameters(in); err != nil {
		return err
	}
	resp := tc.NewCommonResponse()
	if err := client.Send(req, resp); err != nil {
		return fmt.Errorf("EdgeOne %s 失败，请检查权限和源站配置", action)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(resp.GetBody(), &struct{ Response any }{out})
}
func esaClient(c Credentials) (*esa.Client, error) {
	return esa.NewClient(&openapi.Config{AccessKeyId: &c.Token, AccessKeySecret: &c.Secret, Endpoint: dara.String("esa.cn-hangzhou.aliyuncs.com"), ConnectTimeout: dara.Int(5000), ReadTimeout: dara.Int(10000)})
}
func (p *edgeProvider) HasZone(ctx context.Context, c Credentials, z string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if s, ok := p.sites[z]; ok {
		return s != (edgeSite{}), nil
	}
	var site edgeSite
	if p.name == "edgeone" {
		in := params{}
		if z != "" {
			in["Filters"] = filterEdge("zone-name", z)
		}
		var res struct {
			Zones []struct{ ZoneName, ZoneId string }
		}
		if err := teo(ctx, c, "DescribeZones", in, &res); err != nil {
			return false, err
		}
		for _, v := range res.Zones {
			if strings.EqualFold(v.ZoneName, z) && v.ZoneId != "" {
				if site.ZoneId != "" {
					return false, errors.New("存在多个同名 EdgeOne 站点")
				}
				site.ZoneId = v.ZoneId
			}
		}
	} else {
		client, err := esaClient(c)
		if err != nil {
			return false, errors.New("ESA 客户端初始化失败")
		}
		req := &esa.ListSitesRequest{}
		if z != "" {
			req.SiteName = &z
		}
		res, err := client.ListSites(req)
		if err != nil || res == nil || res.Body == nil {
			return false, errors.New("ESA ListSites 失败，请检查凭据和权限")
		}
		for _, v := range res.Body.Sites {
			if strings.EqualFold(dara.StringValue(v.SiteName), z) && v.SiteId != nil {
				if site.SiteId != 0 {
					return false, errors.New("存在多个同名 ESA 站点")
				}
				site.SiteId = *v.SiteId
			}
		}
	}
	p.sites[z] = site
	return site != (edgeSite{}), nil
}
// The same complete inventory serves discovery, validation and synchronization.
func (p *edgeProvider) discover(ctx context.Context, c Credentials) error {
	if p.discovered {
		return p.discoveryErr
	}
	p.discovered = true
	p.choices = make(map[string]OriginChoice)
	if p.name == "edgeone" {
		p.discoveryErr = listEdgeOne(ctx, c, p.choices, p.origins)
	} else {
		p.discoveryErr = listESA(ctx, c, p.choices, p.origins)
	}
	return p.discoveryErr
}

func (p *edgeProvider) load(ctx context.Context, c Credentials, _ string, name string) (*edgeOrigin, error) {
	name = normalizeOriginName(name)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Tests and subsequent writes reuse the already selected record.
	if !p.discovered && p.origins[name] != nil {
		return p.origins[name], nil
	}
	if err := p.discover(ctx, c); err != nil {
		return nil, err
	}
	choice, ok := p.choices[name]
	if !ok {
		label := "ESA"
		if p.name == "edgeone" {
			label = "EdgeOne"
		}
		return nil, fmt.Errorf("未在当前 %s 账户的站点中找到加速域名 %s，请检查站点、代理记录和读取权限", label, name)
	}
	if choice.Reason != "" {
		return nil, errors.New(choice.Reason)
	}
	if o := p.origins[name]; o != nil {
		return o, nil
	}
	return nil, errors.New("未找到可安全同步的源站")
}

func (o *edgeOrigin) address(kind string) (int, string, error) {
	index := -1
	var current string
	for i, s := range o.ips {
		ip, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil || ip.Zone() != "" {
			return -1, "", errors.New("仅支持直接配置的 IP 源站")
		}
		if index < 0 && ip.Is4() == (kind == "A") {
			index, current = i, ip.String()
		}
	}
	return index, current, nil
}
func (p *edgeProvider) GetRecordIP(ctx context.Context, c Credentials, z, r, k string) (string, error) {
	o, err := p.load(ctx, c, z, joinDomainLine(z, r))
	if err != nil {
		return "", err
	}
	_, ip, err := o.address(k)
	return ip, err
}
func (p *edgeProvider) UpdateRecord(ctx context.Context, c Credentials, z, r, k, value string) error {
	ip, err := netip.ParseAddr(value)
	if err != nil || ip.Is4() != (k == "A") {
		return errors.New("源站地址类型错误")
	}
	o, err := p.load(ctx, c, z, joinDomainLine(z, r))
	if err != nil {
		return err
	}
	i, old, err := o.address(k)
	if err != nil || old == ip.String() {
		return err
	}
	next := append([]string(nil), o.ips...)
	if i < 0 {
		return errors.New("源站未配置该地址类型，不会自动增加源站")
	}
	next[i] = value
	if err := o.save(ctx, strings.Join(next, ",")); err != nil {
		return err
	}
	o.ips = next
	return nil
}

// sourceAddresses returns both existing address families, irrespective of task flags.
func (p *edgeProvider) sourceAddresses(ctx context.Context, c Credentials, zone, record string) (string, string, error) {
	o, err := p.load(ctx, c, zone, joinDomainLine(zone, record))
	if err != nil {
		return "", "", err
	}
	_, v4, err := o.address("A")
	if err != nil {
		return "", "", err
	}
	_, v6, err := o.address("AAAA")
	return v4, v6, err
}

func unchangedOrigin(cfg Config, name, v4, v6 string) (DomainRecord, bool) {
	for _, r := range cfg.DomainRecords {
		if !strings.EqualFold(name, r.Domain) || !r.OriginKnown || (r.Status != "ok" && r.Status != "unchanged") {
			continue
		}
		syncV4, syncV6 := cfg.IPv4Enabled && r.IPv4 != "", cfg.IPv6Enabled && r.IPv6 != ""
		if (syncV4 || syncV6) && (!syncV4 || v4 != "" && v4 == r.IPv4) && (!syncV6 || v6 != "" && v6 == r.IPv6) {
			r.Status = "unchanged"
			r.Message = "源站地址未变化"
			return r, true
		}
	}
	return DomainRecord{}, false
}
