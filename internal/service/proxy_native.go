package service

import (
 "bufio"
 "context"
 "errors"
 "crypto/tls"
 "fmt"
 "net"
 "net/http"
 "net/netip"
 "strconv"
 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/logstore"
 "os"
 "strings"

 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/certresolve"
 "github.com/fonu/fonu/internal/settings"
 "github.com/fonu/fonu/internal/waflog"
)

// NativeCompatibility uses the same saved rules, certificate and policy inputs
// as production publication, without binding or changing the current gateway.
func(s *ProxyService)NativeCompatibility(ctx context.Context)(nativegateway.Compatibility,error){
 candidate,report,err:=s.compileNativeCandidate(ctx,nil);if candidate!=nil{candidate.Discard()};return report,err
}
// compileNativeCandidate shares the production compiler.
// Passing a real event store associates inspected requests with service IDs.
func(s *ProxyService)compileNativeCandidate(ctx context.Context,events *waflog.Store)(*nativegateway.Snapshot,nativegateway.Compatibility,error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 rules,err:=s.store.ListEnabled(ctx);if err!=nil{return nil,nativegateway.Compatibility{},err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return nil,nativegateway.Compatibility{},err}
 opts:=s.loadGatewayOptions(ctx)
 mode,err:=s.nativeMode(ctx);if err!=nil{return nil,nativegateway.Compatibility{},err}
 return s.compileNativeWith(rules,certs,opts,mode,events)
}
func(s *ProxyService) nativeMode(ctx context.Context)(string,error){
 if s.settings==nil{return "off",nil};mode,err:=s.settings.Get(ctx,settings.KeyWAFDefaultMode);if mode==""{mode="off"};return mode,err
}
func(s *ProxyService) compileNativeWith(rules []proxy.Rule,certs []certresolve.CertSource,opts gatewayOptions,mode string,events *waflog.Store)(*nativegateway.Snapshot,nativegateway.Compatibility,error){
 if opts.GlobalRegionError!=nil{return nil,nativegateway.Compatibility{},opts.GlobalRegionError}
 if opts.WAFProfilesError!=nil{return nil,nativegateway.Compatibility{},opts.WAFProfilesError}
 profiles,err:=nativegateway.ParseWAFProfiles(opts.WAFProfilesRaw);if err!=nil{return nil,nativegateway.Compatibility{},err}
 trusted,header,err:=opts.TrustedProxy.NativeTrust();if err!=nil{return nil,nativegateway.Compatibility{},err}
 globalCustom:=opts.GlobalCustomMode=="custom"
 if opts.GlobalCustomMode!="auto"&&!globalCustom{var e error;globalCustom,e=hasUnconvertedGlobalConfig(s.cfg.LegacyConfigDir());if e!=nil{return nil,nativegateway.Compatibility{},e}}
 resolver:=certresolve.NewResolver(s.cfg.CertsDir(),certs)
 var onAccess func(logstore.AccessEntry);if events!=nil&&s.nativeAccess!=nil{onAccess=s.nativeAccess.Write}
 compile:=nativegateway.Compile
 if s.live!=nil{compile=s.live.Compile}
 regionCIDRs:=s.regionCompiler(opts)
 candidate,report:=compile(rules,nativegateway.CompileOptions{
  GlobalRegion:opts.GlobalRegion,RegionCIDRs:regionCIDRs,
  OnDecision:func(rule proxy.Rule,r *http.Request,d nativegateway.Decision){nativegateway.RuleEventSink(events)(rule,r,d);if events!=nil&&s.notify!=nil&&d.Status!=0&&!d.Whitelisted{ip,_,_:=net.SplitHostPort(r.RemoteAddr);s.notify.ObserveWAF(r.Context(),rule.ID,rule.Name,ip,d.Reason,true,d.AutoBanned)}},OnAccess:onAccess,OnBytes:func(host string,port int,ip string,up,down int64){if events!=nil&&s.nativeBytes!=nil{s.nativeBytes(host,port,ip,up,down)}},
  WAFDefaultMode:mode,WAFProfiles:profiles,
  GlobalBlacklist:opts.GlobalIPBlacklist,GlobalWhitelist:opts.GlobalIPWhitelist,GlobalWhitelistWAF:opts.GlobalWhitelistWAF,
  Trusted:trusted,TrustedHeader:header,GlobalCustom:globalCustom,
  Certificate:func(host string)(*tls.Certificate,error){
   found:=resolver.Find([]string{host})
   if found==nil{return nil,fmt.Errorf("missing certificate")}
   pair,err:=tls.LoadX509KeyPair(found.CertPath,found.KeyPath);if err!=nil{return nil,err}
   return &pair,nil
  },
 })
 
 return candidate,report,nil
}
// EnableNative is startup-only. Refuse old proxy PID files to
// avoid concurrent writers and conflicting listeners during upgrade.
func(s *ProxyService) EnableNative(events *waflog.Store,accessPath string)error{
 return s.enableNative(events,func()*nativegateway.AccessLog{return nativegateway.NewBufferedAccessLog(accessPath)})
}
func(s *ProxyService) EnableNativeDirect(events *waflog.Store,sink func([]logstore.AccessEntry)error)error{
 if sink==nil{return fmt.Errorf("missing access event sink")}
 return s.enableNative(events,func()*nativegateway.AccessLog{return nativegateway.NewDirectAccessLog(sink)})
}
func(s *ProxyService) enableNative(events *waflog.Store,newAccess func()*nativegateway.AccessLog)error{
 if _,err:=os.Stat(s.cfg.LegacyProxyPIDFile);err==nil{return fmt.Errorf("请先停止旧版反代进程并确认历史 PID 文件已清理")}else if !os.IsNotExist(err){return err}
 _,p,err:=net.SplitHostPort(s.cfg.ListenAddr);if err!=nil{return err};port,err:=strconv.Atoi(p);if err!=nil||port<1{return fmt.Errorf("invalid administration port")}
 s.live=nativegateway.NewDevelopmentManager(port);s.nativeEvents=events;s.nativeAccess=newAccess()
 return nil
}
func(s *ProxyService) SetAccessFlushObserver(observer func()){if s.nativeAccess!=nil{s.nativeAccess.SetFlushObserver(observer)}}
func(s *ProxyService) SetNativeByteObserver(observer nativegateway.ByteObserver){s.nativeBytes=observer}
func(s *ProxyService) IsNative()bool{return s.live!=nil}
func(s *ProxyService) EngineStatus()(string,nativegateway.LiveStatus,uint64,uint64){
 if s.live==nil{return "go",nativegateway.LiveStatus{State:"stopped"},0,0}
 if s.nativeAccess==nil{return "go",s.live.Status(),0,0};return "go",s.live.Status(),s.nativeAccess.Completed(),s.nativeAccess.Failures()
}
func(s *ProxyService) CloseNative()error{if s.live==nil{return nil};err:=s.live.Close();if s.nativeAccess!=nil{err=errors.Join(err,s.nativeAccess.Close())};return err}
func readNativeChina(path string)([]string,error){return readChinaCIDRs(path,false)}
func readChinaCIDRs(path string,legacy bool)([]string,error){
 f,err:=os.Open(path);if os.IsNotExist(err){return nil,nil};if err!=nil{return nil,err};defer f.Close()
 var out []string
 scanner:=bufio.NewScanner(f)
 for scanner.Scan(){
  line:=strings.TrimSpace(scanner.Text());if line==""||strings.HasPrefix(line,"#"){continue}
  fields:=strings.Fields(line)
  if legacy {if len(fields)!=2||fields[1]!="1;"{return nil,fmt.Errorf("invalid legacy China CIDR data")}}else if len(fields)!=1{return nil,fmt.Errorf("invalid native China CIDR data")}
  prefix,err:=netip.ParsePrefix(fields[0]);if err!=nil{return nil,fmt.Errorf("invalid China CIDR: %w",err)}
  out=append(out,prefix.Masked().String());if len(out)>200000{return nil,fmt.Errorf("China CIDR limit exceeded")}
 }
 return out,scanner.Err()
}

func(s *ProxyService) compileForPublication(rules []proxy.Rule,certs []certresolve.CertSource,opts gatewayOptions,mode string)(*nativegateway.Snapshot,error){
 candidate,report,err:=s.compileNativeWith(rules,certs,opts,mode,s.nativeEvents)
 if err!=nil{return nil,err}
 if candidate==nil||!report.Ready{
  if len(report.Issues)>0{return nil,fmt.Errorf("原生网关配置不兼容：%s",report.Issues[0].Message)}
  return nil,fmt.Errorf("原生网关配置不兼容")
 }
 return candidate,nil
}
