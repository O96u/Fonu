package notify
import("context";"fmt";"time")
const wafNoticeWindow=5*time.Minute
type wafNoticeBucket struct{count int;last time.Time;name,ip,reason string}
func(s *Service)ObserveWAF(ctx context.Context,id int64,name,ip,reason string,blocked,ban bool){
 if s==nil||s.store==nil||id<=0||!blocked{return}
 cfg,err:=s.cachedAccessConfig(ctx);if err!=nil{return}
 if ban&&cfg.OnWAFBan{s.enqueueAlert(EventWAFBan,"WAF 临时封禁",fmt.Sprintf("服务：%s（#%d），来源 IP：%s。已达到自动封禁条件。",name,id,ip))}
 if !cfg.OnWAFBlock{return}
 now:=time.Now()
 s.wafNoticeMu.Lock()
 if s.wafNoticeBuckets==nil{s.wafNoticeBuckets=map[int64]wafNoticeBucket{}}
 b,ok:=s.wafNoticeBuckets[id];if !ok&&len(s.wafNoticeBuckets)>=1024{s.wafNoticeMu.Unlock();return}
 b.count++;b.name=name;b.ip=ip;b.reason=reason
 first:=b.last.IsZero();if first{b.last=now;b.count=0}
 s.wafNoticeBuckets[id]=b;s.wafNoticeMu.Unlock()
 if first{s.enqueueAlert(EventWAFBlock,"WAF 已拒绝请求",fmt.Sprintf("服务：%s（#%d），来源 IP：%s，原因：%s。",name,id,ip,reason))}
}
func(s *Service)FlushWAFNotices(ctx context.Context)error{
 now:=time.Now();ready:=map[int64]wafNoticeBucket{}
 s.wafNoticeMu.Lock()
 for id,b:=range s.wafNoticeBuckets{if now.Sub(b.last)>=wafNoticeWindow{if b.count>0{ready[id]=b;b.last=now;b.count=0;s.wafNoticeBuckets[id]=b}else{delete(s.wafNoticeBuckets,id)}}}
 s.wafNoticeMu.Unlock()
 for id,b:=range ready{
  if err:=ctx.Err();err!=nil{return err}
  s.Alert(ctx,EventWAFBlock,"WAF 拒绝请求汇总",fmt.Sprintf("服务：%s（#%d），新增拒绝 %d 次，最近来源 IP：%s，原因：%s。",b.name,id,b.count,b.ip,b.reason))
 }
 return nil
}
