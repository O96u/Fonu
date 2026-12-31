//go:build !fnstore

package acme

import (
 "context"
 "fmt"

 certstore "github.com/fonu/fonu/internal/certificate"
)

func(s *Service) Deploy(ctx context.Context,domain string)(certstore.Record,error){
 if !s.operationMu.TryLock(){return certstore.Record{},fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 rec,err:=s.store.GetForRenewal(ctx,domain);if err!=nil{return rec,err}
 if rec.Renewal.Pending(){return s.finishRenewal(ctx,rec,s.renewActions())}
 if s.certExport==nil{return rec,fmt.Errorf("证书部署服务未初始化")}
 if !rec.Export.Enabled&&!rec.Export.SSH.Enabled{return rec,fmt.Errorf("未启用本地或 SSH 部署")}
 if err=s.store.ResetDeploymentTargets(ctx,domain);err!=nil{return rec,err}
 st:=rec.Renewal;st.Origin="deploy";st.CompletedAt=nil;st.Gateway="skipped";st.Local="pending";st.SSH="pending";st.NextAttemptAt=nil;st.Failures=0
 if err=s.store.SaveRenewal(ctx,domain,st,nil);err!=nil{return rec,err}
 rec.Renewal=st;return s.finishRenewal(ctx,rec,s.renewActions())
}

func(s *Service) SaveSSHHost(ctx context.Context,h certstore.SSHHost)(int64,error){
 if !s.operationMu.TryLock(){return 0,fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 return s.certExport.SaveSSHHost(ctx,h)
}
func(s *Service) DeleteSSHHost(ctx context.Context,id int64)error{
 if !s.operationMu.TryLock(){return fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 return s.certExport.DeleteSSHHost(ctx,id)
}
