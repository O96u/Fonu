package ddns

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"strings"

	esa "github.com/alibabacloud-go/esa-20240910/v2/client"
	"github.com/alibabacloud-go/tea/dara"
)

type OriginChoice struct {
	Domain string `json:"domain"`
	IP     string `json:"ip"`
	IPv4   bool   `json:"ipv4"`
	IPv6   bool   `json:"ipv6"`
	Reason string `json:"reason,omitempty"`
}

func (s *Service) TestWithOrigins(ctx context.Context, in TestInput) ([]OriginChoice, error) {
	if in.Provider != "edgeone" && in.Provider != "esa" {
		return nil, s.Test(ctx, in)
	}
	c := CredentialsFromSave(SaveInput{Provider: in.Provider, APIToken: in.APIToken, APISecret: in.APISecret})
	if c.Token == "" && c.Secret == "" && in.ConfigID > 0 {
		cfg, err := s.store.GetByID(ctx, in.ConfigID)
		if err != nil {
			return nil, err
		}
		if cfg.Provider != in.Provider {
			return nil, errors.New("切换平台后请重新填写凭据")
		}
		c, err = s.loadCredentialsByID(ctx, in.ConfigID)
		if err != nil {
			return nil, err
		}
	}
	if err := c.Validate(in.Provider); err != nil {
		return nil, err
	}
	choices := map[string]OriginChoice{}
	var err error
	if in.Provider == "edgeone" {
		err = listEdgeOne(ctx, c, choices)
	} else {
		err = listESA(ctx, c, choices)
	}
	if err != nil {
		return nil, err
	}
	result := make([]OriginChoice, 0, len(choices))
	for _, choice := range choices {
		result = append(result, choice)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Domain < result[j].Domain })
	return result, nil
}

func addChoice(out map[string]OriginChoice, name, value, reason string) {
	name = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(name, ".")))
	if name == "" {
		return
	}
	choice := OriginChoice{Domain: name, IP: value, Reason: reason}
	if reason == "" {
		for _, raw := range strings.Split(value, ",") {
			ip, err := netip.ParseAddr(strings.TrimSpace(raw))
			if err != nil || ip.Zone() != "" {
				choice.Reason = "仅支持直接 IP 源站"
				break
			}
			if ip.Is4() {
				choice.IPv4 = true
			} else {
				choice.IPv6 = true
			}
		}
	}
	if _, exists := out[name]; exists {
		choice.Reason = "存在多个同名源站，无法安全选择"
	}
	if choice.Reason != "" {
		choice.IPv4, choice.IPv6 = false, false
	}
	out[name] = choice
}

func listEdgeOne(ctx context.Context, c Credentials, out map[string]OriginChoice) error {
	for offset := 0; ; {
		var sites struct {
			TotalCount int
			Zones      []struct{ ZoneId string }
		}
		if err := teo(ctx, c, "DescribeZones", params{"Offset": offset, "Limit": 50}, &sites); err != nil {
			return err
		}
		for _, z := range sites.Zones {
			for start := 0; ; {
				var page struct {
					TotalCount          int
					AccelerationDomains []struct {
						DomainName, ZoneId string
						OriginDetail       struct{ OriginType, Origin, BackupOrigin string }
					}
				}
				if err := teo(ctx, c, "DescribeAccelerationDomains", params{"ZoneId": z.ZoneId, "Offset": start, "Limit": 50}, &page); err != nil {
					return err
				}
				for _, d := range page.AccelerationDomains {
					o := d.OriginDetail
					if d.ZoneId != z.ZoneId {
						continue
					}
					reason := ""
					if !strings.EqualFold(o.OriginType, "IP_DOMAIN") || o.BackupOrigin != "" || strings.Contains(o.Origin, ",") {
						reason = "仅支持无备用源站的单个直接 IP"
					}
					addChoice(out, d.DomainName, o.Origin, reason)
				}
				start += len(page.AccelerationDomains)
				if start >= page.TotalCount || len(page.AccelerationDomains) == 0 {
					break
				}
			}
		}
		offset += len(sites.Zones)
		if offset >= sites.TotalCount || len(sites.Zones) == 0 {
			return nil
		}
	}
}

func listESA(ctx context.Context, c Credentials, out map[string]OriginChoice) error {
	client, err := esaClient(c)
	if err != nil {
		return errors.New("ESA 客户端初始化失败")
	}
	const size int32 = 50
	for n := int32(1); ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		sites, err := client.ListSites(&esa.ListSitesRequest{PageNumber: &n, PageSize: dara.Int32(size)})
		if err != nil || sites == nil || sites.Body == nil {
			return errors.New("ESA 站点查询失败，请检查凭据与权限")
		}
		for _, site := range sites.Body.Sites {
			if site.SiteId == nil {
				continue
			}
			for page := int32(1); ; page++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				records, err := client.ListRecords(&esa.ListRecordsRequest{SiteId: site.SiteId, Proxied: dara.Bool(true), PageNumber: &page, PageSize: dara.Int32(size)})
				if err != nil || records == nil || records.Body == nil {
					return errors.New("ESA 加速域名查询失败，请检查记录读取权限")
				}
				for _, r := range records.Body.Records {
					if r == nil {
						continue
					}
					if isESAOrigin(r) {
						addChoice(out, dara.StringValue(r.RecordName), dara.StringValue(r.Data.Value), "")
					} else {
						addChoice(out, dara.StringValue(r.RecordName), "", "仅支持已开启代理的 A/AAAA 记录")
					}
				}
				if len(records.Body.Records) == 0 || page*size >= dara.Int32Value(records.Body.TotalCount) {
					break
				}
			}
		}
		if len(sites.Body.Sites) == 0 || n*size >= dara.Int32Value(sites.Body.TotalCount) {
			return nil
		}
	}
}

func isESAOrigin(r *esa.ListRecordsResponseBodyRecords) bool {
	return r != nil && dara.BoolValue(r.Proxied) && dara.StringValue(r.RecordType) == "A/AAAA" && r.RecordId != nil && r.Data != nil
}
