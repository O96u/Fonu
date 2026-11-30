package iplocate

import (
	"net"
	"strings"
)

// FormatRegion accepts legacy country|region|province|city|ISP and current
// country|province|city|ISP|ISO code records.
func FormatRegion(raw string) string { return regionFromRaw(raw).Label }

func splitRegion(raw string)(country,province,city,isp string) {
	parts:=strings.Split(strings.TrimSpace(raw),"|")
	if len(parts)<5 {return}
	country=translateCountry(trimField(parts[0]))
	if country==""||country=="Reserved"{return "","","",""}
	a,b,c,d:=trimField(parts[1]),trimField(parts[2]),trimField(parts[3]),trimField(parts[4])
	// Current XDB rows end in a country code. Legacy rows with an empty
	// area and a province/municipality in field 3 are also found in old DBs.
	if isCountryCode(d) && !(a=="" && b!="" && (strings.HasSuffix(b,"省")||strings.HasSuffix(b,"自治区")||b=="北京市"||b=="上海市"||b=="天津市"||b=="重庆市")) {
		province,city,isp=a,b,c
	}else{
		province,city,isp=b,c,d
		if province==""{province=a}
		if isCNISPName(city)&&(isp==""||isCountryCode(isp)){isp=city;city=""}
		if isCNISPName(province)&&city==""&&isp==""{isp=province;province=""}
	}
	return
}

func formatChinaLabel(province,city,isp string) string {
	return chinaLabel(province,city,"")
}
func chinaLabel(province,city,district string) string {
	segments:=[]string{"中国"}
	if province!=""{segments=append(segments,province)}
	if city!=""&&!samePlace(province,city)&&!isCNISPName(city){segments=append(segments,city)}
	if district!=""&&!samePlace(district,city)&&!samePlace(district,province){segments=append(segments,district)}
	return strings.Join(segments," · ")
}

func trimField(s string) string {
	s = strings.TrimSpace(s)
	if s == "0" {
		return ""
	}
	return s
}

func normalizeCNPlace(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return s
}

func samePlace(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return true
	}
	aCore := strings.TrimSuffix(strings.TrimSuffix(a, "省"), "市")
	bCore := strings.TrimSuffix(strings.TrimSuffix(b, "省"), "市")
	return aCore != "" && aCore == bCore
}

func isCNISPName(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for _, kw := range []string{"电信", "联通", "移动", "铁通", "广电", "鹏博士", "教育网", "长城宽带", "广电网"} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

func isCountryCode(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) < 2 || len(s) > 3 {
		return false
	}
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// LabelForPrivate returns a label for non-public addresses.
func LabelForPrivate(ip string) (string, bool) {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return "", false
	}
	if parsed.IsLoopback() {
		return "本机", true
	}
	if parsed.IsPrivate() || parsed.IsLinkLocalUnicast() {
		return "内网", true
	}
	return "", false
}
