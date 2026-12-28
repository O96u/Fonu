package nativegateway

import (
 "crypto/sha256"
 "crypto/subtle"
 "crypto/tls"
 "encoding/json"
 "fmt"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "sync/atomic"
 "time"

 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/validate"
 "golang.org/x/crypto/bcrypt"
)

// Compile builds an immutable candidate without opening sockets or contacting
// upstreams. An incompatible configuration never yields an activatable snapshot.
type CompileOptions struct {
 IgnoreLocalTelemetry bool
 GlobalBlacklist,GlobalWhitelist,Trusted,China []string
 GlobalWhitelistWAF string
 GlobalRegion proxy.RegionPolicy
 RegionLookup func(string)(string,string,string,string)
 RegionCIDRs func(proxy.RegionPolicy)([]netip.Prefix,error)
 compiledRegionSets map[string]prefixes
 TrustedHeader string
 GlobalCustom bool
 Certificate func(string)(*tls.Certificate,error)
 Engine *Engine
 WAFDefaultMode string
 WAFProfiles proxy.WAFProfiles
 OnDecision func(proxy.Rule,*http.Request,Decision)
 OnAccess func(logstore.AccessEntry)
 OnBytes ByteObserver
 Transport http.RoundTripper
 previous *Snapshot
}
type Issue struct{
 RuleID int64 `json:"rule_id"`
 Service string `json:"service"`
 Code string `json:"code"`
 Message string `json:"message"`
}
type Compatibility struct{
 Rules int `json:"rules"`
 Compatible int `json:"compatible"`
 Listeners int `json:"listeners"`
 Routes int `json:"routes"`
 LowPorts []int `json:"low_ports"`
 Issues []Issue `json:"issues"`
 Ready bool `json:"ready"`
 WAFOff int `json:"waf_off"`
 WAFDetect int `json:"waf_detect"`
 WAFBlock int `json:"waf_block"`
}
type ListenerKey struct{Network string;Port int}
type route struct{handler http.Handler;cert *tls.Certificate;minTLS uint16;redirect bool;pathAccess *proxy.PathAccessConfig;ruleID int64}
type listener struct{secure bool;routes map[string]route}
type Snapshot struct {
 listeners map[ListenerKey]*listener
 transports map[bool]*http.Transport
 retired atomic.Bool
 limits map[int64]*requestLimits
 admissions map[int64]*wafAdmission
 engines map[string]*Engine
 whitelistEngines map[string]*Engine
 whitelistPolicies map[int64]whitelistPolicy
 bans map[int64]*wafBanState
 regionPolicies,regionCIDRsV4,regionCIDRsV6 int
 regionSets map[string]prefixes
 accessSink func(logstore.AccessEntry)
 accessClient func(*http.Request)netip.Addr
}

// Only internally created transports belong to a snapshot. Injected transports
// remain owned by the caller. Active requests are not interrupted by retirement.
func (s *Snapshot) retire() {
 if s==nil{return}
 s.retired.Store(true)
 s.closeIdle()
}
func (s *Snapshot) closeIdle() {
 for _,tr:=range s.transports{tr.CloseIdleConnections()}
}
func (s *Snapshot) transport(external http.RoundTripper,skipVerify bool) http.RoundTripper {
 if external!=nil{return external}
 if tr:=s.transports[skipVerify];tr!=nil{return tr}
 tr:=newUpstreamTransport(skipVerify)
 s.transports[skipVerify]=tr
 return tr
}
type prefixes map[netip.Prefix]struct{}
func parsePrefixes(values []string)(prefixes,error){
 p:=prefixes{}
 for _,v:=range values{
  v=strings.TrimSpace(v);if v==""{continue}
  prefix,err:=netip.ParsePrefix(v)
  if err!=nil{
   ip,e:=netip.ParseAddr(v);if e!=nil||ip.Zone()!=""{return nil,fmt.Errorf("invalid IP/CIDR")}
   ip=ip.Unmap();prefix=netip.PrefixFrom(ip,ip.BitLen())
  }
  if prefix.Addr().Is4In6(){if prefix.Bits()<96{return nil,fmt.Errorf("ambiguous mapped prefix")};prefix=netip.PrefixFrom(prefix.Addr().Unmap(),prefix.Bits()-96)}
  p[prefix.Masked()]=struct{}{}
 }
 return p,nil
}
func(p prefixes)contains(ip netip.Addr)bool{
 if !ip.IsValid(){return false}
 ip=ip.Unmap()
 for n:=ip.BitLen();n>=0;n--{if _,ok:=p[netip.PrefixFrom(ip,n).Masked()];ok{return true}}
 return false
}
func resolvedIP(r *http.Request,trusted prefixes,header string)netip.Addr{
 h,_,err:=net.SplitHostPort(r.RemoteAddr);if err!=nil{return netip.Addr{}}
 ip,_:=netip.ParseAddr(h);ip=ip.Unmap()
 if !trusted.contains(ip){return ip}
 raw:=r.Header.Values(header);if len(raw)==0{return ip}
 if header!="X-Forwarded-For"{
  if len(raw)!=1{return ip}
  v,e:=netip.ParseAddr(strings.TrimSpace(raw[0]));if e!=nil||v.Zone()!=""{return ip};return v.Unmap()
 }
 chain:=strings.Split(strings.Join(raw,","),",");if len(chain)>64{return ip}
 current:=ip
 for i:=len(chain)-1;i>=0;i--{
  if !trusted.contains(current){break}
  v,e:=netip.ParseAddr(strings.TrimSpace(chain[i]));if e!=nil||v.Zone()!=""{return ip}
  current=v.Unmap()
 }
 return current
}
var sensitivePath=regexp.MustCompile("(?i)(^|/)[.](env([./]|$)|git(/|$)|svn(/|$))")
func rejectPath(w http.ResponseWriter,r *http.Request){
 if rw,ok:=w.(*accessResponse);ok{rw.policyReason="path_access"}
 writeGatewayError(w,r,http.StatusForbidden,"path access denied")
}
func policy(rule proxy.Rule,opts CompileOptions,globalDeny,globalAllow,trusted,china prefixes,next http.Handler,limits *requestLimits)(http.Handler,error){
 sec:=rule.Security.Normalize()
 if err:=proxy.ValidateSecurity(sec);err!=nil{return nil,err}
 deny,err:=parsePrefixes(sec.IPBlacklist);if err!=nil{return nil,err}
 allow,err:=parsePrefixes(sec.IPWhitelist);if err!=nil{return nil,err}
 private,err:=parsePrefixes(proxy.DefaultPrivateCIDRs);if err!=nil{return nil,err}
 white:=whitelistPolicy{global:globalAllow,local:allow,globalMode:proxy.EffectiveWhitelistWAF("",opts.GlobalWhitelistWAF),localMode:proxy.EffectiveWhitelistWAF(sec.IPWhitelistWAF,opts.GlobalWhitelistWAF)}
 accessPolicy:=ipAccessPolicy{globalDeny:globalDeny,deny:deny,globalAllow:globalAllow,allow:allow,private:private,china:china,regionOnly:sec.ChinaOnly,allowlistOnly:sec.IPWhitelistMode,region:proxy.ResolveRegionPolicy(sec.RegionPolicy,opts.GlobalRegion),lookup:opts.RegionLookup}
 if opts.RegionCIDRs!=nil{accessPolicy.region=proxy.EffectiveRegionPolicy(sec.RegionPolicy,opts.GlobalRegion,sec.ChinaOnly);accessPolicy.regionOnly=false}
 if opts.RegionCIDRs!=nil&&(accessPolicy.region.Mode=="china"||accessPolicy.region.Mode=="allow"||accessPolicy.region.Mode=="deny") {
  key,_:=json.Marshal(accessPolicy.region)
  set,ok:=opts.compiledRegionSets[string(key)]
  if !ok{
   rows,err:=opts.RegionCIDRs(accessPolicy.region);if err!=nil{return nil,err}
   set=make(prefixes,len(rows));for _,p:=range rows{set[p.Masked()]=struct{}{}}
   if opts.compiledRegionSets!=nil{opts.compiledRegionSets[string(key)]=set}
  }
  accessPolicy.compiled=set;accessPolicy.compiledRegion=true;accessPolicy.lookup=nil
 }
 if sec.BasicAuthEnabled(){if _,err:=bcrypt.Cost([]byte(sec.BasicAuth.PasswordHash));err!=nil{return nil,fmt.Errorf("invalid Basic Auth hash")}}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  ip:=resolvedIP(r,trusted,opts.TrustedHeader)
  if sec.SafeHeaders||(rule.HTTPSEnabled&&sec.SecurityHeaders){w.Header().Set("X-Content-Type-Options","nosniff")}
  if sec.SafeHeaders{w.Header().Set("Referrer-Policy","strict-origin-when-cross-origin")}
  if rule.HTTPSEnabled&&sec.SecurityHeaders{w.Header().Set("Strict-Transport-Security","max-age=31536000; includeSubDomains");w.Header().Set("X-Frame-Options","SAMEORIGIN")}
  if reason:=accessPolicy.rejection(ip);reason!=""{if rw,ok:=w.(*accessResponse);ok{rw.policyReason=reason};writeGatewayError(w,r,403,"forbidden");return}
  redirectPath:=""
  if cfg:=sec.PathAccess;cfg!=nil&&cfg.Enabled{
   if !validPathRequest(r)||(!cfg.Allows(r.URL.Path)&&cfg.Redirect(r.URL.Path,r.Method)==""){rejectPath(w,r);return}
   redirectPath=cfg.Redirect(r.URL.Path,r.Method)
  }
  if sec.BlockSensitivePaths&&sensitivePath.MatchString(r.URL.Path){writeGatewayError(w,r,403,"forbidden");return}
  if len(sec.AllowedMethods)>0{
   permitted:=false;for _,m:=range sec.AllowedMethods{if r.Method==m{permitted=true;break}}
   if !permitted{http.Error(w,"method not allowed",405);return}
  }
  release,ok:=limits.acquire(ip)
  if !ok{writeGatewayError(w,r,http.StatusTooManyRequests,"request limit exceeded");return}
  defer release()
  {
   bodyMB:=sec.MaxBodyMB;if bodyMB==0{bodyMB=50}
   maxBytes:=int64(bodyMB)*1024*1024
   if r.ContentLength>maxBytes{http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
   if r.Body!=nil{r.Body=http.MaxBytesReader(w,r.Body,maxBytes)}
  }
  if sec.BasicAuthEnabled(){
   u,p,ok:=r.BasicAuth()
   valid:=bcrypt.CompareHashAndPassword([]byte(sec.BasicAuth.PasswordHash),[]byte(p))==nil
   if !ok||!valid||subtle.ConstantTimeCompare([]byte(u),[]byte(sec.BasicAuth.Username))!=1{
    w.Header().Set("WWW-Authenticate",`Basic realm="Restricted"`);http.Error(w,"unauthorized",401);return
   }
  }
  // A trusted HTTP proxy without a distinct validated client identity must not be exempt.
  mode:=white.mode(ip)
  if mode!=""&&trusted.contains(ip){mode=""}
  req:=r.Clone(withWhitelistMode(r.Context(),mode))
  if mode!=""{if m:=metricsFor(req);m!=nil{m.whitelistRequests.Add(1)}}
  _,port,_:=net.SplitHostPort(r.RemoteAddr);req.RemoteAddr=net.JoinHostPort(ip.String(),port)
  for _,h:=range []string{"Forwarded","X-Forwarded-For","X-Forwarded-Host","X-Forwarded-Proto","X-Forwarded-Port","X-Real-IP","X-Real-Proto","CF-Connecting-IP","True-Client-IP"}{req.Header.Del(h)}
  if redirectPath!=""{
   dest:=url.URL{Path:redirectPath,RawQuery:r.URL.RawQuery}
   http.Redirect(w,r,dest.String(),http.StatusTemporaryRedirect);return
  }
  if sec.PathAccess!=nil&&sec.PathAccess.Enabled{
   stripPathOverrideHeaders(req.Header,false)
   req.Trailer=nil
   req.Header.Del("Trailer")
   req=withApprovedPath(req)
  }
  next.ServeHTTP(w,req)
 }),nil
}
func Compile(rules []proxy.Rule,opts CompileOptions)(*Snapshot,Compatibility){
 opts.compiledRegionSets=map[string]prefixes{}
 report:=Compatibility{Issues:[]Issue{},LowPorts:[]int{}}
 snap:=&Snapshot{listeners:map[ListenerKey]*listener{},transports:map[bool]*http.Transport{},limits:map[int64]*requestLimits{},admissions:map[int64]*wafAdmission{},engines:map[string]*Engine{},whitelistEngines:map[string]*Engine{},whitelistPolicies:map[int64]whitelistPolicy{},bans:map[int64]*wafBanState{}}
 issue:=func(r proxy.Rule,code,msg string){report.Issues=append(report.Issues,Issue{r.ID,r.Name,code,msg})}
 if err:=proxy.ValidateRegionPolicy(opts.GlobalRegion,false);err!=nil{issue(proxy.Rule{},"global_region",err.Error())}else if opts.RegionCIDRs!=nil&&(opts.GlobalRegion.Mode=="china"||opts.GlobalRegion.Mode=="allow"||opts.GlobalRegion.Mode=="deny"){
  if _,err:=opts.RegionCIDRs(opts.GlobalRegion);err!=nil{issue(proxy.Rule{},"global_region",err.Error())}
 }
 if opts.GlobalCustom{issue(proxy.Rule{},"global_custom","全局历史手动配置需要转换")}
 gd,e1:=parsePrefixes(opts.GlobalBlacklist);ga,e2:=parsePrefixes(opts.GlobalWhitelist);tr,e3:=parsePrefixes(opts.Trusted);cn,e4:=parsePrefixes(opts.China)
 if e1!=nil||e2!=nil||e3!=nil||e4!=nil{issue(proxy.Rule{},"global_policy","全局 IP 策略或中国 IP 库格式无效")}
 snap.accessSink=opts.OnAccess
 snap.accessClient=func(req *http.Request)netip.Addr{return resolvedIP(req,tr,opts.TrustedHeader)}
 if opts.IgnoreLocalTelemetry{snap.accessClient=logClient(tr,opts.TrustedHeader)}
 if len(tr)>0&&opts.TrustedHeader!="X-Forwarded-For"&&opts.TrustedHeader!="X-Real-IP"&&opts.TrustedHeader!="CF-Connecting-IP"{issue(proxy.Rule{},"trusted_header","不支持的可信代理请求头")}
 low:=map[int]bool{}
 engines:=snap.engines
 if err:=proxy.ValidateWhitelistWAF(opts.GlobalWhitelistWAF,false);err!=nil{issue(proxy.Rule{},"whitelist_waf",err.Error())}
 if opts.WAFDefaultMode!=""&&proxy.ValidateWAFMode(opts.WAFDefaultMode,false)!=nil{issue(proxy.Rule{},"waf_mode","全局 WAF 模式无效")}
 profiles:=opts.WAFProfiles
 if len(profiles.Profiles)==0{profiles=proxy.DefaultWAFProfiles()}
 if err:=ValidateWAFProfiles(profiles);err!=nil{issue(proxy.Rule{},"waf_profiles",err.Error())}
 for _,r:=range rules{
  profile,profileErr:=profiles.Resolve(r.Security.WAFProfileID)
  if profileErr!=nil{issue(r,"waf_profile",profileErr.Error());continue}
  if !r.Enabled{continue}
  report.Rules++;before:=len(report.Issues)
  if r.LegacyConfigMode=="custom"{issue(r,"custom_rule","历史手动规则需要转换")}
  if r.HTTPRedirect&&!r.HTTPSEnabled{issue(r,"http_redirect","HTTP 跳转需要启用 HTTPS")}
  if !r.ListenIPv4&&!r.ListenIPv6{issue(r,"listen","没有启用监听地址族")}
  targetRaw,err:=validate.Upstream(r.Upstream);if err!=nil{issue(r,"upstream","上游地址无效")}
  if len(report.Issues)>before{continue}
  target,_:=url.Parse(targetRaw)
  rr:=r
  selected:=opts.Engine
  var bans *wafBanState
  var detectCompanion *Engine
  // Explicit configured modes override the legacy preview-only engine.
  if opts.WAFDefaultMode!=""||r.Security.WAFMode!=""||len(r.Security.WAFExceptions)>0||len(r.Security.WAFLargeBodyPaths)>0||r.Security.WAFProfileID!=""{
   mode:=Mode(proxy.EffectiveWAFMode(r.Security.WAFMode,opts.WAFDefaultMode))
   if err:=proxy.ValidateWAFMode(string(mode),false);err!=nil{issue(r,"waf_mode","WAF 模式无效");continue}
   if err:=validateProfileExceptions(r.Security.WAFExceptions,profile);err!=nil{issue(r,"waf_exception",err.Error());continue}
   switch mode{
   case Off: selected=nil;report.WAFOff++
   case Detect,Block:
    key:=wafEngineKey(mode,r.Security.WAFExceptions,r.Security.WAFLargeBodyPaths,profile)
    selected=engines[key]
    if selected==nil{
     if len(engines)>=8{issue(r,"waf_capacity","当前开发版最多支持 8 组不同的启用规则配置");continue}
     if mode==Detect{selected=snap.whitelistEngines[key]}
     if selected==nil&&opts.previous!=nil{selected=opts.previous.engines[key];if selected==nil&&mode==Detect{selected=opts.previous.whitelistEngines[key]}}
     if selected==nil{selected,err=newProfileEngine(mode,r.Security.WAFExceptions,r.Security.WAFLargeBodyPaths,profile)}
     if err!=nil{issue(r,"waf_compile","WAF 规则编译失败");continue}
     engines[key]=selected
    }
    if mode==Detect{report.WAFDetect++}else{
     report.WAFBlock++
     if profile.BanHits>0&&r.ID>0{
      bans=newWAFBanState(profile)
       bans.policyKey=key
      if opts.previous!=nil{if old:=opts.previous.bans[r.ID];old!=nil&&old.samePolicy(profile)&&old.policyKey==key{bans=old}}
      snap.bans[r.ID]=bans
     }
    }
   }
  }else{report.WAFOff++}
  if selected!=nil&&selected.mode==Block&&detectCompanion==nil&&((len(ga)>0&&proxy.EffectiveWhitelistWAF("",opts.GlobalWhitelistWAF)=="detect")||(len(r.Security.IPWhitelist)>0&&proxy.EffectiveWhitelistWAF(r.Security.IPWhitelistWAF,opts.GlobalWhitelistWAF)=="detect")){
   key:=wafEngineKey(Detect,r.Security.WAFExceptions,r.Security.WAFLargeBodyPaths,profile)
   detectCompanion=engines[key];if detectCompanion==nil{detectCompanion=snap.whitelistEngines[key]};if detectCompanion==nil&&opts.previous!=nil{detectCompanion=opts.previous.engines[key];if detectCompanion==nil{detectCompanion=opts.previous.whitelistEngines[key]}}
   if detectCompanion==nil{detectCompanion,err=newProfileEngine(Detect,r.Security.WAFExceptions,r.Security.WAFLargeBodyPaths,profile)}
   if err!=nil{issue(r,"whitelist_waf_compile","白名单检测引擎编译失败");continue};snap.whitelistEngines[key]=detectCompanion
  }
  skipVerify:=!r.Security.ProxySSLVerifyConfigured||r.Security.ProxySSLVerifyOff
  policyHash:=WAFPolicyRevision(r.Security,profile)
  onDecision:=func(req *http.Request,d Decision){d.ProfileID=profile.ID;d.ProfileName=profile.Name;d.PolicyRevision=policyHash;captureWAFTrace(req,rr.ID,&d);if bans!=nil&&shouldCountWAFBan(d,profile.DetectOnlyRules...){d.AutoBanned=bans.record(req,time.Now())};if opts.OnDecision!=nil{opts.OnDecision(rr,req,d)}}
  transport:=snap.transport(opts.Transport,skipVerify)
  if cfg:=r.Security.PathAccess;cfg!=nil&&cfg.Enabled{
   // Snapshot owns its policy copy, including the slice, independently of
   // future edits and the transport and redirect handlers share that copy.
   cloned:=*cfg;cloned.Rules=append([]proxy.PathAccessRule(nil),cfg.Rules...);r.Security.PathAccess=&cloned
   transport=pathAccessTransport{next:transport,cfg:&cloned,scheme:target.Scheme,host:target.Host}
  }
  // Preserve in-flight admission counters across configuration publication.
  var admission *wafAdmission
  if selected!=nil{
   if r.ID>0&&opts.previous!=nil{admission=opts.previous.admissions[r.ID]}
   if admission==nil{admission=newWAFAdmission()}
   if r.ID>0{snap.admissions[r.ID]=admission}
  }
  h:=newProxy(target,selected,onDecision,transport,r.Security.ProxyHostUpstream,skipVerify,admission)
  if selected!=nil&&(len(ga)>0||len(r.Security.IPWhitelist)>0){
   skip:=newProxy(target,nil,nil,transport,r.Security.ProxyHostUpstream,skipVerify)
   detect:=h
   if detectCompanion!=nil{detect=newProxy(target,detectCompanion,onDecision,transport,r.Security.ProxyHostUpstream,skipVerify,admission)}
   h=chooseWhitelistProxy(h,detect,skip,selected.mode==Detect||detectCompanion!=nil)
  }
  if bans!=nil{h=bans.wrap(h);allow,_:=parsePrefixes(r.Security.IPWhitelist);snap.whitelistPolicies[r.ID]=whitelistPolicy{global:ga,local:allow,globalMode:proxy.EffectiveWhitelistWAF("",opts.GlobalWhitelistWAF),localMode:proxy.EffectiveWhitelistWAF(r.Security.IPWhitelistWAF,opts.GlobalWhitelistWAF),trusted:tr}}
  limits:=newRequestLimits(r.Security.Normalize())
  if r.ID>0&&limits!=nil{
   if opts.previous!=nil{if old:=opts.previous.limits[r.ID];old!=nil&&old.samePolicy(limits){limits=old}}
   snap.limits[r.ID]=limits
  }
  handler,err:=policy(r,opts,gd,ga,tr,cn,h,limits)
  if err!=nil{issue(r,"security","服务安全配置无效");continue}
  endpoints:=r.Endpoints()
  if len(endpoints)==0{issue(r,"host","没有前端域名");continue}
  for _,ep:=range endpoints{
   host:=strings.ToLower(strings.TrimSuffix(ep.Hostname,"."))
   if validate.Domain(host)!=nil||validate.ListenPort(ep.Port)!=nil||strings.Contains(host,"*"){issue(r,"binding","不支持或无效的前端绑定");continue}
   var cert *tls.Certificate
   if r.HTTPSEnabled{
    if opts.Certificate!=nil{cert,err=opts.Certificate(host)}
    if cert==nil||err!=nil{issue(r,"certificate","HTTPS 证书不可用或不匹配");continue}
   }
   min:=uint16(tls.VersionTLS12);if r.Security.TLSMin13Only{min=tls.VersionTLS13}
   for _,network:=range []string{"tcp4","tcp6"}{
    if network=="tcp4"&&!r.ListenIPv4||network=="tcp6"&&!r.ListenIPv6{continue}
    key:=ListenerKey{network,ep.Port}
    l:=snap.listeners[key];if l==nil{l=&listener{secure:r.HTTPSEnabled,routes:map[string]route{}};snap.listeners[key]=l}
    if l.secure!=r.HTTPSEnabled{issue(r,"protocol_conflict","同一监听不能同时为 HTTP 和 HTTPS");continue}
    if _,ok:=l.routes[host];ok{issue(r,"host_conflict","监听入口域名冲突");continue}
    sink:=opts.OnAccess
    if sink!=nil&&r.Security.FrequentAccessThreshold!=0 {
     original:=sink;serviceID,threshold:=r.ID,r.Security.FrequentAccessThreshold
     sink=func(entry logstore.AccessEntry){entry.NotifyServiceID=serviceID;entry.NotifyFrequentThreshold=threshold;original(entry)}
    }
    l.routes[host]=route{accessHandler(handler,host,ep.Port,target.Host,snap.accessClient,sink,opts.OnBytes),cert,min,r.HTTPRedirect,r.Security.PathAccess,r.ID};report.Routes++
    if ep.Port<1024&&!low[ep.Port]{low[ep.Port]=true;report.LowPorts=append(report.LowPorts,ep.Port)}
   }
  }
  if len(report.Issues)==before{report.Compatible++}
 }
 report.Listeners=len(snap.listeners);report.Ready=len(report.Issues)==0
 if !report.Ready{snap.retire();return nil,report}
 snap.regionSets=opts.compiledRegionSets
 snap.regionPolicies=len(opts.compiledRegionSets)
 for _,set:=range opts.compiledRegionSets{for prefix:=range set{if prefix.Addr().Is4(){snap.regionCIDRsV4++}else{snap.regionCIDRsV6++}}}
 return snap,report
}
// Names, IDs and ban settings do not affect the compiled inspection engine.
func WAFPolicyRevision(sec proxy.SecurityConfig,profile proxy.WAFProfile)string{
 return fmt.Sprintf("%x",sha256.Sum256([]byte(wafEngineKey(Block,sec.WAFExceptions,sec.WAFLargeBodyPaths,profile))))
}
func wafEngineKey(mode Mode,exceptions []proxy.WAFException,paths []string,profile proxy.WAFProfile)string{
 profile.ID="";profile.Name="";profile.BanHits=0;profile.BanWindowSeconds=0;profile.BanDurationSeconds=0
 profile.DetectionParanoia=profile.DetectionLevel()
 policy:=profile.EffectiveHTTPPolicy();profile.WebDAV=false;profile.HTTPPolicy=nil;if len(policy.Methods)+len(policy.ContentTypes)+len(policy.Headers)>0{profile.HTTPPolicy=&policy}
 data,_:=json.Marshal(struct{Exceptions []proxy.WAFException;Paths []string;Profile proxy.WAFProfile}{exceptions,paths,profile});return string(mode)+":"+string(data)
}
func(s *Snapshot)Handler(key ListenerKey)http.Handler{
 l:=s.listeners[key]
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if l==nil{http.NotFound(w,r);return}
  host:=r.Host;if h,_,err:=net.SplitHostPort(host);err==nil{host=h}
  host=strings.ToLower(strings.TrimSuffix(host,"."))
  rt,ok:=l.routes[host];if !ok{s.unrouted(w,r,key.Port,host,http.NotFound);return}
  if l.secure&&(r.TLS==nil||!strings.EqualFold(r.TLS.ServerName,host)||r.TLS.Version<rt.minTLS){s.unrouted(w,r,key.Port,host,func(w http.ResponseWriter,r *http.Request){http.Error(w,"misdirected request",421)});return}
  // Preserve the server-local OPTIONS * behavior for unrestricted rules.
  // Restricted rules must go through the path policy instead of net/http's
  // automatic general OPTIONS handler.
  if r.Method=="OPTIONS"&&r.RequestURI=="*"&&(rt.pathAccess==nil||!rt.pathAccess.Enabled){w.Header().Set("Content-Length","0");w.WriteHeader(http.StatusOK);return}
  // A request may have captured this snapshot just before publication of
  // its replacement. Close any connections it returns to the retired pool.
  defer func(){if s.retired.Load(){s.closeIdle()}}()
  rt.handler.ServeHTTP(w,r)
 })
}
// Record requests that reach an HTTP listener but never reach a service handler.
// Do not invoke upstream traffic observers for unmatched routes.
func(s *Snapshot)unrouted(w http.ResponseWriter,r *http.Request,port int,host string,next http.HandlerFunc){
 if s.accessSink==nil||s.accessClient==nil{next(w,r);return}
 accessHandler(next,host,port,"",s.accessClient,s.accessSink,nil).ServeHTTP(w,r)
}
func(s *Snapshot)TLSConfig(key ListenerKey)*tls.Config{
 l:=s.listeners[key];if l==nil||!l.secure{return nil}
 return &tls.Config{MinVersion:tls.VersionTLS12,GetConfigForClient:func(hello *tls.ClientHelloInfo)(*tls.Config,error){
  rt,ok:=l.routes[strings.ToLower(hello.ServerName)];if !ok||rt.cert==nil{return nil,fmt.Errorf("unknown server name")}
  return &tls.Config{MinVersion:rt.minTLS,Certificates:[]tls.Certificate{*rt.cert},NextProtos:[]string{"h2","http/1.1"}},nil
 }}
}

// RedirectHandler never invokes an upstream or trusts a supplied forwarding
// header. Only a configured host on this exact TLS listener can redirect.
func(s *Snapshot)RedirectHandler(key ListenerKey)http.Handler{
 redirect:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  l:=s.listeners[key];if l==nil||!l.secure{http.NotFound(w,r);return}
  host:=r.Host
  if h,p,err:=net.SplitHostPort(host);err==nil{if p!=strconv.Itoa(key.Port){http.NotFound(w,r);return};host=h}
  host=strings.ToLower(strings.TrimSuffix(host,"."))
  rt,ok:=l.routes[host];if !ok{http.NotFound(w,r);return}
  if cfg:=rt.pathAccess;cfg!=nil&&cfg.Enabled{
   if !validPathRequest(r)||(!cfg.Allows(r.URL.Path)&&cfg.Redirect(r.URL.Path,r.Method)==""){rejectPath(w,r);return}
  }
  if r.Method=="OPTIONS"&&r.RequestURI=="*"&&(rt.pathAccess==nil||!rt.pathAccess.Enabled){w.Header().Set("Content-Length","0");w.WriteHeader(http.StatusOK);return}
  if !rt.redirect{http.Error(w,"HTTPS required",400);return}
  if r.Method=="CONNECT"||r.URL.IsAbs()||r.URL.Opaque!=""{http.Error(w,"bad request",400);return}
  target:=url.URL{Scheme:"https",Host:net.JoinHostPort(host,strconv.Itoa(key.Port)),Path:r.URL.Path,RawPath:r.URL.RawPath,RawQuery:r.URL.RawQuery}
  if key.Port==443{target.Host=host}
  http.Redirect(w,r,target.String(),http.StatusMovedPermanently)
 })
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  host:=r.Host;if h,_,err:=net.SplitHostPort(host);err==nil{host=h}
  host=strings.ToLower(strings.TrimSuffix(host,"."))
  s.unrouted(w,r,key.Port,host,redirect)
 })
}

// Discard releases resources of a compiled candidate that will not be published.
func(s *Snapshot)Discard(){s.retire()}
func(s *Snapshot) RegionCounts()(int,int,int){return s.regionPolicies,s.regionCIDRsV4,s.regionCIDRsV6}
