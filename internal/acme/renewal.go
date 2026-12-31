package acme

import (
 "github.com/fonu/fonu/internal/edition"
 "context"
 "errors"
 "fmt"
 "strings"
 "time"

 certstore "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/notify"
 "github.com/fonu/fonu/internal/settings"
)

const renewalCheckInterval=time.Hour
const renewalOperationTimeout=30*time.Minute

type renewalFailure struct{stage,message string;cause error}
func(e *renewalFailure)Error()string{return e.message}
func(e *renewalFailure)Unwrap()error{return e.cause}
type caRetryError struct{until time.Time;cause error}
func(e *caRetryError)Error()string{return "CA 暂时限制签发频率"}
func(e *caRetryError)Unwrap()error{return e.cause}

type renewalActions struct{
 issue func(context.Context,certstore.Record,string)(certstore.Record,error)
 gateway func(context.Context)error
 deploy func(context.Context,string,string)error
}
func(s *Service)renewActions()renewalActions{
 return renewalActions{
  issue:s.issueRenewal,
  gateway:func(ctx context.Context)error{if s.proxySvc==nil{return fmt.Errorf("网关未初始化")};return s.proxySvc.ReloadAll(ctx)},
  deploy:func(ctx context.Context,domain,channel string)error{if s.certExport==nil{return fmt.Errorf("证书部署服务未初始化")};return s.certExport.SyncRenewalChannel(ctx,domain,channel)},
 }
}
func(s *Service)renewThreshold(ctx context.Context)int{
 threshold,err:=s.settings.GetInt(ctx,settings.KeyCertRenewThreshold)
 if err!=nil||threshold<1||threshold>90{return 30}
 return threshold
}
func renewalDue(rec certstore.Record,threshold int,now time.Time)bool{
 return rec.ExpiresAt!=nil&&!rec.ExpiresAt.IsZero()&&!rec.ExpiresAt.After(now.Add(time.Duration(threshold)*24*time.Hour))
}
func retryDelayForCertificate(failures int)time.Duration{
 d:=15*time.Minute
 for i:=1;i<failures&&d<6*time.Hour;i++{d=min(6*time.Hour,2*d)}
 return d
}
func nextRenewalCheck(rec certstore.Record,now time.Time)time.Time{
 st:=rec.Renewal
 if st.Pending(){
  if st.NextAttemptAt!=nil{return *st.NextAttemptAt}
  return now
 }
 if st.NextAttemptAt!=nil&&rec.AutoRenew{return *st.NextAttemptAt}
 if st.LastCheckedAt!=nil{return st.LastCheckedAt.Add(renewalCheckInterval)}
 return now
}
func decorateRenewal(rec *certstore.Record,threshold int,now time.Time){
 rec.Renewal.ThresholdDays=threshold
 if rec.ExpiresAt!=nil||rec.Renewal.Pending(){next:=nextRenewalCheck(*rec,now);rec.Renewal.NextCheckAt=&next}
}
// Persist completed steps even if the operation context expired after a
// successful external call. Shutdown waits for the scheduler/operation.
func(s *Service)saveRenewal(ctx context.Context,domain string,st certstore.RenewalState,detail *string)error{
 saveCtx,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel()
 return s.store.SaveRenewal(saveCtx,domain,st,detail)
}
func(s *Service)renewalNotice(ctx context.Context,domain,stage,detail string){
 s.logger.Warn("certificate renewal stage failed","domain",domain,"stage",stage,"reason",detail)
 if s.notify!=nil&&ctx.Err()==nil{s.notify.AlertResourceOnce(ctx,notify.EventCertRenewFailure,"证书续签或同步失败",domain+"："+detail,domain,"",domain+":"+stage,6*time.Hour)}
}
func(s *Service)renewLocked(ctx context.Context,rec certstore.Record,ca string,ops renewalActions)(certstore.Record,error){
 if err:=ctx.Err();err!=nil{return rec,err}
 st:=rec.Renewal
 if !st.Pending(){
  now:=time.Now().UTC()
  if st.RateLimitedUntil!=nil&&st.RateLimitedUntil.After(now){return rec,fmt.Errorf("CA 限流，请在 %s 后重试",st.RateLimitedUntil.Local().Format("2006-01-02 15:04"))}
  st.LastCheckedAt=&now
  // Persist an attempt before contacting a CA. On process interruption, avoid
  // immediately repeating a potentially accepted order.
  provisional:=now.Add(15*time.Minute)
  st.NextAttemptAt=&provisional
  if err:=s.saveRenewal(ctx,rec.Domain,st,nil);err!=nil{return rec,err}
  issued,err:=ops.issue(ctx,rec,ca)
  if err!=nil{
   // If publication metadata was committed before an error, recover its
   // pending stages rather than ever issuing again for that generation.
   checkCtx,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second)
   latest,readErr:=s.store.GetForRenewal(checkCtx,rec.Domain);cancel()
   if readErr!=nil{return rec,errors.Join(err,readErr)}
   if latest.Renewal.Pending(){return s.finishRenewal(ctx,latest,ops)}
   st.Failures=min(100,st.Failures+1)
   next:=time.Now().UTC().Add(retryDelayForCertificate(st.Failures))
   stage,detail:="issuance","证书签发未完成，请检查 DNS、CA 及网络"
   var failure *renewalFailure
   if errors.As(err,&failure){stage,detail=failure.stage,failure.message}
   var limited *caRetryError
   if errors.As(err,&limited){
    if limited.until.After(next){next=limited.until};st.RateLimitedUntil=&next
    detail="CA 限流，已推迟下一次签发"
   }else if isRateLimited(err){next=time.Now().UTC().Add(6*time.Hour);st.RateLimitedUntil=&next;detail="CA 限流，已推迟下一次签发"}
   st.NextAttemptAt=&next;st.IssueError=detail;st.IssueStage=stage
   if saveErr:=s.saveRenewal(ctx,rec.Domain,st,&detail);saveErr!=nil{return rec,errors.Join(err,saveErr)}
   rec.Renewal=st;rec.LastError=detail
   s.renewalNotice(ctx,rec.Domain,stage,detail)
   return rec,fmt.Errorf("%s",detail)
  }
  rec=issued
 }
 return s.finishRenewal(ctx,rec,ops)
}

func(s *Service)finishRenewal(ctx context.Context,rec certstore.Record,ops renewalActions)(certstore.Record,error){
 st:=rec.Renewal
 if !st.Pending(){return rec,nil}
 // A successful stage is durably recorded before starting the next one.
 run:=func(name string,value,reason *string,enabled bool,fn func(context.Context)error)error{
  if !certstore.StagePending(*value){return nil}
  if !enabled{*value="skipped";*reason="";return s.saveRenewal(ctx,rec.Domain,st,nil)}
  if ctx.Err()!=nil{return nil}
  stageCtx,cancel:=context.WithTimeout(ctx,5*time.Minute)
  err:=fn(stageCtx);cancel()
  if err!=nil{*value="failed";*reason=name+"失败，请检查系统日志及相关配置";s.renewalNotice(ctx,rec.Domain,name,*reason)}else{*value="ok";*reason=""}
  return s.saveRenewal(ctx,rec.Domain,st,nil)
 }
 if err:=run("网关热更新",&st.Gateway,&st.GatewayError,true,ops.gateway);err!=nil{return rec,err}
 if err:=run("本地证书部署",&st.Local,&st.LocalError,!edition.ManualOnly&&rec.Export.Enabled&&len(rec.Export.Targets)>0,func(ctx context.Context)error{return ops.deploy(ctx,rec.Domain,"local")});err!=nil{return rec,err}
 if err:=run("SSH 证书部署",&st.SSH,&st.SSHError,!edition.ManualOnly&&rec.Export.SSH.Enabled,func(ctx context.Context)error{if rec.ExportCredentialError!=""{return fmt.Errorf("SSH 部署凭据无法解密")};return ops.deploy(ctx,rec.Domain,"ssh")});err!=nil{return rec,err}
 now:=time.Now().UTC()
 st.LastCheckedAt=&now
 detail:=""
 if st.HasPendingStages(){
  st.Failures=min(100,st.Failures+1)
  next:=now.Add(retryDelayForCertificate(st.Failures));st.NextAttemptAt=&next
  detail="证书已签发，网关或部署尚未完成，将重试未完成阶段"
 }else{
  st.Failures=0;st.NextAttemptAt=nil;st.RateLimitedUntil=nil;st.IssueError="";st.IssueStage="";st.CompletedAt=&now
 }
 if err:=s.saveRenewal(ctx,rec.Domain,st,&detail);err!=nil{return rec,err}
 rec.Renewal=st;rec.LastError=detail
 if st.HasPendingStages(){return rec,fmt.Errorf("%s",detail)}
 if s.notify!=nil&&ctx.Err()==nil&&rec.ACMECA!="imported"&&st.Origin!="apply"&&st.Origin!="deploy"{
  expires:="未知";if rec.ExpiresAt!=nil{expires=rec.ExpiresAt.Local().Format("2006-01-02")}
  s.notify.AlertResource(ctx,notify.EventCertRenewSuccess,"证书续签成功",fmt.Sprintf("%s 已完成签发、网关发布及已配置部署，到期 %s",rec.Domain,expires),rec.Domain,"")
 }
 return rec,nil
}

// Each record is re-read under the existing certificate mutation lock. The
// scan is cheap; CA orders and deployment are serialized, with separate budgets.
func(s *Service)TickErr(ctx context.Context)error{return s.tickWithActions(ctx,s.renewActions())}
func(s *Service)tickWithActions(ctx context.Context,ops renewalActions)error{
 records,err:=s.store.List(ctx);if err!=nil{return err}
 threshold:=s.renewThreshold(ctx)
 failed:=0
 for _,candidate:=range records{
  if ctx.Err()!=nil{return ctx.Err()}
  if nextRenewalCheck(candidate,time.Now()).After(time.Now()){continue}
  if !s.operationMu.TryLock(){continue}
  err:=func()error{
   defer s.operationMu.Unlock()
   rec,err:=s.store.GetForRenewal(ctx,candidate.Domain);if err!=nil{return err}
   now:=time.Now().UTC()
   if nextRenewalCheck(rec,now).After(now){return nil}
   due:=renewalDue(rec,threshold,now)
   if due&&s.notify!=nil{
    msg:=fmt.Sprintf("%s 即将到期：%s",rec.Domain,rec.ExpiresAt.Local().Format("2006-01-02 15:04"))
    s.notify.AlertResourceOnce(ctx,notify.EventCertExpiry,"证书即将到期",msg,rec.Domain,"",rec.Domain+":"+now.Format("2006-01-02"),48*time.Hour)
   }
   // Avoid repeated successful orders for certificates shorter-lived than the threshold.
   recentlyIssued:=rec.Renewal.CompletedAt!=nil&&rec.ExpiresAt!=nil&&rec.ExpiresAt.After(now.Add(24*time.Hour))&&rec.Renewal.CompletedAt.Add(24*time.Hour).After(now)
   if rec.Renewal.Pending()||(due&&rec.AutoRenew&&rec.ACMECA!="imported"&&!recentlyIssued){
    runCtx,cancel:=context.WithTimeout(ctx,renewalOperationTimeout);defer cancel()
    _,err:=s.renewLocked(runCtx,rec,rec.ACMECA,ops);return err
   }
   st:=rec.Renewal;st.LastCheckedAt=&now
   if !due||!rec.AutoRenew{st.NextAttemptAt=nil}
   if rec.AutoRenew&&st.RateLimitedUntil!=nil&&st.RateLimitedUntil.After(now){st.NextAttemptAt=st.RateLimitedUntil}
   return s.saveRenewal(ctx,rec.Domain,st,nil)
  }()
  if err!=nil{failed++;s.logger.Warn("certificate maintenance incomplete","domain",candidate.Domain)}
 }
 if failed>0{return fmt.Errorf("%d certificate maintenance tasks incomplete",failed)}
 return ctx.Err()
}

func isRateLimited(err error)bool{
 for ;err!=nil;err=errors.Unwrap(err){
  message:=strings.ToLower(err.Error())
  if strings.Contains(message,"rate limit")||strings.Contains(message,"ratelimited")||strings.Contains(message,"too many requests"){return true}
 }
 return false
}
