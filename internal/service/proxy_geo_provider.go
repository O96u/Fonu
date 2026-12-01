package service

import (
 "context"
 "fmt"

 "github.com/fonu/fonu/internal/iplocate"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/proxy"
)

// ConfigureGeoProvider prepares all policies against the new data before
// making the persisted snapshot active. Old rules and data survive any failure.
func(s *ProxyService) ConfigureGeoProvider(ctx context.Context,mode string,c iplocate.DatasetConfig)(status iplocate.DatasetStatus,retErr error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.geo==nil||s.live==nil{return iplocate.DatasetStatus{},fmt.Errorf("IP 数据服务尚未初始化")}
 source:=c.Kind;if mode=="builtin"{source="xdb"}else if source==""{source="legacy-cidr"}
 defer func(){s.geo.RecordGeoUpdate(source,"","apply",retErr==nil)}()
 var next *iplocate.RemoteDataset
 var err error
 switch mode{
 case "builtin":
 case "custom":next,err=s.geo.FetchDataset(ctx,c);if err!=nil{return s.geo.DatasetStatus(),err}
 default:return s.geo.DatasetStatus(),fmt.Errorf("无效 IP 数据来源")
 }
 if err=s.publishRemoteDatasetLocked(ctx,next);err!=nil{return s.geo.DatasetStatus(),err}
 return s.geo.DatasetStatus(),nil
}
func(s *ProxyService) RefreshGeoProvider(ctx context.Context,onlyDue bool)(retErr error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.geo==nil{return nil}
 old:=s.geo.RemoteDataset();if old==nil||(onlyDue&&!old.Due()){return nil}
 source:=old.Config().Kind;if source==""{source="legacy-cidr"};defer func(){s.geo.RecordGeoUpdate(source,"","refresh",retErr==nil)}()
 if old.Config().Kind=="local"||old.Config().Kind=="local_cidr"{return fmt.Errorf("本地 CIDR 文件请重新导入更新")}
 next,err:=s.geo.FetchDataset(ctx,old.Config());if err!=nil{return err}
 return s.publishRemoteDatasetLocked(ctx,next)
}
func(s *ProxyService) publishRemoteDatasetLocked(ctx context.Context,next *iplocate.RemoteDataset)error{
 if err:=s.recoverPendingLocked(ctx);err!=nil{return err}
 candidate,err:=s.prepareRemoteDatasetLocked(ctx,next);if err!=nil{return err}
 commit,abort,err:=s.live.Prepare(candidate);if err!=nil{return err};defer abort()
 if err=ctx.Err();err!=nil{return err}
 if err=s.geo.CommitRemoteDataset(next);err!=nil{return err}
 commit();return nil
}
func(s *ProxyService) PreviewGeoProvider(ctx context.Context,next *iplocate.RemoteDataset)(iplocate.DatasetPreview,error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.geo==nil||s.live==nil{return iplocate.DatasetPreview{},fmt.Errorf("网关未初始化")}
 candidate,err:=s.prepareRemoteDatasetLocked(ctx,next);if err!=nil{return iplocate.DatasetPreview{},err};defer candidate.Discard()
 before:=s.live.Status();policies,v4,v6:=candidate.RegionCounts();added4,removed4,added6,removed6:=s.live.RegionPrefixChanges(candidate)
 return iplocate.DatasetPreview{Policies:policies,IPv4:v4,IPv6:v6,PreviousIPv4:before.RegionCIDRsV4,PreviousIPv6:before.RegionCIDRsV6,AddedIPv4:added4,RemovedIPv4:removed4,AddedIPv6:added6,RemovedIPv6:removed6},nil
}
func(s *ProxyService) prepareRemoteDatasetLocked(ctx context.Context,next *iplocate.RemoteDataset)(*nativegateway.Snapshot,error){
 rules,err:=s.store.ListEnabled(ctx);if err!=nil{return nil,err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return nil,err}
 opts:=s.loadGatewayOptions(ctx);opts.RemoteDatasetOverride=true;opts.RemoteDataset=next;opts.RegionContext=ctx
 old:=s.geo.DatasetStatus()
 sources:=s.geo.PolicySources()
 st:=iplocate.DatasetStatus{}
 if next!=nil{st=next.Status()}else{st.DistrictV4=sources[0].SupportsDistrict();st.DistrictV6=sources[1].SupportsDistrict();st.ISPV4=sources[0].Path!="";st.ISPV6=sources[1].Path!=""}
 // Do not silently remove capabilities on an active district policy.
 check:=func(p proxy.RegionPolicy)error{
  if next!=nil&&!next.UsesLegacyLookup(){return next.ValidatePolicy(p)}
  if p.NeedsDistrict()&&((old.DistrictV4&&!st.DistrictV4)||(old.DistrictV6&&!st.DistrictV6)||(!st.DistrictV4&&!st.DistrictV6)){return fmt.Errorf("已有地域策略依赖区县数据，请先调整策略")}
  if p.Mode=="china"||p.Mode=="allow"||p.Mode=="deny"{
   if next!=nil{if err:=next.ValidatePolicy(p);err!=nil{return err};if next.UsesLegacyLookup()&&old.Mode=="custom"&&((old.IPv4>0&&st.IPv4==0)||(old.IPv6>0&&st.IPv6==0)){return fmt.Errorf("更新后的旧版数据源缺少原有地址族")}}
   for _,r:=range p.Regions{if r.ISP!=""&&((old.ISPV4&&!st.ISPV4)||(old.ISPV6&&!st.ISPV6)||(!st.ISPV4&&!st.ISPV6)){return fmt.Errorf("已有地域策略依赖运营商数据，请先调整策略")}}
  }
  return nil
 }
 if err=check(opts.GlobalRegion);err!=nil{return nil,err}
 for _,r:=range rules{p:=proxy.EffectiveRegionPolicy(r.Security.RegionPolicy,opts.GlobalRegion,r.Security.ChinaOnly);if err=check(p);err!=nil{return nil,err};if p.Mode=="china"||p.Mode=="allow"||p.Mode=="deny"{if next!=nil&&!next.UsesLegacyLookup()&&((r.ListenIPv4&&st.IPv4==0)||(r.ListenIPv6&&st.IPv6==0)){return nil,fmt.Errorf("已启用地域策略的服务 %d 缺少监听地址族的 CIDR 数据",r.ID)};if next!=nil&&!next.UsesLegacyLookup()&&((r.ListenIPv4&&!next.SupportsPolicyFamily(p,false))||(r.ListenIPv6&&!next.SupportsPolicyFamily(p,true))){return nil,fmt.Errorf("服务 %d 所需地址族缺少地域策略依赖的字段",r.ID)};if next==nil&&((r.ListenIPv4&&sources[0].Path=="")||(r.ListenIPv6&&sources[1].Path=="")){return nil,fmt.Errorf("请先准备服务 %d 所需地址族的 XDB 数据",r.ID)}}}
 mode,err:=s.nativeMode(ctx);if err!=nil{return nil,err}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return nil,err}
 return candidate,nil
}
