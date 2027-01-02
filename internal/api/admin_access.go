package api

import (
 "context"
 "encoding/json"
 "fmt"
 "net"
 "net/http"
 "net/netip"
 "strings"
 "sync"

 "github.com/fonu/fonu/internal/settings"
)

// This policy belongs exclusively to the management listener, never the gateway.
type adminAccessConfig struct {
 LANOnly bool `json:"lan_only"`
 Allowed []string `json:"allowed"`
 TrustedProxies []string `json:"trusted_proxies"`
}
type adminAccessPolicy struct {
 config adminAccessConfig
 allowed []netip.Prefix
 proxies map[netip.Addr]bool
}
func adminIP(raw string)(netip.Addr,error){
 ip,err:=netip.ParseAddr(strings.TrimSpace(raw))
 if err!=nil||ip.Zone()!=""{return netip.Addr{},fmt.Errorf("无效 IP 地址：%s",raw)}
 ip=ip.Unmap()
 if ip.IsUnspecified()||ip.IsMulticast(){return netip.Addr{},fmt.Errorf("不允许使用未指定或组播地址")}
 return ip,nil
}
func compileAdminAccess(cfg adminAccessConfig)(adminAccessPolicy,error){
 p:=adminAccessPolicy{config:cfg,proxies:map[netip.Addr]bool{}}
 if len(cfg.Allowed)>128||len(cfg.TrustedProxies)>32{return p,fmt.Errorf("最多支持 128 条允许地址及 32 个可信代理")}
 p.config.Allowed=[]string{};p.config.TrustedProxies=[]string{}
 for _,raw:=range cfg.Allowed{
  raw=strings.TrimSpace(raw)
  var prefix netip.Prefix
  if strings.Contains(raw,"/"){
   parsed,err:=netip.ParsePrefix(raw)
   if err!=nil||parsed.Addr().Is4In6()||parsed.Bits()==0{return p,fmt.Errorf("无效或过宽的允许网段：%s",raw)}
   prefix=parsed.Masked()
  }else{
   ip,err:=adminIP(raw);if err!=nil{return p,err}
   prefix=netip.PrefixFrom(ip,ip.BitLen())
  }
  p.allowed=append(p.allowed,prefix);p.config.Allowed=append(p.config.Allowed,prefix.String())
 }
 for _,raw:=range cfg.TrustedProxies{
  ip,err:=adminIP(raw);if err!=nil{return p,fmt.Errorf("可信代理必须填写单个 IP，不能使用网段：%w",err)}
  p.proxies[ip]=true;p.config.TrustedProxies=append(p.config.TrustedProxies,ip.String())
 }
 return p,nil
}
func parseAdminAccess(raw string)(adminAccessPolicy,error){
 var cfg adminAccessConfig
 // Missing policy preserves existing installations' access behavior.
 if strings.TrimSpace(raw)!=""{
  if err:=json.Unmarshal([]byte(raw),&cfg);err!=nil{return adminAccessPolicy{},err}
 }
 return compileAdminAccess(cfg)
}
func adminPeer(r *http.Request)(netip.Addr,error){
 host,_,err:=net.SplitHostPort(r.RemoteAddr)
 if err!=nil{host=r.RemoteAddr}
 // Zone identifiers on actual socket addresses are interface metadata, not header data.
 ip,e:=netip.ParseAddr(host);if e!=nil{return netip.Addr{},e}
 return ip.WithZone("").Unmap(),nil
}
func (p adminAccessPolicy) client(r *http.Request)(netip.Addr,error){
 peer,err:=adminPeer(r);if err!=nil{return netip.Addr{},err}
 if viaDesktop(r){return peer,nil}
 forwarded:=r.Header.Values("X-Forwarded-For")
 if !p.proxies[peer]{
  // A forwarded request from an unconfigured proxy is not direct LAN access.
  // Never trust a caller-supplied address or fall back to a private proxy IP.
  for _,key:=range []string{"X-Forwarded-For","Forwarded","X-Real-IP","CF-Connecting-IP","True-Client-IP","X-Forwarded-Host","X-Forwarded-Proto"}{
   if len(r.Header.Values(key))>0{return netip.Addr{},fmt.Errorf("未配置的反向代理来源")}
  }
  return peer,nil
 }
 if len(forwarded)==0{return netip.Addr{},fmt.Errorf("可信代理未提供 X-Forwarded-For")}
 chain:=strings.Split(strings.Join(forwarded,","),",")
 if len(chain)>32{return netip.Addr{},fmt.Errorf("代理链过长")}
 ips:=make([]netip.Addr,0,len(chain))
 for _,item:=range chain{ip,e:=adminIP(item);if e!=nil{return netip.Addr{},e};ips=append(ips,ip)}
 // Walk from the socket peer toward the client; ignore untrusted left-side claims.
 for i:=len(ips)-1;i>=0;i--{if !p.proxies[ips[i]]{return ips[i],nil}}
 return netip.Addr{},fmt.Errorf("代理链缺少客户端地址")
}
func (p adminAccessPolicy) allows(r *http.Request)bool{
 if !p.config.LANOnly{return true}
 ip,err:=p.client(r);if err!=nil{return false}
 if ip.IsLoopback()||ip.IsPrivate(){return true}
 for _,prefix:=range p.allowed{if prefix.Contains(ip){return true}}
 return false
}
func readAdminAccess(ctx context.Context,store *settings.Store)(adminAccessPolicy,error){
 raw,err:=store.Get(ctx,settings.KeyAdminAccess);if err!=nil{return adminAccessPolicy{},err}
 return parseAdminAccess(raw)
}
func restrictAdminAccess(store *settings.Store,next http.Handler)http.Handler{
 if store==nil{return next}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  // Health probe exposes only a constant response, not management data.
  if r.URL.Path=="/healthz"&&(r.Method==http.MethodGet||r.Method==http.MethodHead){next.ServeHTTP(w,r);return}
  policy,err:=readAdminAccess(r.Context(),store)
  if err!=nil{w.Header().Set("Cache-Control","no-store");writeError(r,w,http.StatusServiceUnavailable,"后台访问策略暂不可用");return}
  if !policy.allows(r) {
   w.Header().Set("Cache-Control", "no-store")
   if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") && strings.Contains(r.Header.Get("Accept"), "text/html") {
    w.Header().Set("Content-Type", "text/html; charset=utf-8")
    w.Header().Set("Content-Security-Policy", "default-src 'none'")
    w.WriteHeader(http.StatusForbidden)
    _, _ = w.Write([]byte(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Fonu · 访问受限</title><h1>后台仅允许内网或指定 IP 访问</h1><p>已连接到 Fonu，但当前来源不在允许范围内（403）。</p><p>请通过内网或已授权的 VPN 登录，在「系统设置 → 账户安全」中添加允许的地址。使用反向代理时，请检查可信代理和来源地址设置。</p></html>`))
    return
   }
   writeError(r,w,http.StatusForbidden,"后台仅允许内网或指定 IP 访问")
   return
  }
  next.ServeHTTP(w,r)
 })
}
type adminAccessHandler struct{store *settings.Store;mu sync.Mutex}
func newAdminAccessHandler(store *settings.Store)*adminAccessHandler{return &adminAccessHandler{store:store}}
type adminAccessResponse struct{
 Config adminAccessConfig `json:"config"`
 Peer string `json:"peer"`
 Client string `json:"client"`
 SourceWarning string `json:"source_warning,omitempty"`
}
func adminAccessInfo(p adminAccessPolicy,r *http.Request)adminAccessResponse{
 out:=adminAccessResponse{Config:p.config}
 if ip,err:=adminPeer(r);err==nil{out.Peer=ip.String()}
 if ip,err:=p.client(r);err==nil{out.Client=ip.String()}else{out.SourceWarning=err.Error()}
 return out
}
func(h *adminAccessHandler)Get(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 p,err:=readAdminAccess(r.Context(),h.store);if err!=nil{writeError(r,w,500,"读取后台访问策略失败");return}
 writeJSON(w,200,adminAccessInfo(p,r))
}
func(h *adminAccessHandler)Put(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 h.mu.Lock();defer h.mu.Unlock()
 // Recheck under the writer lock in case another administrator changed the policy.
 old,err:=readAdminAccess(r.Context(),h.store);if err!=nil{writeError(r,w,503,"读取后台访问策略失败");return}
 if !old.allows(r){writeError(r,w,403,"当前来源已不允许访问后台");return}
 var cfg adminAccessConfig
 decoder:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10));decoder.DisallowUnknownFields()
 if err:=decoder.Decode(&cfg);err!=nil{writeError(r,w,400,"后台访问策略格式无效");return}
 p,err:=compileAdminAccess(cfg);if err!=nil{writeError(r,w,400,err.Error());return}
 // Never save a policy that would lock out the current administrator.
 if !p.allows(r){writeError(r,w,400,"新策略会阻止当前连接，请先通过内网直连或配置正确的可信代理及允许地址");return}
 raw,err:=json.Marshal(p.config);if err!=nil{writeError(r,w,500,"编码后台访问策略失败");return}
 if err:=h.store.Set(r.Context(),settings.KeyAdminAccess,string(raw));err!=nil{writeError(r,w,500,"保存后台访问策略失败");return}
 writeJSON(w,200,adminAccessInfo(p,r))
}
