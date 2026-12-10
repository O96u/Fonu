package proxy

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)
const MaxWAFBodyKiB = 16 * 1024
const WAFProfileKey = "waf_profiles_json"
const WAFProfilePreviousKey = "waf_profiles_previous_json"
var wafProfileID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

const MaxCustomWAFFileBytes = 16 * 1024
const MaxCustomWAFTotalBytes = 64 * 1024
const MaxCustomWAFFiles = 8

type CustomWAFRule struct {
 Name string `json:"name"`
 Content string `json:"content"`
 Enabled bool `json:"enabled"`
}

type WAFProfile struct {
	ID string `json:"id"`
	Name string `json:"name"`
 Scene string `json:"scene,omitempty"` // UI scenario metadata, never an enforcement input.
	DisabledFiles []string `json:"disabled_files"`
 DetectOnlyRules []int `json:"detect_only_rules,omitempty"` // Explicitly audited CRS score-only overrides.
	CustomRules []CustomWAFRule `json:"custom_rules,omitempty"`
	Paranoia int `json:"paranoia"` // Blocking paranoia level; retain legacy key.
 DetectionParanoia int `json:"detection_paranoia,omitempty"` // Zero inherits blocking level.
	InboundThreshold int `json:"inbound_threshold"`
	BodyLimitKiB int `json:"body_limit_kib"`
	Overflow string `json:"overflow"`
	WebDAV bool `json:"webdav,omitempty"` // legacy input only
 ResponseInspection bool `json:"response_inspection,omitempty"`
 HTTPPolicy *WAFHTTPPolicy `json:"http_policy,omitempty"`
	BanHits int `json:"ban_hits"`
	BanWindowSeconds int `json:"ban_window_seconds"`
	BanDurationSeconds int `json:"ban_duration_seconds"`
}
type WAFProfiles struct {
	DefaultID string `json:"default_id"`
 CRSVersion string `json:"crs_version,omitempty"`
	Profiles []WAFProfile `json:"profiles"`
}
func(p WAFProfile) DetectionLevel() int {if p.DetectionParanoia==0{return p.Paranoia};return p.DetectionParanoia}
// Only pinned, unchained PL1 rules with a single critical anomaly increment.
func WAFRuleSupportsDetectOnly(id int) bool {
 switch id {case 930130,931100,932235,932260:return true};return false
}
func DefaultWAFProfile() WAFProfile {
	return WAFProfile{ID:"default",Name:"默认防护",DisabledFiles:[]string{},Paranoia:1,InboundThreshold:5,BodyLimitKiB:128,Overflow:"reject",HTTPPolicy:&WAFHTTPPolicy{Methods:[]string{"DELETE","PATCH","PUT"}},BanWindowSeconds:120,BanDurationSeconds:3600}
}
func DefaultWAFProfiles() WAFProfiles {
	return WAFProfiles{DefaultID:"default",Profiles:[]WAFProfile{DefaultWAFProfile()}}
}
func ValidateWAFProfileID(id string) error {
	if id!="" && !wafProfileID.MatchString(id) {return fmt.Errorf("规则组 ID 无效")}
	return nil
}
func (s WAFProfiles) Resolve(id string) (WAFProfile,error) {
	if id=="" {id=s.DefaultID}
	for _,p:=range s.Profiles {if p.ID==id {return p,nil}}
	return WAFProfile{},fmt.Errorf("规则组 %s 不存在或仍被服务引用",id)
}
func (s WAFProfiles) Validate() error {
	if len(s.Profiles)<1||len(s.Profiles)>8 {return fmt.Errorf("规则组数量必须为 1–8")}
	seen:=map[string]bool{}
	totalCustom:=0
	for _,p:=range s.Profiles {
        if err:=p.HTTPPolicy.Validate();err!=nil{return err}
		if p.ID==""||ValidateWAFProfileID(p.ID)!=nil||seen[p.ID] {return fmt.Errorf("规则组 ID 无效或重复")}
		seen[p.ID]=true
		switch p.Scene {case "", "web","nas","api","upload","webdav","custom": default:return fmt.Errorf("无效应用场景")}
		if strings.TrimSpace(p.Name)==""||len([]rune(p.Name))>60 {return fmt.Errorf("规则组名称必须为 1–60 字符")}
		if p.Paranoia<1||p.Paranoia>4||p.InboundThreshold<1||p.InboundThreshold>20 {return fmt.Errorf("防护等级或入站阈值超出范围")}
		if p.DetectionLevel()<p.Paranoia||p.DetectionLevel()>4{return fmt.Errorf("检测防护等级不得低于拦截防护等级，且最多 PL4")}
		if p.BodyLimitKiB<16||p.BodyLimitKiB>MaxWAFBodyKiB {return fmt.Errorf("请求体检测上限必须为 16–%d KiB",MaxWAFBodyKiB)}
		if p.Overflow!="reject"&&p.Overflow!="partial" {return fmt.Errorf("超限处理策略无效")}
		if len(p.CustomRules)>MaxCustomWAFFiles{return fmt.Errorf("每个规则组最多 %d 个自定义文件",MaxCustomWAFFiles)}
		for _,file:=range p.CustomRules{
			if len(file.Content)==0||len(file.Content)>MaxCustomWAFFileBytes||!utf8.ValidString(file.Content){return fmt.Errorf("自定义规则文件必须是 1–16 KiB 范围内的有效 UTF-8 文本")}
			totalCustom+=len(file.Content)
			if totalCustom>MaxCustomWAFTotalBytes{return fmt.Errorf("所有规则组自定义文件合计不得超过 64 KiB")}
		}
		if len(p.DisabledFiles)>32 {return fmt.Errorf("规则文件数量超限")}
 seenRules:=map[int]bool{};for _,id:=range p.DetectOnlyRules{if !WAFRuleSupportsDetectOnly(id)||seenRules[id]{return fmt.Errorf("不支持仅检测或重复的规则：%d",id)};seenRules[id]=true}
		if p.BanHits<0||p.BanHits>100||p.BanHits==1||p.BanWindowSeconds<10||p.BanWindowSeconds>3600||p.BanDurationSeconds<60||p.BanDurationSeconds>86400 {return fmt.Errorf("自动封禁配置无效")}
	}
	if !seen[s.DefaultID] {return fmt.Errorf("全局默认规则组不存在")}
	return nil
}
