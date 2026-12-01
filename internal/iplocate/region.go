package iplocate

import "strings"

// Region holds structured geo fields for analytics and maps.
type Region struct {
	Country  string
	Province string
	City     string
	District string
	ISP      string
	Label    string
}

// LocalRegion never sends client IPs to any external service.
func (s *Service) LocalRegion(ip string) Region {
	ip = strings.TrimSpace(ip)
	if label,ok:=LabelForPrivate(ip);ok{return Region{Country:"本地",Label:label}}
	if data:=s.RemoteDataset();data!=nil&&data.UsesLegacyLookup(){return data.Lookup(ip)}
 if s.RemoteDatasetError()!=""{return Region{}}
 raw,format:=s.lookupFormatted(ip)
 return regionFromFormat(raw,format)
}

func regionFromRaw(raw string) Region {
	country,province,city,isp:=splitRegion(raw)
	if country=="" { return Region{} }
	label:=formatForeignLabel(country,province,city,isp)
	if country=="中国" {
		label=formatChinaLabel(province,city,isp)
		province=normalizeProvinceKey(province)
	}
	return Region{Country:country,Province:province,City:city,ISP:isp,Label:label}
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

// PolicyRegion is local-only; cache known results with the current XDB
// revision. Unknown data is never cached and never grants access.
func (s *Service) PolicyRegion(ip string)(string,string,string,string){
 revision:=s.localRevision()
 s.policyMu.Lock()
 if s.policyRevision!=revision{s.policyRevision=revision;s.policyCache=nil}
 if cached,ok:=s.policyCache[ip];ok{s.policyMu.Unlock();return cached.Country,cached.Province,cached.City,cached.District}
 s.policyMu.Unlock()
 r:=s.LocalRegion(ip)
 if r.Country!=""&&r.Province!=""&&revision==s.localRevision(){
  s.policyMu.Lock()
  if s.policyRevision==revision{
   if len(s.policyCache)>=4096{s.policyCache=nil}
   if s.policyCache==nil{s.policyCache=make(map[string]Region)}
   s.policyCache[ip]=r
  }
  s.policyMu.Unlock()
 }
 return r.Country,r.Province,r.City,r.District
}
