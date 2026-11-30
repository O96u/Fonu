package service

import (
 "context"
 "fmt"

 "github.com/fonu/fonu/internal/iplocate"
 "github.com/fonu/fonu/internal/proxy"
)

// ConfigureGeoProvider prepares all policies against the new data before
// making the persisted snapshot active. Old rules and data survive any failure.
func(s *ProxyService) ConfigureGeoProvider(ctx context.Context,mode string,c iplocate.DatasetConfig)(iplocate.DatasetStatus,error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.geo==nil||s.live==nil{return iplocate.DatasetStatus{},fmt.Errorf("IP 数据服务尚未初始化")}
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
func(s *ProxyService) RefreshGeoProvider(ctx context.Context,onlyDue bool)error{
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if s.geo==nil{return nil}
 old:=s.geo.RemoteDataset();if old==nil||(onlyDue&&!old.Due()){return nil}
 next,err:=s.geo.FetchDataset(ctx,old.Config());if err!=nil{return err}
 return s.publishRemoteDatasetLocked(ctx,next)
}
func(s *ProxyService) publishRemoteDatasetLocked(ctx context.Context,next *iplocate.RemoteDataset)error{
 if err:=s.recoverPendingLocked(ctx);err!=nil{return err}
 rules,err:=s.store.ListEnabled(ctx);if err!=nil{return err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return err}
 opts:=s.loadGatewayOptions(ctx);opts.RemoteDatasetOverride=true;opts.RemoteDataset=next
 old:=s.geo.DatasetStatus()
 sources:=s.geo.PolicySources()
 st:=iplocate.DatasetStatus{}
 if next!=nil{st=next.Status()}else{st.DistrictV4=sources[0].SupportsDistrict();st.DistrictV6=sources[1].SupportsDistrict();st.ISPV4=sources[0].Path!="";st.ISPV6=sources[1].Path!=""}
 // Do not silently remove capabilities on an active district policy.
 check:=func(p proxy.RegionPolicy)error{
  if p.NeedsDistrict()&&((old.DistrictV4&&!st.DistrictV4)||(old.DistrictV6&&!st.DistrictV6)||(!st.DistrictV4&&!st.DistrictV6)){return fmt.Errorf("已有地域策略依赖区县数据，请先调整策略")}
  if p.Mode=="china"||p.Mode=="allow"||p.Mode=="deny"{
   if next!=nil&&old.Mode=="custom"&&((old.IPv4>0&&st.IPv4==0)||(old.IPv6>0&&st.IPv6==0)){return fmt.Errorf("更新将丢失已有地址族数据")}
   for _,r:=range p.Regions{if r.ISP!=""&&((old.ISPV4&&!st.ISPV4)||(old.ISPV6&&!st.ISPV6)||(!st.ISPV4&&!st.ISPV6)){return fmt.Errorf("已有地域策略依赖运营商数据，请先调整策略")}}
  }
  return nil
 }
 if err=check(opts.GlobalRegion);err!=nil{return err}
 for _,r:=range rules{if err=check(proxy.EffectiveRegionPolicy(r.Security.RegionPolicy,opts.GlobalRegion,r.Security.ChinaOnly));err!=nil{return err}}
 mode,err:=s.nativeMode(ctx);if err!=nil{return err}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return err}
 commit,abort,err:=s.live.Prepare(candidate);if err!=nil{return err};defer abort()
 if err=ctx.Err();err!=nil{return err}
 if err=s.geo.CommitRemoteDataset(next);err!=nil{return err}
 commit();return nil
}
