package iplocate

import (
 "context"
 "crypto/sha256"
 "fmt"
 "strings"
 "time"

 "github.com/fonu/fonu/internal/settings"
)

type RemoteOptions struct {
 Enabled bool
 URL string
 Fallback bool
 LocalRevision string
}
type remoteCacheEntry struct { region Region; until time.Time }

// Options are refreshed at most every two seconds, not on every access log.
func(s *Service) Options()RemoteOptions{
 s.remoteMu.Lock();defer s.remoteMu.Unlock()
 if time.Now().Before(s.optionsUntil){return s.remoteOptions}
 opt:=RemoteOptions{Fallback:true}
 if s.RemoteDatasetError()!=""{s.remoteOptions=opt;s.optionsUntil=time.Now().Add(2*time.Second);return opt}
 if data:=s.RemoteDataset();data!=nil&&data.UsesLegacyLookup(){
  opt.LocalRevision=data.Revision()
  if opt!=s.remoteOptions{s.remoteCache=nil;s.remotePending=nil}
  s.remoteOptions=opt;s.optionsUntil=time.Now().Add(2*time.Second);return opt
 }
 if s.settings!=nil{
  ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
  mode,e1:=s.settings.Get(ctx,settings.KeyAnalyticsGeoMode)
  endpoint,e2:=s.settings.Get(ctx,settings.KeyAnalyticsGeoRemoteURL)
  fallback,e3:=s.settings.GetBool(ctx,settings.KeyAnalyticsGeoRemoteFallback)
  if e1!=nil||e2!=nil||e3!=nil{return s.remoteOptions}
  opt.Enabled=mode=="api";opt.URL=strings.TrimSpace(endpoint);opt.Fallback=fallback
 }
 if !opt.Enabled{opt.LocalRevision=s.localRevision()}
 if opt!=s.remoteOptions{
  s.remoteCache=nil;s.remotePending=nil
 }
 s.remoteOptions=opt;s.optionsUntil=time.Now().Add(2*time.Second)
 return opt
}
func(o RemoteOptions) CacheKey(ip string)string{
 if !o.Enabled{return "local-v3:"+o.LocalRevision+":"+ip}
 return fmt.Sprintf("api:%x:%s",sha256.Sum256([]byte(o.URL)),ip)
}

// RemoteCached is nonblocking. The bool distinguishes a known miss from an unqueried IP.
func(s *Service) RemoteCached(opt RemoteOptions,ip string)(Region,bool){
 s.remoteMu.Lock();defer s.remoteMu.Unlock()
 if opt!=s.remoteOptions{return Region{},false}
 entry,ok:=s.remoteCache[ip]
 if ok&&time.Now().Before(entry.until){return entry.region,true}
 if ok{delete(s.remoteCache,ip)}
 return Region{},false
}
func(s *Service) queueRemote(opt RemoteOptions,ip string){
 s.remoteMu.Lock();defer s.remoteMu.Unlock()
 if opt!=s.remoteOptions||!opt.Enabled{return}
 if s.remotePending==nil{s.remotePending=map[string]struct{}{}}
 if len(s.remotePending)<2048{s.remotePending[ip]=struct{}{}}
}
func(s *Service) rememberRemote(opt RemoteOptions,ips []string,found map[string]Region){
 s.remoteMu.Lock();defer s.remoteMu.Unlock()
 if opt!=s.remoteOptions{return}
 if s.remoteCache==nil{s.remoteCache=map[string]remoteCacheEntry{}}
 now:=time.Now()
 if len(s.remoteCache)+len(ips)>4096{s.remoteCache=map[string]remoteCacheEntry{}}
 for _,ip:=range ips{
  reg:=found[ip];ttl:=30*time.Second
  if reg.Label!=""{ttl=30*time.Minute}
  s.remoteCache[ip]=remoteCacheEntry{reg,now.Add(ttl)}
  delete(s.remotePending,ip)
 }
}
func(s *Service) ResolveRemoteBatch(ctx context.Context,opt RemoteOptions,ips []string)map[string]Region{
 found:=map[string]Region{}
 var missing []string
 for _,ip:=range ips{
  if reg,ok:=s.RemoteCached(opt,ip);ok{if reg.Label!=""{found[ip]=reg}}else if IsPublicIP(ip){missing=append(missing,ip)}
 }
 if len(missing)>0{
  fresh,_:=QueryRemote(ctx,opt.URL,missing)
  // Ignore a response from an API whose configuration has since changed.
  if s.Options()!=opt{return map[string]Region{}}
  s.rememberRemote(opt,missing,fresh)
  for ip,reg:=range fresh{found[ip]=reg}
 }
 return found
}
// ParseRegion uses cached external results without blocking the log UI on HTTP.
func(s *Service) ParseRegion(ip string)Region{
 ip=strings.TrimSpace(ip)
 if !IsPublicIP(ip){return s.LocalRegion(ip)}
 opt:=s.Options()
 if !opt.Enabled{return s.LocalRegion(ip)}
 if reg,ok:=s.RemoteCached(opt,ip);ok{if reg.Label!=""{return reg}}else{s.queueRemote(opt,ip)}
 if opt.Fallback{return s.LocalRegion(ip)}
 return Region{}
}

// RunRemote handles bounded batches for log and dashboard lookups outside the request path.
func(s *Service) RunRemote(ctx context.Context){
 tick:=time.NewTicker(time.Second);defer tick.Stop()
 for{
  select{case <-ctx.Done():return;case <-tick.C:}
  opt:=s.Options();if !opt.Enabled{continue}
  s.remoteMu.Lock()
  ips:=make([]string,0,100)
  for ip:=range s.remotePending{ips=append(ips,ip);delete(s.remotePending,ip);if len(ips)==100{break}}
  s.remoteMu.Unlock()
  if len(ips)>0{batch,cancel:=context.WithTimeout(ctx,2*time.Second);s.ResolveRemoteBatch(batch,opt,ips);cancel()}
 }
}
