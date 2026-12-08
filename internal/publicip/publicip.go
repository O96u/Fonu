package publicip

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/url"
 "net/netip"
 "sync"
	"net"
	"net/http"
	"strings"
	"time"
)

var ipv4Providers = []string{
	"https://ipv4.icanhazip.com",
	"https://ifconfig.me/ip",
	"https://myip.ipip.net",
	"https://api.ipify.org",
}

var ipv6Providers = []string{
	"https://ipv6.icanhazip.com",
	"https://api6.ipify.org",
	"https://api64.ipify.org",
}

// Probe the two address families independently; IPv4 failures cannot consume
// the IPv6 budget, and dual-stack providers are dialled on the requested family.
func Detect(ctx context.Context) (ipv4, ipv6 string, err error) {
 return DetectWithConfig(ctx, DefaultNetworkConfig())
}

type ProbeResult struct {
 IPv4 string `json:"public_ipv4"`
 IPv6 string `json:"public_ipv6"`
 IPv4Error string `json:"ipv4_error"`
 IPv6Error string `json:"ipv6_error"`
 IPv4Source string `json:"ipv4_source,omitempty"`
 IPv6Source string `json:"ipv6_source,omitempty"`
 IPv4Detail string `json:"ipv4_detail,omitempty"`
 IPv6Detail string `json:"ipv6_detail,omitempty"`
 ElapsedMS int64 `json:"elapsed_ms"`
}

func DetectWithConfig(ctx context.Context, cfg NetworkConfig) (ipv4, ipv6 string, err error) {
 result,err:=ProbeWithConfig(ctx,cfg)
 if err!=nil{return "","",err}
 if result.IPv4!=""||result.IPv6!=""{return result.IPv4,result.IPv6,nil}
 return "","",fmt.Errorf("未检测到公网 IP：%s",result.IPv4Error+"；IPv6："+result.IPv6Error)
}

// ProbeWithConfig returns an explicit result for each address family, including
// partial or total probe failure. Both families share a bounded wall-clock budget.
func ProbeWithConfig(ctx context.Context,cfg NetworkConfig)(ProbeResult,error){
 if err:=cfg.Validate();err!=nil{return ProbeResult{},err}
 start:=time.Now()
 ctx,cancel:=context.WithTimeout(ctx,probeTimeout);defer cancel()
 cfg = cfg.Normalize()
 v4,v6:=make(chan familyResult,1),make(chan familyResult,1)
 go func(){v4<-resolveFamily(ctx,cfg.IPv4Method,cfg.IPv4Interface,cfg.IPv4Sources,false,cfg.PublicDNS,interfaceIP,probeHTTP)}()
 go func(){v6<-resolveFamily(ctx,cfg.IPv6Method,cfg.IPv6Interface,cfg.IPv6Sources,true,cfg.PublicDNS,interfaceIP,probeHTTP)}()
 a,b:=<-v4,<-v6
 for i, r := range []familyResult{a,b} {
  slog.Debug("public IP probe", "family", []string{"IPv4","IPv6"}[i], "source",r.source,"detail",r.detail,"error",probeError(r.err))
 }
 return ProbeResult{IPv4:a.ip,IPv6:b.ip,IPv4Error:familyError(a),IPv6Error:familyError(b),IPv4Source:a.source,IPv6Source:b.source,IPv4Detail:a.detail,IPv6Detail:b.detail,ElapsedMS:time.Since(start).Milliseconds()},nil
}

func probeError(err error)string{
 if err==nil{return ""}
 if err==context.DeadlineExceeded||strings.Contains(err.Error(),"timeout")||strings.Contains(err.Error(),"deadline exceeded"){return "探测超时"}
 if err==context.Canceled{return "探测已取消"}
 switch err.Error(){
 case "invalid ip response","no ipv4","no ipv6","private ipv4","private ipv6":return "响应不是有效的对应公网 IP"
 }
 if strings.HasPrefix(err.Error(),"http "){return "探测服务返回 "+err.Error()}
 return "无法连接探测服务，请检查网络或检测地址"
}

func detectClientWithDNS(network, dns string)*http.Client{
 dialer:=&net.Dialer{Timeout:3*time.Second,KeepAlive:-1}
 if server := dnsServers[dns]; server != "" {
  dialer.Resolver = &net.Resolver{PreferGo:true,Dial:func(ctx context.Context, network, _ string)(net.Conn,error){
   d:=net.Dialer{Timeout:2*time.Second}
   return d.DialContext(ctx,network,server)
  }}
 }
 return &http.Client{Timeout:4*time.Second,
 Transport:&http.Transport{Proxy:nil,DisableKeepAlives:true,DialContext:func(ctx context.Context,_,addr string)(net.Conn,error){return dialer.DialContext(ctx,network,addr)}},
 CheckRedirect:func(req *http.Request,via []*http.Request)error{return http.ErrUseLastResponse},
 }
}

const probeTimeout = 10*time.Second
const httpConcurrency = 3

// Only the last successful endpoint per family is retained; never cache an IP.
var recentHTTP struct {
 sync.Mutex
 endpoints [2]string
}

func prioritizeHTTP(providers []string,v6 bool)[]string{
 recentHTTP.Lock()
 idx:=0;if v6{idx=1}
 preferred:=recentHTTP.endpoints[idx]
 recentHTTP.Unlock()
 ordered:=append([]string(nil),providers...)
 for i,p:=range ordered{if p==preferred{copy(ordered[1:i+1],ordered[:i]);ordered[0]=p;break}}
 return ordered
}

func rememberHTTP(endpoint string,v6 bool){
 recentHTTP.Lock();defer recentHTTP.Unlock()
 idx:=0;if v6{idx=1};recentHTTP.endpoints[idx]=endpoint
}

func detectFamily(ctx context.Context,providers []string,wantV6 bool)(string,error){
 ip,_,err:=probeHTTP(ctx,providers,wantV6,"system");return ip,err
}

type httpAttempt struct{ip,endpoint,host string;err error}

func probeHTTP(ctx context.Context,providers []string,wantV6 bool,dns string)(string,string,error){
 ctx,cancel:=context.WithTimeout(ctx,probeTimeout);defer cancel()
 network:="tcp4";if wantV6{network="tcp6"}
 client:=detectClientWithDNS(network,dns);defer client.CloseIdleConnections()
 ordered:=prioritizeHTTP(providers,wantV6)
 if len(ordered)==0{return "","",fmt.Errorf("没有可用探测服务")}
 var lastErr error
 // A second round only happens after the first round completely failed.
 // Workers are bounded per family; the first valid response cancels the rest.
 for round:=0;round<2;round++{
  if err:=ctx.Err();err!=nil{return "","",err}
  roundCtx,stop:=context.WithCancel(ctx)
  jobs:=make(chan string,len(ordered));results:=make(chan httpAttempt,len(ordered))
  for _,endpoint:=range ordered{jobs<-endpoint};close(jobs)
  for i:=0;i<min(httpConcurrency,len(ordered));i++{go func(){
   for endpoint:=range jobs{
    if roundCtx.Err()!=nil{return}
    started:=time.Now()
    ip,err:=fetchIP(roundCtx,client,endpoint,wantV6)
    host:="";if u,e:=url.Parse(endpoint);e==nil{host=u.Hostname()}
    if roundCtx.Err()==nil{
     slog.Debug("public IP HTTP source","module","DDNS","ipv6",wantV6,"host",host,"elapsed_ms",time.Since(started).Milliseconds(),"error",probeError(err))
    }
    results<-httpAttempt{ip:ip,endpoint:endpoint,host:host,err:err}
   }
  }()}
  for range ordered{
   select{
   case <-ctx.Done():stop();return "","",ctx.Err()
   case result:=<-results:
    if result.err==nil && ctx.Err()==nil{
     stop();rememberHTTP(result.endpoint,wantV6);return result.ip,result.host,nil
    }
    if result.err!=nil{lastErr=result.err}
   }
  }
  stop()
 }
 if lastErr==nil{lastErr=fmt.Errorf("没有可用探测服务")}
 return "","",lastErr
}

func fetchIP(ctx context.Context, client *http.Client, url string, wantV6 bool) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 129))
	if err != nil {
		return "", err
	}
	if len(body)>128{return "",fmt.Errorf("invalid ip response")}
	ip := strings.TrimSpace(string(body))
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", fmt.Errorf("invalid ip response")
	}
	if wantV6 && parsed.To4() != nil {
		return "", fmt.Errorf("no ipv6")
	}
	if !wantV6 && parsed.To4() == nil {
		return "", fmt.Errorf("no ipv4")
	}
	if !wantV6 && !IsPublicIPv4(ip) {
		return "", fmt.Errorf("private ipv4")
	}
	if wantV6 && !IsPublicIPv6(ip) {
		return "", fmt.Errorf("private ipv6")
	}
	addr,err:=netip.ParseAddr(ip)
 if err!=nil||!eligibleAddress(interfaceAddress{ip:addr},wantV6){
  if wantV6{return "",fmt.Errorf("private ipv6")}
  return "",fmt.Errorf("private ipv4")
 }
 return addr.String(), nil
}

func IsPublicIPv4(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() == nil {
		return false
	}
	return !parsed.IsPrivate() && !parsed.IsLoopback() && !parsed.IsLinkLocalUnicast() && !parsed.IsUnspecified()
}

func IsPublicIPv6(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil || parsed.To4() != nil {
		return false
	}
	return !parsed.IsPrivate() && !parsed.IsLoopback() && !parsed.IsLinkLocalUnicast() && !parsed.IsUnspecified()
}
