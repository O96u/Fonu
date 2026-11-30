package iplocate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultRemoteBatchURL = "http://ip-api.com/batch?fields=status,country,regionName,city,query&lang=zh-CN"

type remoteBatchItem struct {
	Status string `json:"status"`
	Country string `json:"country"`
	RegionName string `json:"regionName"`
	City string `json:"city"`
	District string `json:"district"`
	Query string `json:"query"`
}
var remoteClient = &http.Client{Timeout:2*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}

func ValidateRemoteURL(raw string) error {
	u,err:=url.Parse(strings.TrimSpace(raw))
	if err!=nil||u.Hostname()==""||(u.Scheme!="http"&&u.Scheme!="https")||u.User!=nil||u.Fragment!=""||len(raw)>2048{return fmt.Errorf("请输入有效的 HTTP/HTTPS 批量查询地址")}
	return nil
}

// QueryRemote validates results against the requested addresses; it never
// sends non-public IPs and never follows redirects to a different service.
func QueryRemote(ctx context.Context,endpoint string,ips []string)(map[string]Region,error){
	out:=map[string]Region{}
	if err:=ValidateRemoteURL(endpoint);err!=nil{return out,err}
	requested:=map[string]string{}
	filtered:=make([]string,0,len(ips))
	for _,ip:=range ips{
		ip=strings.TrimSpace(ip)
		if !IsPublicIP(ip){continue}
		key:=net.ParseIP(ip).String()
		if _,ok:=requested[key];ok{continue}
		requested[key]=ip;filtered=append(filtered,ip)
		if len(filtered)>=100{break}
	}
	if len(filtered)==0{return out,nil}
	payload,err:=json.Marshal(filtered);if err!=nil{return out,err}
	req,err:=http.NewRequestWithContext(ctx,http.MethodPost,endpoint,bytes.NewReader(payload));if err!=nil{return out,err}
	req.Header.Set("Content-Type","application/json")
	resp,err:=remoteClient.Do(req);if err!=nil{return out,fmt.Errorf("归属地 API 请求失败")}
	defer resp.Body.Close()
	if resp.StatusCode!=http.StatusOK{return out,fmt.Errorf("归属地 API HTTP %d",resp.StatusCode)}
	body,err:=io.ReadAll(io.LimitReader(resp.Body,512*1024+1))
	if err!=nil||len(body)>512*1024{return out,fmt.Errorf("归属地 API 响应无效或过大")}
	var items []remoteBatchItem
	if err:=json.Unmarshal(body,&items);err!=nil||items==nil{return out,fmt.Errorf("归属地 API 需要返回兼容 ip-api 的 JSON 数组")}
	for _,item:=range items{
		if !strings.EqualFold(item.Status,"success"){continue}
		parsed:=net.ParseIP(strings.TrimSpace(item.Query));if parsed==nil{continue}
		ip,ok:=requested[parsed.String()];if !ok{continue}
		country:=translateCountry(trimField(item.Country));if country==""{continue}
		province,city,district:=trimField(item.RegionName),trimField(item.City),trimField(item.District)
		if len(country)>128||len(province)>128||len(city)>128||len(district)>128{continue}
		label:=country
		if country=="中国"{label=chinaLabel(province,city,district);province=normalizeProvinceKey(province)}
		out[ip]=Region{Country:country,Province:province,City:city,District:district,Label:label}
	}
	return out,nil
}
func (s *Service) RemoteEnrichBatch(ctx context.Context,endpoint string,ips []string)map[string]Region{
	if strings.TrimSpace(endpoint)==""{endpoint=defaultRemoteBatchURL}
	out,_:=QueryRemote(ctx,endpoint,ips);return out
}
func formatRemoteLabel(country,province,city string)string{
	country=translateCountry(country)
	if country=="中国"{return chinaLabel(province,city,"")}
	return country
}
func IsPublicIP(ip string)bool{
	p:=net.ParseIP(strings.TrimSpace(ip))
	if p==nil||!p.IsGlobalUnicast()||p.IsPrivate()||p.IsLoopback()||p.IsLinkLocalUnicast(){return false}
	if v4:=p.To4();v4!=nil&&v4[0]==100&&v4[1]>=64&&v4[1]<=127{return false}
	return true
}
