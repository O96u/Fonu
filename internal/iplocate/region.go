package iplocate

import "strings"

// Region holds structured geo fields for analytics and maps.
type Region struct {
	Country  string
	Province string
	City     string
	District string
	Label    string
}

// LocalRegion never sends client IPs to any external service.
func (s *Service) LocalRegion(ip string) Region {
	ip = strings.TrimSpace(ip)
	if label,ok:=LabelForPrivate(ip);ok{return Region{Country:"本地",Label:label}}
	return regionFromRaw(s.lookupRaw(ip))
}

func regionFromRaw(raw string) Region {
	country,province,city,isp:=splitRegion(raw)
	if country=="" { return Region{} }
	label:=formatForeignLabel(country,province,city,isp)
	if country=="中国" {
		label=formatChinaLabel(province,city,isp)
		province=normalizeProvinceKey(province)
	}
	return Region{Country:country,Province:province,City:city,Label:label}
}

// normalizeProvinceKey strips suffix for map matching (广东省 -> 广东).
func normalizeProvinceKey(province string) string {
	province = strings.TrimSpace(province)
	if province == "" {
		return ""
	}
	for _, suf := range []string{"特别行政区", "维吾尔自治区", "壮族自治区", "回族自治区", "自治区", "省", "市"} {
		if strings.HasSuffix(province, suf) {
			return strings.TrimSuffix(province, suf)
		}
	}
	return province
}
