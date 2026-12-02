package notify
import("context";"fmt";"time")
type wafNoticeBucket struct{count int;last time.Time}
func(s *Service)ObserveWAF(ctx context.Context,id int64,name,ip,reason string,blocked,ban bool){
 if s==nil||s.store==nil||id<=0||!blocked{return}
 cfg,err:=s.cachedAccessConfig(ctx);if err!=nil{return}
 now:=time.Now()
 if ban&&cfg.OnWAFBan{s.enqueueAlert(EventWAFBan,"WAF 临时封禁",fmt.Sprintf("服务：%s（#%d），来源 IP：%s。已达到自动封禁条件。",name,id,ip));return}
 if !cfg.OnWAFBlock{return}
 s.wafNoticeMu.Lock()
 if s.wafNoticeBuckets==nil{s.wafNoticeBuckets=map[int64]wafNoticeBucket{}}
 if len(s.wafNoticeBuckets)>=1024{for key,b:=range s.wafNoticeBuckets{if now.Sub(b.last)>time.Hour{delete(s.wafNoticeBuckets,key)}}}
 b,ok:=s.wafNoticeBuckets[id];if !ok&&len(s.wafNoticeBuckets)>=1024{s.wafNoticeMu.Unlock();return}
 b.count++;send:=b.last.IsZero()||now.Sub(b.last)>=5*time.Minute
 count:=b.count;if send{b.count=0;b.last=now};s.wafNoticeBuckets[id]=b;s.wafNoticeMu.Unlock()
 if send{s.enqueueAlert(EventWAFBlock,"WAF 已拒绝请求",fmt.Sprintf("服务：%s（#%d），本轮累计拒绝 %d 次，最近来源 IP：%s，原因：%s。请查看 WAF 日志。",name,id,count,ip,reason))}
}
