package chinacidr

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/settings"
)

// Both address families use the same upstream BGP dataset. Prefer the
// mainland mirror, then the overseas mirror and the actual ip-lists branch.
var defaultV4URLs = []string{
	"https://china-operator-ip.yfgao.com/china.txt",
	"https://gaoyifan.github.io/china-operator-ip/china.txt",
	"https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china.txt",
}
var defaultV6URLs = []string{
	"https://china-operator-ip.yfgao.com/china6.txt",
	"https://gaoyifan.github.io/china-operator-ip/china6.txt",
	"https://raw.githubusercontent.com/gaoyifan/china-operator-ip/ip-lists/china6.txt",
}

type Service struct {
	cfg        config.Config
	settings   *settings.Store

	logger     *slog.Logger
	updating   atomic.Bool
	applyCIDR func(context.Context, string) error
}

type Status struct {
	UpdatedAt    string `json:"updated_at,omitempty"`
	EntryCountV4 int    `json:"entry_count_v4"`
	EntryCountV6 int    `json:"entry_count_v6"`
	LastError    string `json:"last_error,omitempty"`
	Updating     bool   `json:"updating"`
	Ready        bool   `json:"ready"`
}

func New(cfg config.Config, settingsStore *settings.Store, logger *slog.Logger) *Service {
	return &Service{cfg: cfg, settings: settingsStore, logger: logger}
}

// SetApplyCIDR is configured before the service is started.
func (s *Service) SetApplyCIDR(fn func(context.Context, string) error) { s.applyCIDR = fn }

func (s *Service) Tick(ctx context.Context) { _ = s.TickErr(ctx) }

func (s *Service) TickErr(ctx context.Context) error {
	err := s.Update(ctx)
	if err != nil {
		s.logger.Warn("china cidr update failed", "module", "CHINA_CIDR", "error", err.Error())
		s.RecordLastError(ctx, err)
	}
	return err
}

func (s *Service) RecordLastError(ctx context.Context, err error) {
	if err == nil {
		return
	}
	_ = s.settings.Set(ctx, settings.KeyChinaCIDRLastError, err.Error())
}

func (s *Service) Update(ctx context.Context) error {
	if !s.updating.CompareAndSwap(false, true) {
		return fmt.Errorf("正在更新中，请稍后再试")
	}
	defer s.updating.Store(false)

	v4URL, _ := s.settings.Get(ctx, settings.KeyChinaCIDRSourceV4)
	if isDeprecatedChinaCIDRSource(v4URL) {v4URL="";_ = s.settings.Set(ctx,settings.KeyChinaCIDRSourceV4,"")}
	customV6URL, _ := s.settings.Get(ctx, settings.KeyChinaCIDRSourceV6)
	if isDeprecatedChinaCIDRSource(customV6URL) {
		customV6URL = ""
		_ = s.settings.Set(ctx, settings.KeyChinaCIDRSourceV6, "")
	}

	v4Lines, err := downloadFamily(ctx, true, append([]string{v4URL}, defaultV4URLs...)...)
	if err != nil {
		return fmt.Errorf("下载 IPv4 CIDR 失败: %w", err)
	}
	v6Sources := append([]string{customV6URL}, defaultV6URLs...)
	v6Lines, err := downloadFamily(ctx, false, v6Sources...)
	if err != nil {
		return fmt.Errorf("下载 IPv6 CIDR 失败: %w", err)
	}

	body, v4Count, v6Count, err := buildCIDRFile(v4Lines, v6Lines)
	if err != nil {
		return err
	}

	if s.applyCIDR == nil { return fmt.Errorf("CIDR apply service not configured") }
	if err := s.applyCIDR(ctx, body); err != nil { return err }

	now := time.Now().UTC().Format(time.RFC3339)
	_ = s.settings.Set(ctx, settings.KeyChinaCIDRUpdatedAt, now)
	_ = s.settings.Set(ctx, settings.KeyChinaCIDRCountV4, fmt.Sprintf("%d", v4Count))
	_ = s.settings.Set(ctx, settings.KeyChinaCIDRCountV6, fmt.Sprintf("%d", v6Count))
	_ = s.settings.Set(ctx, settings.KeyChinaCIDRLastError, "")

	s.logger.Info("china cidr updated", "module", "CHINA_CIDR", "v4", v4Count, "v6", v6Count)
	return nil
}

func (s *Service) Status(ctx context.Context) Status {
	updatedAt, _ := s.settings.Get(ctx, settings.KeyChinaCIDRUpdatedAt)
	v4, _ := s.settings.GetInt(ctx, settings.KeyChinaCIDRCountV4)
	v6, _ := s.settings.GetInt(ctx, settings.KeyChinaCIDRCountV6)
	lastErr, _ := s.settings.Get(ctx, settings.KeyChinaCIDRLastError)
	info, fileErr := os.Stat(s.cfg.ChinaCIDRPath())
	ready := updatedAt != "" && v4 > 0 && v6 > 0 && fileErr == nil && info.Mode().IsRegular() && info.Size() > 0
	return Status{
		UpdatedAt:    updatedAt,
		EntryCountV4: v4,
		EntryCountV6: v6,
		LastError:    lastErr,
		Updating:     s.updating.Load(),
		Ready:        ready,
	}
}

func isDeprecatedChinaCIDRSource(url string) bool {
	url = strings.TrimSpace(url)
	if url == "" {
		return false
	}
	return strings.Contains(url, "metowolf/iplist") || strings.Contains(url, "iplist/meta") || url == "https://raw.githubusercontent.com/17mon/china_ip_list/master/china_ip_list.txt" || url == "https://raw.githubusercontent.com/gaoyifan/china-operator-ip/china6.txt"
}

func expandDownloadSources(sources ...string) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(url string) {
		url = strings.TrimSpace(url)
		if url == "" || isDeprecatedChinaCIDRSource(url) {
			return
		}
		if _, ok := seen[url]; ok {
			return
		}
		seen[url] = struct{}{}
		out = append(out, url)
	}
	for _, raw := range sources {
		add(raw)
	}
	return out
}

func downloadFromSources(ctx context.Context, sources ...string) ([]string, error) {
	return downloadValidated(ctx, nil, sources...)
}

func downloadFamily(ctx context.Context, v4 bool, sources ...string) ([]string,error){
	return downloadValidated(ctx, func(lines []string)([]string,error){return validateFamily(lines,v4)},sources...)
}

func downloadValidated(ctx context.Context, validate func([]string)([]string,error), sources ...string) ([]string, error) {
	var tried []string
	var errs []string
	for _, url := range expandDownloadSources(sources...) {
		tried = append(tried, url)
		lines, err := downloadLines(ctx, url)
		if err == nil && validate != nil {lines,err=validate(lines)}
		if err == nil {
			return lines, nil
		}
		errs = append(errs, fmt.Sprintf("%s (%v)", shortSourceURL(url), err))
	}
	if len(tried) == 0 {
		return nil, fmt.Errorf("无可用的下载源")
	}
	return nil, fmt.Errorf("已尝试 %d 个源均失败: %s", len(tried), strings.Join(errs, "; "))
}

func shortSourceURL(url string) string {
	if len(url) <= 72 {
		return url
	}
	return url[:69] + "..."
}

func downloadLinesWithFallback(ctx context.Context, primary string, fallbacks ...string) ([]string, error) {
	return downloadFromSources(ctx, append([]string{primary}, fallbacks...)...)
}

func downloadLines(ctx context.Context, url string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (10<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 10<<20 { return nil, fmt.Errorf("CIDR source exceeds size limit") }
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// Validate every prefix before accepting a mirror. A truncated, wrong-family,
// duplicate-filled or malformed response must not replace the last good file.
func validateFamily(lines []string,v4 bool)([]string,error){
	minimum:=10
	if v4{minimum=100}
	seen:=map[string]bool{}
	out:=make([]string,0,len(lines))
	for _,line:=range lines{
		cidr,err:=normalizeCIDR(line);if err!=nil{return nil,fmt.Errorf("无效 CIDR 数据")}
		p,err:=netip.ParsePrefix(cidr)
		if err!=nil||p.Addr().Is4()!=v4||p.Addr().Is4In6()||p.Bits()==0{return nil,fmt.Errorf("地址族或 CIDR 范围无效")}
		cidr=p.Masked().String()
		if !seen[cidr]{seen[cidr]=true;out=append(out,cidr)}
		if len(out)>100000{return nil,fmt.Errorf("CIDR 条目超限")}
	}
	if len(out)<minimum{return nil,fmt.Errorf("CIDR 有效条目过少 (%d)，拒绝更新",len(out))}
	return out,nil
}

func buildCIDRFile(v4Lines, v6Lines []string) (string, int, int, error) {
	v4,err:=validateFamily(v4Lines,true);if err!=nil{return "",0,0,err}
	v6,err:=validateFamily(v6Lines,false);if err!=nil{return "",0,0,err}
	return strings.Join(v4,"\n")+"\n"+strings.Join(v6,"\n")+"\n",len(v4),len(v6),nil
}

func normalizeCIDR(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "/") {
		if ip := net.ParseIP(raw); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				return v4.String() + "/32", nil
			}
			return ip.String() + "/128", nil
		}
		return "", fmt.Errorf("invalid")
	}
	_, ipNet, err := net.ParseCIDR(raw)
	if err != nil {
		return "", err
	}
	return ipNet.String(), nil
}

func cidrTo4(cidr string) net.IP {
	ip, _, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil
	}
	return ip.To4()
}

func ParseGlobalIPList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	return list
}
