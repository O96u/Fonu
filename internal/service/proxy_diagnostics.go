package service

import (
 "context"
 "crypto/x509"
 "crypto/tls"
 "encoding/json"
 "net/http/httptrace"
 "sync"
 "syscall"
 "strings"
 "github.com/fonu/fonu/internal/proxy"
 "errors"
 "fmt"
 "net"
 "net/http"
 "net/url"
 "time"

 "github.com/fonu/fonu/internal/validate"
)

type ProxyDiagnostic struct {
 ID int64 `json:"id"`
 Upstream string `json:"upstream"`
 CheckedAt string `json:"checked_at"`
 State string `json:"state"`
 DurationMS int64 `json:"duration_ms"`
 HTTPStatus int `json:"http_status"`
 Detail string `json:"detail"`
 Metrics DiagnosticMetrics `json:"metrics"`
}

type DiagnosticMetrics struct{
 DurationUS *int64 `json:"duration_us,omitempty"`
 DNSUS *int64 `json:"dns_us,omitempty"`
 TCPUS *int64 `json:"tcp_us,omitempty"`
 TLSUS *int64 `json:"tls_us,omitempty"`
 TTFBUS *int64 `json:"ttfb_us,omitempty"`
 FailureStage string `json:"failure_stage,omitempty"`
 TLSVerification string `json:"tls_verification,omitempty"`
 FrontendBindings []FrontendDiagnostic `json:"frontend_bindings,omitempty"`
 FrontendTotal int `json:"frontend_total,omitempty"`
 FrontendState string `json:"frontend_state,omitempty"`
 RuleUpdatedAt string `json:"rule_updated_at,omitempty"`
 DNSMS *int64 `json:"dns_ms,omitempty"`
 TCPMS *int64 `json:"tcp_ms,omitempty"`
 TLSMS *int64 `json:"tls_ms,omitempty"`
 TTFBMS *int64 `json:"ttfb_ms,omitempty"`
 RemoteAddress string `json:"remote_address,omitempty"`
 Protocol string `json:"protocol,omitempty"`
 TLSVersion string `json:"tls_version,omitempty"`
 CertificateExpires string `json:"certificate_expires,omitempty"`
 Frontend *FrontendDiagnostic `json:"frontend,omitempty"`
}
func elapsedMS(t time.Time)*int64{if t.IsZero(){return nil};n:=time.Since(t).Milliseconds();return &n}

// Only the saved upstream is probed. No arbitrary request URL, redirects,
// proxy environment, authorization headers or response body downloads.
func elapsedUS(t time.Time)*int64{if t.IsZero(){return nil};n:=time.Since(t).Microseconds();return &n}
func probeProxy(ctx context.Context, upstream string) ProxyDiagnostic {
 return probeProxyWithPolicy(ctx,upstream,false)
}
func probeProxyWithPolicy(ctx context.Context, upstream string, skipVerify bool) ProxyDiagnostic {
 start:=time.Now()
 out:=ProxyDiagnostic{Upstream:upstream,CheckedAt:start.UTC().Format(time.RFC3339Nano),State:"failed"}
 var mu sync.Mutex
 metrics:=DiagnosticMetrics{}
 finish:=func(state,detail string)ProxyDiagnostic{mu.Lock();metrics.DurationUS=elapsedUS(start);out.Metrics=metrics;mu.Unlock();out.State=state;out.Detail=detail;out.DurationMS=*out.Metrics.DurationUS/1000;return out}
 target,err:=validate.Upstream(upstream);if err!=nil{metrics.FailureStage="configuration";return finish("invalid","目标地址无效，请检查上游配置")}
 if strings.HasPrefix(target,"https://"){metrics.TLSVerification="strict";if skipVerify{metrics.TLSVerification="skipped_by_rule"}}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 tr:=&http.Transport{DialContext:(&net.Dialer{Timeout:3*time.Second}).DialContext,TLSHandshakeTimeout:3*time.Second,ResponseHeaderTimeout:4*time.Second,DisableKeepAlives:true,MaxResponseHeaderBytes:64<<10,TLSClientConfig:&tls.Config{InsecureSkipVerify:skipVerify},ForceAttemptHTTP2:true}
 defer tr.CloseIdleConnections()
 client:=&http.Client{Transport:tr,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodHead,target,nil);if err!=nil{return finish("invalid","目标地址无效")}
 var dnsStart,tlsStart time.Time
 attempts:=map[string]time.Time{}
 trace:=&httptrace.ClientTrace{
 DNSStart:func(httptrace.DNSStartInfo){mu.Lock();dnsStart=time.Now();mu.Unlock()},
 DNSDone:func(httptrace.DNSDoneInfo){mu.Lock();metrics.DNSMS=elapsedMS(dnsStart);metrics.DNSUS=elapsedUS(dnsStart);mu.Unlock()},
 ConnectStart:func(network,addr string){mu.Lock();attempts[network+" "+addr]=time.Now();mu.Unlock()},
 ConnectDone:func(network,addr string,err error){mu.Lock();if err==nil{metrics.TCPMS=elapsedMS(attempts[network+" "+addr]);metrics.TCPUS=elapsedUS(attempts[network+" "+addr])};delete(attempts,network+" "+addr);mu.Unlock()},
 TLSHandshakeStart:func(){mu.Lock();tlsStart=time.Now();mu.Unlock()},
 TLSHandshakeDone:func(state tls.ConnectionState,err error){mu.Lock();defer mu.Unlock();metrics.TLSMS=elapsedMS(tlsStart);metrics.TLSUS=elapsedUS(tlsStart);if state.Version!=0{metrics.TLSVersion=tls.VersionName(state.Version)};if len(state.PeerCertificates)>0{metrics.CertificateExpires=state.PeerCertificates[0].NotAfter.UTC().Format(time.RFC3339)}},
 GotConn:func(info httptrace.GotConnInfo){mu.Lock();defer mu.Unlock();if info.Conn!=nil{metrics.RemoteAddress=info.Conn.RemoteAddr().String()}},
 GotFirstResponseByte:func(){mu.Lock();metrics.TTFBMS=elapsedMS(start);metrics.TTFBUS=elapsedUS(start);mu.Unlock()},
 }
 req=req.WithContext(httptrace.WithClientTrace(req.Context(),trace))
 req.Header.Set("User-Agent","Fonu-Diagnostics")
 res,err:=client.Do(req)
 if err!=nil{
  var unknown x509.UnknownAuthorityError
  var invalid x509.CertificateInvalidError
  var hostname x509.HostnameError
  var dns *net.DNSError
  var netErr net.Error
  mu.Lock()
  stage:="tcp";if metrics.RemoteAddress!=""{stage="http"}else if !tlsStart.IsZero(){stage="tls"}else if !dnsStart.IsZero()&&metrics.DNSUS==nil{stage="dns"}
  if errors.As(err,&dns){stage="dns"}
  if errors.As(err,&unknown)||errors.As(err,&invalid)||errors.As(err,&hostname){stage="tls"}
  metrics.FailureStage=stage;mu.Unlock()
  switch{
  case errors.As(err,&unknown)||errors.As(err,&invalid)||errors.As(err,&hostname):return finish("tls_error","上游证书校验失败，请检查证书有效期、域名及信任链")
  case errors.Is(err,context.DeadlineExceeded)||(errors.As(err,&netErr)&&netErr.Timeout()):return finish("timeout",map[string]string{"dns":"DNS 解析超时，请检查 DNS","tcp":"TCP 连接超时，请检查上游服务、防火墙及网络","tls":"TLS 握手超时，请检查 HTTPS 配置","http":"等待 HTTP 响应超时，请检查上游应用负载"}[stage])
  case errors.As(err,&dns):return finish("dns_error","目标域名解析失败，请检查上游 DNS")
  case errors.Is(err,syscall.ECONNREFUSED):return finish("failed","连接被拒绝，请检查上游是否启动及端口是否正确")
  default:
   if stage=="tls"{return finish("tls_error","TLS 握手失败，请检查上游协议和证书")}
   var ue *url.Error
   if errors.As(err,&ue){return finish("failed","无法完成 HTTP 请求：检查上游服务、端口及 TLS")}
   return finish("failed","无法完成 HTTP 请求")
  }
 }
 defer res.Body.Close()
 out.HTTPStatus=res.StatusCode
 mu.Lock();metrics.Protocol=res.Proto;mu.Unlock()
 switch{
 case res.StatusCode==405||res.StatusCode==501:return finish("head_unsupported","上游不支持 HEAD；连接可达，未发送 GET 或验证应用功能")
 case res.StatusCode>=500:return finish("http_error","上游服务返回 5xx，请检查应用日志与依赖服务")
 case res.StatusCode==401||res.StatusCode==403:return finish("http_restricted","上游已响应，但要求认证或拒绝访问；本次不发送凭据")
 case res.StatusCode>=400:return finish("http_client_error","上游已响应但返回 4xx，请检查目标路径或应用访问策略")
 case res.StatusCode>=300:return finish("reachable","上游返回重定向；未跟随跳转，目标应用未验证")
 default:return finish("reachable","上游 HTTP 请求成功；不代表前端或公网访问正常")
 }
}

func(s *ProxyService) ProxyDiagnostics(ctx context.Context,id int64)([]ProxyDiagnostic,error){
 if _,err:=s.Get(ctx,id);err!=nil{return nil,err}
 rows,err:=s.db.QueryContext(ctx,"SELECT id,upstream,checked_at,state,duration_ms,http_status,detail,metrics_json FROM proxy_diagnostics WHERE rule_id=? ORDER BY id DESC LIMIT 5",id)
 if err!=nil{return nil,err};defer rows.Close()
 out:=[]ProxyDiagnostic{}
 for rows.Next(){var d ProxyDiagnostic;var raw string;if err:=rows.Scan(&d.ID,&d.Upstream,&d.CheckedAt,&d.State,&d.DurationMS,&d.HTTPStatus,&d.Detail,&raw);err!=nil{return nil,err};_ = json.Unmarshal([]byte(raw),&d.Metrics);out=append(out,d)}
 return out,rows.Err()
}
func(s *ProxyService) RunProxyDiagnostic(ctx context.Context,id int64)(ProxyDiagnostic,error){
 r,err:=s.Get(ctx,id);if err!=nil{return ProxyDiagnostic{},err}
 // Both probes share a five-second deadline; no DNS-resolved frontend address is dialed.
 frontResults:=make(chan []FrontendDiagnostic,1)
 endpoints:=r.Endpoints()
 frontState:="disabled"
 if r.Enabled{frontState="unavailable"}
 if s.live!=nil&&r.Enabled&&len(endpoints)>0{
  frontState="checked"
  go func(){frontResults<-probeFrontendBindings(ctx,endpoints,r.ListenIPv4,r.ListenIPv6,r.HTTPSEnabled)}()
 }else{frontResults<-nil}
 policy:=proxy.RuleForAPI(r).Security.ProxySSLVerifyOff
 d:=probeProxyWithPolicy(ctx,r.Upstream,policy&&strings.HasPrefix(r.Upstream,"https://"))
 fronts:=<-frontResults
 d.Metrics.RuleUpdatedAt=r.UpdatedAt.UTC().Format(time.RFC3339Nano);d.Metrics.FrontendState=frontState;d.Metrics.FrontendTotal=len(endpoints);d.Metrics.FrontendBindings=fronts
 if len(fronts)>0{d.Metrics.Frontend=&fronts[0]}
 if ctx.Err()!=nil{return d,ctx.Err()}
 current,err:=s.Get(ctx,id);if err!=nil{return d,err}
 if !current.UpdatedAt.Equal(r.UpdatedAt)||current.Upstream!=r.Upstream||current.Enabled!=r.Enabled{return d,fmt.Errorf("规则已变化，请重新检测")}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return d,err};defer tx.Rollback()
 raw,err:=json.Marshal(d.Metrics);if err!=nil{return d,err}
 result,err:=tx.ExecContext(ctx,"INSERT INTO proxy_diagnostics(rule_id,upstream,checked_at,state,duration_ms,http_status,detail,metrics_json) SELECT id,?,?,?,?,?,?,? FROM proxy_rules WHERE id=? AND upstream=?",d.Upstream,d.CheckedAt,d.State,d.DurationMS,d.HTTPStatus,d.Detail,string(raw),id,r.Upstream)
 if err!=nil{return d,err}
 if n,err:=result.RowsAffected();err!=nil||n!=1{return d,fmt.Errorf("规则已变化，请重新检测")}
 d.ID,err=result.LastInsertId();if err!=nil{return d,err}
 if _,err=tx.ExecContext(ctx,"DELETE FROM proxy_diagnostics WHERE rule_id=? AND id NOT IN (SELECT id FROM proxy_diagnostics WHERE rule_id=? ORDER BY id DESC LIMIT 5)",id,id);err!=nil{return d,err}
 return d,tx.Commit()
}
