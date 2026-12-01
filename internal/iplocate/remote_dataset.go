package iplocate

import (
 "context"
 "crypto/sha256"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/netip"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

// The configured endpoint serves a complete, versioned CIDR dataset. No visitor
// IP or policy is sent to it. A single validated snapshot supplies both lookup
// and gateway compilation, even when the provider is offline.
const maxDatasetBytes int64=128*1024*1024
const maxDatasetRows=2000000
type DatasetConfig struct{
 Kind string `json:"kind,omitempty"`
 IPv4 *bool `json:"ipv4_enabled,omitempty"`
 IPv6 *bool `json:"ipv6_enabled,omitempty"`
 LocalData *DatasetPayload `json:"-"`
 URL string `json:"url"`
 Token string `json:"token,omitempty"`
 TimeoutSeconds int `json:"timeout_seconds"`
 UpdateHours int `json:"update_hours"`
 ClearToken bool `json:"clear_token,omitempty"`
}
type DatasetRow struct{
 CIDR string `json:"cidr"`
 Country string `json:"country"`
 Province string `json:"province,omitempty"`
 City string `json:"city,omitempty"`
 District string `json:"district,omitempty"`
 ISP string `json:"isp,omitempty"`
}
type DatasetPayload struct{
 Version string `json:"version"`
 Rows []DatasetRow `json:"rows"`
}
type datasetFile struct{
 Config DatasetConfig `json:"config"`
 Data DatasetPayload `json:"data"`
 UpdatedAt time.Time `json:"updated_at"`
 History []DatasetHistory `json:"history,omitempty"`
}
type datasetRange struct{prefix netip.Prefix;region Region}
type RemoteDataset struct{
 file datasetFile
 ranges [2][]datasetRange
 province,city,district,isp [2]bool
 revision string
}
type DatasetStatus struct{
 Kind string `json:"kind,omitempty"`
 IPv4Enabled bool `json:"ipv4_enabled"`
 IPv6Enabled bool `json:"ipv6_enabled"`
 ProvinceV4 bool `json:"province_v4"`
 ProvinceV6 bool `json:"province_v6"`
 CityV4 bool `json:"city_v4"`
 CityV6 bool `json:"city_v6"`
 CountryOnly bool `json:"country_only"`
 Preview *DatasetPreview `json:"preview,omitempty"`
 History []DatasetHistory `json:"history,omitempty"`
 Mode string `json:"mode"`
 URL string `json:"url,omitempty"`
 HasToken bool `json:"has_token"`
 TimeoutSeconds int `json:"timeout_seconds"`
 UpdateHours int `json:"update_hours"`
 Version string `json:"version,omitempty"`
 UpdatedAt string `json:"updated_at,omitempty"`
 IPv4 int `json:"ipv4"`
 IPv6 int `json:"ipv6"`
 DistrictV4 bool `json:"district_v4"`
 DistrictV6 bool `json:"district_v6"`
 ISPV4 bool `json:"isp_v4"`
 ISPV6 bool `json:"isp_v6"`
 Error string `json:"error,omitempty"`
}
func(s *Service) datasetPath()string{return filepath.Join(s.cfg.DataDir,"geo","remote-dataset.json")}
func(s *Service) RemoteDataset()*RemoteDataset{return s.provider.Load()}
func(s *Service) RemoteDatasetError()string{s.mu.RLock();defer s.mu.RUnlock();return s.providerError}
func(s *Service) loadRemoteDataset(){
 path:=s.datasetPath()
 f,err:=os.Open(path);if os.IsNotExist(err){return}
 if err!=nil{s.providerError="无法读取已保存的 IP 数据快照";return}
 defer f.Close()
 b,err:=io.ReadAll(io.LimitReader(f,maxDatasetBytes+1024*1024+1))
 var file datasetFile
 if err!=nil||int64(len(b))>maxDatasetBytes+1024*1024||json.Unmarshal(b,&file)!=nil{s.providerError="已保存的 IP 数据快照无效";return}
 data,err:=validateDataset(file);if err!=nil{s.providerError=err.Error();return}
 s.provider.Store(data)
}
func normalizeDatasetConfig(c DatasetConfig)(DatasetConfig,error){
 if c.Kind=="generated"{c.IPv4=nil;c.IPv6=nil}
 c.URL=strings.TrimSpace(c.URL)
 switch c.Kind{case "", "snapshot":case "apnic":c.URL=apnicDatasetURL;c.Token="";case "local", "local_cidr", "generated":c.URL="";c.Token="";default:return c,fmt.Errorf("无效 CIDR 数据源类型")}
 if c.Kind!="local"&&c.Kind!="local_cidr"&&c.Kind!="generated"{if err:=ValidateRemoteURL(c.URL);err!=nil{return c,fmt.Errorf("请输入有效的 HTTP/HTTPS 数据服务地址")}}
 if !datasetFamilyEnabled(c,0)&&!datasetFamilyEnabled(c,1){return c,fmt.Errorf("至少选择一种 IP 地址族")}
 if len(c.Token)>4096||strings.ContainsAny(c.Token,"\r\n"){return c,fmt.Errorf("无效认证 Token")}
 if c.TimeoutSeconds==0{c.TimeoutSeconds=30};if c.UpdateHours==0{c.UpdateHours=24}
 if c.TimeoutSeconds<5||c.TimeoutSeconds>120||c.UpdateHours<1||c.UpdateHours>168{return c,fmt.Errorf("超时须为 5–120 秒，更新周期须为 1–168 小时")}
 return c,nil
}
func(s *Service) FetchDataset(ctx context.Context,c DatasetConfig)(*RemoteDataset,error){
 if old:=s.RemoteDataset();old!=nil&&strings.TrimSpace(c.URL)==old.file.Config.URL&&c.Token==""&&!c.ClearToken{c.Token=old.file.Config.Token}
 if c.ClearToken{c.Token=""};c.ClearToken=false
 c,err:=normalizeDatasetConfig(c);if err!=nil{return nil,err}
 if c.Kind=="generated"{return validateDataset(datasetFile{Config:c,Data:DatasetPayload{Version:"local-xdb"},UpdatedAt:time.Now().UTC()})}
 if c.Kind=="local"||c.Kind=="local_cidr"{if c.LocalData==nil{return nil,fmt.Errorf("请导入本地 CIDR 文件")};payload:=*c.LocalData;c.LocalData=nil;return validateDataset(datasetFile{Config:c,Data:payload,UpdatedAt:time.Now().UTC()})}
 ctx,cancel:=context.WithTimeout(ctx,time.Duration(c.TimeoutSeconds)*time.Second);defer cancel()
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,c.URL,nil);if err!=nil{return nil,fmt.Errorf("无效数据服务地址")}
 if c.Kind=="apnic"{req.Header.Set("Accept","text/plain")}else{req.Header.Set("Accept","application/json")};if c.Token!=""{req.Header.Set("Authorization","Bearer "+c.Token)}
 client:=&http.Client{CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,err:=client.Do(req);if err!=nil{return nil,fmt.Errorf("IP 数据服务连接失败")}
 defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK{return nil,fmt.Errorf("IP 数据服务 HTTP %d",resp.StatusCode)}
 body,err:=io.ReadAll(io.LimitReader(resp.Body,maxDatasetBytes+1));if err!=nil||int64(len(body))>maxDatasetBytes{return nil,fmt.Errorf("IP 数据响应超过限制或读取失败")}
 var data DatasetPayload
 if c.Kind=="apnic"{data,err=parseAPNICDataset(ctx,body);if err!=nil{return nil,err}}else if err=json.Unmarshal(body,&data);err!=nil{return nil,fmt.Errorf("IP 数据服务须返回 version 与 rows JSON 对象")}
 return validateDataset(datasetFile{Config:c,Data:data,UpdatedAt:time.Now().UTC()})
}
func validateDataset(file datasetFile)(*RemoteDataset,error){
 c,err:=normalizeDatasetConfig(file.Config);if err!=nil{return nil,err};file.Config=c
 if c.Kind=="generated"{if len(file.Data.Rows)!=0{return nil,fmt.Errorf("本地生成模式不接受外部网段")};return &RemoteDataset{file:file,revision:"local-xdb"},nil}
 if strings.TrimSpace(file.Data.Version)==""||len(file.Data.Version)>128||len(file.Data.Rows)==0||len(file.Data.Rows)>maxDatasetRows{return nil,fmt.Errorf("数据版本或网段数量无效")}
 d:=&RemoteDataset{file:file}
 // Digest includes data, not just the version supplied by the remote service.
 raw,err:=json.Marshal(file.Data);if err!=nil{return nil,err};if int64(len(raw))>maxDatasetBytes{return nil,fmt.Errorf("CIDR 快照超过保存大小限制")};d.revision=fmt.Sprintf("remote:%x",sha256.Sum256(raw))
 for _,row:=range file.Data.Rows{
  p,err:=netip.ParsePrefix(row.CIDR);if err!=nil||p!=p.Masked()||p.Addr().Is4In6(){return nil,fmt.Errorf("存在无效或未对齐的 CIDR")}
  for _,field:=range []string{row.Country,row.Province,row.City,row.District,row.ISP}{if len(field)>128||strings.ContainsAny(field,"\r\n"){return nil,fmt.Errorf("地域字段无效")}}
  country:=translateCountry(trimField(row.Country));if country==""{return nil,fmt.Errorf("国家字段不能为空")}
  province,city,district,isp:=trimField(row.Province),trimField(row.City),trimField(row.District),trimField(row.ISP)
  label:=formatForeignLabel(country,province,city,isp)
  if country=="中国"{label=chinaLabel(province,city,district);province=normalizeProvinceKey(province)}
  i:=0;if p.Addr().Is6(){i=1}
  if !datasetFamilyEnabled(c,i){continue}
  if d.CountryOnly(){if country!="中国"||province!=""||p.Bits()==0{return nil,fmt.Errorf("国家级 CIDR 必须是有效的大陆登记或指定网段")}}
  if country=="中国"&&proxy.IsMainlandProvince(province){
   d.province[i]=true;if city!=""{d.city[i]=true};if district!=""{d.district[i]=true};if isp!=""{d.isp[i]=true}
  }
  d.ranges[i]=append(d.ranges[i],datasetRange{p,Region{Country:country,Province:province,City:city,District:district,ISP:isp,Label:label}})
 }
 for i:=range d.ranges{
  rows:=d.ranges[i]
  explicit:=c.IPv4;if i==1{explicit=c.IPv6};if explicit!=nil&&*explicit&&len(rows)==0{return nil,fmt.Errorf("所选地址族没有有效 CIDR 数据")}
  sort.Slice(rows,func(a,b int)bool{return rows[a].prefix.Addr().Compare(rows[b].prefix.Addr())<0})
  for j:=1;j<len(rows);j++{if rows[j-1].prefix.Contains(rows[j].prefix.Addr()){return nil,fmt.Errorf("CIDR 网段重叠")}}
 }
 if len(d.ranges[0])+len(d.ranges[1])==0{return nil,fmt.Errorf("没有有效的已选地址族网段")}
 return d,nil
}
func(d *RemoteDataset) IsGenerated()bool{return d!=nil&&d.file.Config.Kind=="generated"}
func(d *RemoteDataset) Revision()string{return d.revision}
func(d *RemoteDataset) Lookup(ip string)Region{
 a,err:=netip.ParseAddr(ip);if err!=nil{return Region{}};a=a.Unmap()
 i:=0;if a.Is6(){i=1};rows:=d.ranges[i]
 j:=sort.Search(len(rows),func(j int)bool{return rows[j].prefix.Addr().Compare(a)>0})-1
 if j>=0&&rows[j].prefix.Contains(a){return rows[j].region};return Region{}
}
func(d *RemoteDataset) Generate(ctx context.Context,p proxy.RegionPolicy)([]netip.Prefix,error){
 if d.IsGenerated(){return nil,fmt.Errorf("本地生成模式必须使用 XDB 编译器")}
 if err:=d.ValidatePolicy(p);err!=nil{return nil,err}
 var out []netip.Prefix
 needsISP:=false;for _,r:=range p.Regions{if r.ISP!=""{needsISP=true}}
 for i,rows:=range d.ranges{
  if (p.NeedsDistrict()&&!d.district[i])||(needsISP&&!d.isp[i]){continue}
  if !d.UsesLegacyLookup()&&!d.SupportsPolicyFamily(p,i==1){continue}
  for _,row:=range rows{
   if err:=ctx.Err();err!=nil{return nil,err}
   r:=row.region
   if r.Country=="中国"&&((d.CountryOnly()&&p.Mode=="china")||(proxy.IsMainlandProvince(r.Province)&&(p.Mode=="china"||p.Permits(r.Province,r.City,r.District,r.ISP)))){out=append(out,row.prefix)}
  }
 }
 return out,nil
}
func(d *RemoteDataset) Status()DatasetStatus{
 c:=d.file.Config
 return DatasetStatus{Mode:"custom",Kind:c.Kind,IPv4Enabled:len(d.ranges[0])>0,IPv6Enabled:len(d.ranges[1])>0,ProvinceV4:d.province[0],ProvinceV6:d.province[1],CityV4:d.city[0],CityV6:d.city[1],CountryOnly:d.CountryOnly(),History:append([]DatasetHistory(nil),d.file.History...),URL:c.URL,HasToken:c.Token!="",TimeoutSeconds:c.TimeoutSeconds,UpdateHours:c.UpdateHours,Version:d.file.Data.Version,UpdatedAt:d.file.UpdatedAt.Format(time.RFC3339),IPv4:len(d.ranges[0]),IPv6:len(d.ranges[1]),DistrictV4:d.district[0],DistrictV6:d.district[1],ISPV4:d.isp[0],ISPV6:d.isp[1]}
}
func(s *Service) DatasetStatus()DatasetStatus{
 if d:=s.RemoteDataset();d!=nil{if d.IsGenerated(){db:=s.XDBStatus();st:=d.Status();st.IPv4Enabled=db.IPv4.Ready;st.IPv6Enabled=db.IPv6.Ready;st.ProvinceV4=db.IPv4.Province;st.ProvinceV6=db.IPv6.Province;st.CityV4=db.IPv4.City;st.CityV6=db.IPv6.City;st.DistrictV4=db.IPv4.District;st.DistrictV6=db.IPv6.District;st.ISPV4=db.IPv4.ISP;st.ISPV6=db.IPv6.ISP;return st};return d.Status()}
 err:=s.RemoteDatasetError();mode:="builtin";if err!=""{mode="custom"}
 return DatasetStatus{Mode:mode,IPv4Enabled:true,IPv6Enabled:true,TimeoutSeconds:30,UpdateHours:24,Error:err}
}
func(d *RemoteDataset) DatabaseStatus(updating bool)DatabaseStatus{
 st:=d.Status()
 return DatabaseStatus{IPv4:DatabaseInfo{Ready:st.IPv4>0,Source:"remote",Format:"cidr",Province:st.ProvinceV4,City:st.CityV4,District:st.DistrictV4,ISP:st.ISPV4,UpdatedAt:st.UpdatedAt},IPv6:DatabaseInfo{Ready:st.IPv6>0,Source:"remote",Format:"cidr",Province:st.ProvinceV6,City:st.CityV6,District:st.DistrictV6,ISP:st.ISPV6,UpdatedAt:st.UpdatedAt},Updating:updating}
}
func(d *RemoteDataset) Config()DatasetConfig{return d.file.Config}
// All CIDR snapshots are now local or frozen legacy data; never fetch them periodically.
func(d *RemoteDataset) Due()bool{return false}

// Caller holds gateway publication lock and has prepared the candidate.
func(s *Service) CommitRemoteDataset(d *RemoteDataset)error{
 path:=s.datasetPath()
 if d==nil{
  if err:=os.Remove(path);err!=nil&&!os.IsNotExist(err){return err}
 }else{
  if old:=s.RemoteDataset();old!=nil{d.file.History=append([]DatasetHistory(nil),old.file.History...)}
  st:=d.Status();d.file.History=append([]DatasetHistory{{Version:st.Version,UpdatedAt:st.UpdatedAt,IPv4:st.IPv4,IPv6:st.IPv6,Kind:st.Kind}},d.file.History...);if len(d.file.History)>10{d.file.History=d.file.History[:10]}
  if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return err}
  f,err:=os.CreateTemp(filepath.Dir(path),".remote-dataset-");if err!=nil{return err}
  defer os.Remove(f.Name())
  err=json.NewEncoder(f).Encode(d.file);if err==nil{err=f.Sync()}
  closeErr:=f.Close();if err==nil{err=closeErr};if err!=nil{return err}
  if err=os.Rename(f.Name(),path);err!=nil{return err}
 }
 s.mu.Lock();s.providerError="";s.provider.Store(d);s.mu.Unlock()
 s.remoteMu.Lock();s.optionsUntil=time.Time{};s.remoteMu.Unlock()
 return nil
}
