package service

import (
 "context"
 "encoding/json"
 "fmt"
 "net/netip"
 "time"

 "github.com/fonu/fonu/internal/iplocate"
 "github.com/fonu/fonu/internal/proxy"
)

// regionCompiler shares each generated set for identical policies within a
// candidate. Empty or missing address families deny rather than fall back to
// a broader geography. The request path never queries XDB or an API.
func(s *ProxyService) regionCompiler(opts gatewayOptions)func(proxy.RegionPolicy)([]netip.Prefix,error){
 var sources [2]iplocate.PolicySource
 if s.geo!=nil{sources=s.geo.PolicySources()}
 if opts.RegionSources!=nil{sources=*opts.RegionSources}
 var dataset *iplocate.RemoteDataset
 var datasetError string
 if s.geo!=nil{dataset=s.geo.RemoteDataset();datasetError=s.geo.RemoteDatasetError()}
 if opts.RemoteDatasetOverride{dataset=opts.RemoteDataset;datasetError=""}
 ctx:=opts.RegionContext;if ctx==nil{ctx=context.Background()}
 cache:=map[string][]netip.Prefix{}
 total:=0
 return func(p proxy.RegionPolicy)([]netip.Prefix,error){
  raw,_:=json.Marshal(p);key:=string(raw)
  if rows,ok:=cache[key];ok{return rows,nil}
  deadline,cancel:=context.WithTimeout(ctx,2*time.Minute);defer cancel()
  if datasetError!=""{return nil,fmt.Errorf("自定义 IP 数据快照不可用: %s",datasetError)}
  var rows []netip.Prefix
  if dataset!=nil&&!dataset.IsGenerated(){
   next,err:=dataset.Generate(deadline,p);if err!=nil{return nil,err}
   if total+len(next)>2000000{return nil,fmt.Errorf("地域规则网段数量超出限制")}
   total+=len(next);cache[key]=next;return next,nil
  }
  for _,source:=range sources{
   if source.Path==""||(p.NeedsDistrict()&&!source.SupportsDistrict()){continue}
   next,err:=iplocate.GenerateXDBCIDRs(deadline,source.Path,source.V6,source.Format,func(r iplocate.Region)bool{
    return r.Country=="中国"&&proxy.IsMainlandProvince(r.Province)&&(p.Mode=="china"||p.Permits(r.Province,r.City,r.District,r.ISP))
   })
   if err!=nil{return nil,fmt.Errorf("地域规则生成失败: %w",err)}
   if total+len(rows)+len(next)>2000000{return nil,fmt.Errorf("地域规则网段数量超出限制")}
   rows=append(rows,next...)
  }
  total+=len(rows);cache[key]=rows
  return rows,nil
 }
}

// Database replacement and all policy saves share applyMu. The live snapshot
// is switched only after its replacement compiles and database persistence
// succeeds; errors leave both the old selection and old gateway untouched.
func(s *ProxyService) publishGeoSource(ctx context.Context,source iplocate.PolicySource,commitData func()error)error{
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.live==nil{return commitData()}
 if err:=s.recoverPendingLocked(ctx);err!=nil{return err}
 rules,err:=s.store.ListEnabled(ctx);if err!=nil{return err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return err}
 opts:=s.loadGatewayOptions(ctx)
 sources:=s.geo.PolicySources()
 i:=0;if source.V6{i=1}
 if (s.geo.RemoteDataset()==nil||s.geo.RemoteDataset().IsGenerated())&&sources[i].SupportsDistrict()&&!source.SupportsDistrict(){
  if opts.GlobalRegion.NeedsDistrict(){return fmt.Errorf("全局地域策略依赖区县数据，请先修改策略")}
  for _,r:=range rules{
   if proxy.EffectiveRegionPolicy(r.Security.RegionPolicy,opts.GlobalRegion,r.Security.ChinaOnly).NeedsDistrict(){return fmt.Errorf("当前启用的地域策略依赖区县数据，请先修改策略")}
  }
 }
 sources[i]=source;opts.RegionSources=&sources
 mode,err:=s.nativeMode(ctx);if err!=nil{return err}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return err}
 commit,abort,err:=s.live.Prepare(candidate);if err!=nil{return err};defer abort()
 if err=commitData();err!=nil{return err}
 commit()
 return nil
}
