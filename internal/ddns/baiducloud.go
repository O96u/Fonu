package ddns

import (
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "sort"
 "strconv"
 "strings"
 "time"
)

// BaiduCloud implements the public DNS API, not PrivateZone.
type BaiduCloud struct { endpoint string; client *http.Client }
func NewBaiduCloud()*BaiduCloud{
 return &BaiduCloud{endpoint:"https://dns.baidubce.com",client:&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
}
func(*BaiduCloud) Name()string{return "baiducloud"}
func bceHMAC(key,message string)string{mac:=hmac.New(sha256.New,[]byte(key));mac.Write([]byte(message));return hex.EncodeToString(mac.Sum(nil))}
func bceEncode(s string)string{return strings.ReplaceAll(url.QueryEscape(s),"+","%20")}
func bceQuery(q url.Values)string{
 var pairs []string
 for k,vs:=range q{for _,v:=range vs{pairs=append(pairs,bceEncode(k)+"="+bceEncode(v))}}
 sort.Strings(pairs);return strings.Join(pairs,"&")
}
func bceAuthorization(c Credentials,method,path,query,host string,now time.Time)string{
 prefix:="bce-auth-v1/"+c.Token+"/"+now.UTC().Format("2006-01-02T15:04:05Z")+"/1800"
 canonical:=strings.Join([]string{method,path,query,"host:"+bceEncode(strings.ToLower(host))},"\n")
 return prefix+"/host/"+bceHMAC(bceHMAC(c.Secret,prefix),canonical)
}
func(b *BaiduCloud) request(ctx context.Context,c Credentials,method,path string,q url.Values,body,out any)error{
 if err:=c.Validate("baiducloud");err!=nil{return err}
 var reader io.Reader
 if body!=nil{raw,err:=json.Marshal(body);if err!=nil{return err};reader=bytes.NewReader(raw)}
 query:=bceQuery(q)
 endpoint:=b.endpoint+path
 if query!=""{endpoint+="?"+query}
 req,err:=http.NewRequestWithContext(ctx,method,endpoint,reader);if err!=nil{return fmt.Errorf("百度云 DNS 请求构造失败")}
 req.Header.Set("Authorization",bceAuthorization(c,method,req.URL.EscapedPath(),query,req.URL.Host,time.Now()))
 if body!=nil{req.Header.Set("Content-Type","application/json")}
 resp,err:=b.client.Do(req);if err!=nil{return fmt.Errorf("百度云 DNS 请求失败")}
 defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,4*1024*1024+1));if err!=nil||len(raw)>4*1024*1024{return fmt.Errorf("百度云 DNS 响应无效")}
 if resp.StatusCode<200||resp.StatusCode>=300{
  return fmt.Errorf("百度云 DNS API HTTP %d",resp.StatusCode)
 }
 if out!=nil{if err:=json.Unmarshal(raw,out);err!=nil{return fmt.Errorf("百度云 DNS 响应解析失败")}}
 return nil
}
type baiduPage struct{
 Truncated bool `json:"isTruncated"`
 Next string `json:"nextMarker"`
 Zones []struct{Name string `json:"name"`} `json:"zones"`
 Records []baiduRecord `json:"records"`
}
type baiduRecord struct{
 ID string `json:"id,omitempty"`
 RR string `json:"rr"`
 Type string `json:"type"`
 Value string `json:"value"`
 TTL int `json:"ttl,omitempty"`
 Line string `json:"line,omitempty"`
 Description string `json:"description,omitempty"`
 Status string `json:"status,omitempty"`
}
func(b *BaiduCloud) pages(ctx context.Context,c Credentials,path string,q url.Values,consume func(baiduPage)bool)error{
 q.Set("maxKeys",strconv.Itoa(100))
 for i:=0;i<100;i++{
  var page baiduPage
  if err:=b.request(ctx,c,http.MethodGet,path,q,nil,&page);err!=nil{return err}
  if consume(page)||!page.Truncated{return nil}
  if page.Next==""||page.Next==q.Get("marker"){return fmt.Errorf("百度云 DNS 分页标记无效")}
  q.Set("marker",page.Next)
 }
 return fmt.Errorf("百度云 DNS 分页超过限制")
}
func(b *BaiduCloud) Verify(ctx context.Context,c Credentials)error{
 var out baiduPage
 return b.request(ctx,c,http.MethodGet,"/v1/dns/zone",url.Values{"maxKeys":{"1"}},nil,&out)
}
func(b *BaiduCloud) HasZone(ctx context.Context,c Credentials,zone string)(bool,error){
 found:=false
 err:=b.pages(ctx,c,"/v1/dns/zone",url.Values{"name":{zone}},func(p baiduPage)bool{
  for _,z:=range p.Zones{if strings.EqualFold(strings.TrimSuffix(z.Name,"."),strings.TrimSuffix(zone,".")){found=true;return true}}
  return false
 })
 return found,err
}
func baiduRecordPath(zone string)string{return "/v1/dns/zone/"+url.PathEscape(zone)+"/record"}
func baiduHost(name string)string{if name==""{return "@"};return name}
func(b *BaiduCloud) records(ctx context.Context,c Credentials,zone,host,kind string)([]baiduRecord,error){
 var out []baiduRecord
 host=baiduHost(host)
 err:=b.pages(ctx,c,baiduRecordPath(zone),url.Values{"rr":{host}},func(p baiduPage)bool{
  for _,r:=range p.Records{if strings.EqualFold(r.RR,host)&&r.Type==kind&&(r.Line==""||r.Line=="default"){out=append(out,r)}}
  return false
 })
 return out,err
}
func(b *BaiduCloud) GetRecordIP(ctx context.Context,c Credentials,zone,host,kind string)(string,error){
 rs,err:=b.records(ctx,c,zone,host,kind);if err!=nil{return "",err}
 if len(rs)>1{return "",fmt.Errorf("百度云 DNS 存在多条默认线路记录，请先确认目标记录")}
 if len(rs)==0{return "",nil}
 if rs[0].Status!=""&&rs[0].Status!="running"{return "",fmt.Errorf("百度云 DNS 记录已暂停，请先启用")}
 return rs[0].Value,nil
}
func(b *BaiduCloud) UpdateRecord(ctx context.Context,c Credentials,zone,host,kind,ip string)error{
 if kind!="A"&&kind!="AAAA"{return fmt.Errorf("不支持的 DDNS 记录类型")}
 rs,err:=b.records(ctx,c,zone,host,kind);if err!=nil{return err}
 if len(rs)>1{return fmt.Errorf("百度云 DNS 存在多条默认线路记录，请先确认目标记录")}
 path:=baiduRecordPath(zone)
 if len(rs)==0{return b.request(ctx,c,http.MethodPost,path,nil,baiduRecord{RR:baiduHost(host),Type:kind,Value:ip,Line:"default"},nil)}
 r:=rs[0];if r.ID==""{return fmt.Errorf("百度云 DNS 记录缺少 ID")}
 if r.Status!=""&&r.Status!="running"{return fmt.Errorf("百度云 DNS 记录已暂停，请先启用")}
 if r.Value==ip{return nil}
 body:=struct{RR string `json:"rr"`;Type string `json:"type"`;Value string `json:"value"`;TTL int `json:"ttl,omitempty"`;Description string `json:"description"`}{r.RR,r.Type,ip,r.TTL,r.Description}
 return b.request(ctx,c,http.MethodPut,path+"/"+url.PathEscape(r.ID),nil,body,nil)
}
func(b *BaiduCloud) UpsertTXTRecord(ctx context.Context,c Credentials,fqdn,value string)error{
 zone,host,err:=ResolveZoneForFQDN(ctx,func(z string)(bool,error){return b.HasZone(ctx,c,z)},fqdn);if err!=nil{return err}
 rs,err:=b.records(ctx,c,zone,host,"TXT");if err!=nil{return err}
 for _,r:=range rs{if strings.Trim(r.Value,"\"")==value&&(r.Status==""||r.Status=="running"){return nil}}
 return b.request(ctx,c,http.MethodPost,baiduRecordPath(zone),nil,baiduRecord{RR:baiduHost(host),Type:"TXT",Value:value,TTL:300,Line:"default"},nil)
}
func(b *BaiduCloud) DeleteTXTRecord(ctx context.Context,c Credentials,fqdn,value string)error{
 if strings.TrimSpace(value)==""{return fmt.Errorf("拒绝清理空 TXT 验证值")}
 zone,host,err:=ResolveZoneForFQDN(ctx,func(z string)(bool,error){return b.HasZone(ctx,c,z)},fqdn);if err!=nil{return err}
 rs,err:=b.records(ctx,c,zone,host,"TXT");if err!=nil{return err}
 for _,r:=range rs{if r.ID!=""&&strings.Trim(r.Value,"\"")==value{if err:=b.request(ctx,c,http.MethodDelete,baiduRecordPath(zone)+"/"+url.PathEscape(r.ID),nil,nil,nil);err!=nil{return err}}}
 return nil
}
