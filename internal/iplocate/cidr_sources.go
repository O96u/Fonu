package iplocate

import (
 "bufio"
 "bytes"
 "context"
 "encoding/binary"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/netip"
 "strconv"
 "strings"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

// APNIC allocation records identify the registered recipient economy, not
// the physical geolocation of an address. Never infer a province from CN.
const apnicDatasetURL = "https://ftp.apnic.net/stats/apnic/delegated-apnic-extended-latest"
const MaxCIDRImportBytes = maxDatasetBytes

type DatasetHistory struct {
 Kind string `json:"kind,omitempty"`
 Version string `json:"version"`
 UpdatedAt string `json:"updated_at"`
 IPv4 int `json:"ipv4"`
 IPv6 int `json:"ipv6"`
}
type DatasetPreview struct {
 Policies int `json:"policies"`
 IPv4 int `json:"ipv4"`
 IPv6 int `json:"ipv6"`
 PreviousIPv4 int `json:"previous_ipv4"`
 PreviousIPv6 int `json:"previous_ipv6"`
 AddedIPv4 int `json:"added_ipv4"`
 RemovedIPv4 int `json:"removed_ipv4"`
 AddedIPv6 int `json:"added_ipv6"`
 RemovedIPv6 int `json:"removed_ipv6"`
}
func datasetFamilyEnabled(c DatasetConfig,i int)bool{v:=c.IPv4;if i==1{v=c.IPv6};return v==nil||*v}
func(d *RemoteDataset) CountryOnly()bool{return d.file.Config.Kind=="apnic"||d.file.Config.Kind=="local_cidr"}
func(d *RemoteDataset) UsesLegacyLookup()bool{return d.file.Config.Kind==""}
func(d *RemoteDataset) SupportsPolicyFamily(p proxy.RegionPolicy,v6 bool)bool{
 i:=0;if v6{i=1}
 if len(d.ranges[i])==0{return false}
 if p.Mode!="allow"&&p.Mode!="deny"{return true}
 if !d.province[i]{return false}
 for _,r:=range p.Regions{
  if (r.City!=""&&!d.city[i])||(r.District!=""&&!d.district[i])||(r.ISP!=""&&!d.isp[i]){return false}
 }
 return true
}
func(d *RemoteDataset) ValidatePolicy(p proxy.RegionPolicy)error{
 // Old snapshots retain their original fail-closed semantics on upgrade.
 if d.UsesLegacyLookup()|| (p.Mode!="allow"&&p.Mode!="deny"){return nil}
 if d.CountryOnly()||(!d.province[0]&&!d.province[1]){return fmt.Errorf("当前 CIDR 数据仅支持国家级限制，请先调整指定地区策略或切换数据源")}
 for _,r:=range p.Regions{
  if r.City!=""&&!d.city[0]&&!d.city[1]{return fmt.Errorf("当前 CIDR 数据没有城市字段")}
  if r.District!=""&&!d.district[0]&&!d.district[1]{return fmt.Errorf("当前 CIDR 数据没有区县字段")}
  if r.ISP!=""&&!d.isp[0]&&!d.isp[1]{return fmt.Errorf("当前 CIDR 数据没有运营商字段")}
 }
 return nil
}

func parseAPNICDataset(ctx context.Context,body []byte)(DatasetPayload,error){
 out:=DatasetPayload{}
 scanner:=bufio.NewScanner(bytes.NewReader(body));scanner.Buffer(make([]byte,4096),64*1024)
 var count [2]int
 for scanner.Scan(){
  if err:=ctx.Err();err!=nil{return DatasetPayload{},err}
  line:=strings.TrimSpace(scanner.Text());if line==""||strings.HasPrefix(line,"#"){continue}
  f:=strings.Split(line,"|")
  if len(f)>=7&&(f[0]=="2"||f[0]=="2.3")&&f[1]=="apnic"{out.Version="apnic-"+f[2];continue}
  if len(f)<7||f[0]!="apnic"||f[1]!="CN"||(f[2]!="ipv4"&&f[2]!="ipv6")||(f[6]!="allocated"&&f[6]!="assigned"){continue}
  a,err:=netip.ParseAddr(f[3]);if err!=nil||a.Is4In6()||a.Zone()!=""{return DatasetPayload{},fmt.Errorf("APNIC 地址无效")}
  n,err:=strconv.ParseUint(f[4],10,64);if err!=nil{return DatasetPayload{},fmt.Errorf("APNIC 网段长度无效")}
  var prefixes []netip.Prefix
  if f[2]=="ipv4"{
   if !a.Is4()||n==0{return DatasetPayload{},fmt.Errorf("APNIC IPv4 数据无效")}
   b:=a.As4();start:=uint64(binary.BigEndian.Uint32(b[:]));if n>1<<32||start+n>1<<32{return DatasetPayload{},fmt.Errorf("APNIC IPv4 范围越界")}
   var last [4]byte;binary.BigEndian.PutUint32(last[:],uint32(start+n-1));prefixes,err=appendRangeCIDRs(nil,a,netip.AddrFrom4(last));if err!=nil{return DatasetPayload{},err};count[0]++
  }else{
   if !a.Is6()||n==0||n>128{return DatasetPayload{},fmt.Errorf("APNIC IPv6 数据无效")}
   p:=netip.PrefixFrom(a,int(n));if p!=p.Masked(){return DatasetPayload{},fmt.Errorf("APNIC IPv6 网段未对齐")};prefixes=[]netip.Prefix{p};count[1]++
  }
  for _,p:=range prefixes{if p.Bits()==0||len(out.Rows)>=maxDatasetRows{return DatasetPayload{},fmt.Errorf("APNIC 网段数量或范围无效")};out.Rows=append(out.Rows,DatasetRow{CIDR:p.String(),Country:"中国"})}
 }
 if err:=scanner.Err();err!=nil{return DatasetPayload{},err}
 if out.Version==""||count[0]<100||count[1]<100{return DatasetPayload{},fmt.Errorf("APNIC 数据不完整或格式无效")}
 return out,nil
}

func ReadLocalCIDR(ctx context.Context,r io.Reader,ipv4,ipv6 string)(DatasetConfig,error){
 v4,err:=strconv.ParseBool(ipv4);if err!=nil{return DatasetConfig{},fmt.Errorf("无效 IPv4 配置")};v6,err:=strconv.ParseBool(ipv6);if err!=nil||(!v4&&!v6){return DatasetConfig{},fmt.Errorf("至少选择一种 IP 地址族")}
 b,err:=io.ReadAll(io.LimitReader(r,maxDatasetBytes+1));if err!=nil||int64(len(b))>maxDatasetBytes{return DatasetConfig{},fmt.Errorf("CIDR 文件读取失败或超过 128 MiB")}
 b=bytes.TrimSpace(b);if len(b)==0{return DatasetConfig{},fmt.Errorf("CIDR 文件为空")}
 c:=DatasetConfig{Kind:"local",IPv4:&v4,IPv6:&v6}
 var data DatasetPayload
 if b[0]=='{'{if err=json.Unmarshal(b,&data);err!=nil{return c,fmt.Errorf("JSON 地域快照格式无效")}}else{
  c.Kind="local_cidr";data.Version="local-"+time.Now().UTC().Format("20060102T150405Z")
  scanner:=bufio.NewScanner(bytes.NewReader(b));for scanner.Scan(){if err:=ctx.Err();err!=nil{return c,err};s:=strings.TrimSpace(scanner.Text());if s==""||strings.HasPrefix(s,"#"){continue};p,err:=netip.ParsePrefix(s);if err!=nil||p!=p.Masked()||p.Bits()==0||p.Addr().Is4In6(){return c,fmt.Errorf("无效 CIDR: %s",s)};if len(data.Rows)>=maxDatasetRows{return c,fmt.Errorf("CIDR 数量超过限制")};data.Rows=append(data.Rows,DatasetRow{CIDR:p.String(),Country:"中国"})};if err=scanner.Err();err!=nil{return c,err}
 }
 c.LocalData=&data;return c,nil
}

func(s *Service) DownloadCustomXDB(ctx context.Context,v6 bool,format,sample,url string)(retErr error){
 defer func(){s.RecordGeoUpdate("xdb",geoFamily(v6),"download",retErr==nil)}()
 if ValidateRemoteURL(url)!=nil{return fmt.Errorf("请输入有效的 HTTP/HTTPS XDB 下载地址")}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Minute);defer cancel()
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,url,nil);if err!=nil{return fmt.Errorf("无效 XDB 下载地址")}
 client:=&http.Client{CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 resp,err:=client.Do(req);if err!=nil{return fmt.Errorf("XDB 下载失败")};defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK||resp.ContentLength>MaxImportBytes{return fmt.Errorf("XDB 下载响应无效（HTTP %d）",resp.StatusCode)}
 return s.ImportDatabase(ctx,v6,format,sample,resp.Body)
}

type IPInspection struct{Label string `json:"label"`;CIDR string `json:"cidr,omitempty"`;Region string `json:"region,omitempty"`;Mode string `json:"mode"`}
func(s *Service) InspectIP(raw string)(IPInspection,error){
 a,err:=netip.ParseAddr(strings.TrimSpace(raw));if err!=nil||a.Zone()!=""{return IPInspection{},fmt.Errorf("请输入有效 IP")}
 a=a.Unmap();r:=s.LocalRegion(a.String());out:=IPInspection{Label:r.Label,Mode:"xdb"}
 if d:=s.RemoteDataset();d!=nil{
  out.Mode="cidr";i:=0;if a.Is6(){i=1};rows:=d.ranges[i]
  lo,hi:=0,len(rows);for lo<hi{mid:=lo+(hi-lo)/2;if rows[mid].prefix.Addr().Compare(a)<=0{lo=mid+1}else{hi=mid}}
  if lo>0&&rows[lo-1].prefix.Contains(a){out.CIDR=rows[lo-1].prefix.String();out.Region=rows[lo-1].region.Label;if d.CountryOnly(){out.Region="国家级 CIDR 命中（非精确地理位置）"}}
 }else{out.Region="XDB 本地查询；未使用 CIDR 数据源"}
 return out,nil
}
