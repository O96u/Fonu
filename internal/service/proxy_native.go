package service

import (
 "bufio"
 "context"
 "crypto/tls"
 "fmt"
 "os"
 "strings"

 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/nginx"
 "github.com/fonu/fonu/internal/settings"
 "github.com/fonu/fonu/internal/waflog"
)

// NativeCompatibility uses the same saved rules, certificate and policy inputs
// as production publication, without binding or changing the current gateway.
func(s *ProxyService)NativeCompatibility(ctx context.Context)(nativegateway.Compatibility,error){
 _,report,err:=s.compileNativeCandidate(ctx,nil);return report,err
}
// compileNativeCandidate is shared with the future production publisher.
// Passing a real event store associates inspected requests with service IDs.
func(s *ProxyService)compileNativeCandidate(ctx context.Context,events *waflog.Store)(*nativegateway.Snapshot,nativegateway.Compatibility,error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 rules,err:=s.store.ListEnabled(ctx);if err!=nil{return nil,nativegateway.Compatibility{},err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return nil,nativegateway.Compatibility{},err}
 opts:=s.loadGenerateOptions(ctx)
 trusted,header,err:=opts.TrustedProxy.NativeTrust();if err!=nil{return nil,nativegateway.Compatibility{},err}
 china,err:=readNativeChina(s.cfg.ChinaCIDRPath());if err!=nil{return nil,nativegateway.Compatibility{},err}
 mode:="off"
 if s.settings!=nil{mode,err=s.settings.Get(ctx,settings.KeyWAFDefaultMode);if err!=nil{return nil,nativegateway.Compatibility{},err};if mode==""{mode="off"}}
 candidate,report:=nativegateway.Compile(rules,nativegateway.CompileOptions{
  OnDecision:nativegateway.RuleEventSink(events),
  WAFDefaultMode:mode,
  GlobalBlacklist:opts.GlobalIPBlacklist,GlobalWhitelist:opts.GlobalIPWhitelist,
  Trusted:trusted,TrustedHeader:header,China:china,GlobalCustom:opts.GlobalCustomMode=="custom",
  Certificate:func(host string)(*tls.Certificate,error){
   found:=nginx.FindCertificateForHosts(s.cfg.CertsDir(),[]string{host},certs)
   if found==nil{return nil,fmt.Errorf("missing certificate")}
   pair,err:=tls.LoadX509KeyPair(found.CertPath,found.KeyPath);if err!=nil{return nil,err}
   return &pair,nil
  },
 })
 return candidate,report,nil
}
func readNativeChina(path string)([]string,error){
 f,err:=os.Open(path);if os.IsNotExist(err){return nil,nil};if err!=nil{return nil,err};defer f.Close()
 var out []string
 scanner:=bufio.NewScanner(f)
 for scanner.Scan(){
  line:=strings.TrimSpace(scanner.Text());if line==""||strings.HasPrefix(line,"#"){continue}
  fields:=strings.Fields(line);if len(fields)!=2||fields[1]!="1;"{return nil,fmt.Errorf("invalid China CIDR data")}
  out=append(out,fields[0]);if len(out)>200000{return nil,fmt.Errorf("China CIDR limit exceeded")}
 }
 return out,scanner.Err()
}
