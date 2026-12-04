package notify

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "time"
)
const wafNoticeWindow=5*time.Minute
const wafPendingLimit=1024
const wafBatchSize=128
type wafPendingEvent struct {
 id int64
 count int64
 firstName,firstIP,firstReason string
 name,ip,reason string
}
// Requests update only bounded in-memory aggregates. The batch writer
// commits first notices, counters and outbox rows together, not per request.
// Raw WAF events are logged independently. A wake-driven writer reduces the
// uncommitted window; abrupt termination can still lose queued events.
func(s *Service)ObserveWAF(ctx context.Context,id int64,name,ip,reason string,blocked,ban bool){
 if s==nil||s.store==nil||s.historyDB==nil||id<=0||!blocked{return}
 cfg,err:=s.cachedAccessConfig(ctx);if err!=nil{return}
 if !cfg.OnWAFBlock&&!(ban&&cfg.OnWAFBan){return}
 name=noticeText(name,120);ip=noticeText(ip,64);reason=noticeText(reason,120)
 s.wafMu.Lock();defer func(){s.wafMu.Unlock();select{case s.wafWake<-struct{}{}:default:}}()
 if ban&&cfg.OnWAFBan{
  if len(s.wafBanPending)<wafPendingLimit{
   s.wafBanPending=append(s.wafBanPending,withNoticeTarget(noticeFor(EventWAFBan,"WAF 临时封禁",fmt.Sprintf("服务：%s（#%d），来源 IP：%s。已达到自动封禁条件。",name,id,ip)),fmt.Sprint(id),ip))
  }else{s.wafDropped++}
 }
 if !cfg.OnWAFBlock{return}
 if s.wafPending==nil{s.wafPending=make(map[int64]wafPendingEvent)}
 e,ok:=s.wafPending[id]
 if !ok{
  if len(s.wafPending)>=wafPendingLimit{s.wafDropped++;return}
  e=wafPendingEvent{id:id,firstName:name,firstIP:ip,firstReason:reason}
 }
 e.count++;e.name,e.ip,e.reason=name,ip,reason
 s.wafPending[id]=e
}
func(s *Service)RunWAFNotices(ctx context.Context){
 // Wake on traffic, batch for 100ms, and periodically flush expired windows.
 tick:=time.NewTicker(2*time.Second);defer tick.Stop()
 flush:=func(expire bool){c,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel();if err:=s.flushWAFNotices(c,expire);err!=nil&&ctx.Err()==nil{s.logger.Warn("WAF notice flush failed","error",err.Error())}}
 for{
  select{
  case <-ctx.Done():return
  case <-tick.C:flush(true)
  case <-s.wafWake:
   timer:=time.NewTimer(100*time.Millisecond)
   select{case <-ctx.Done():timer.Stop();return;case <-timer.C:}
   // The timer already coalesced incoming wake signals. Drain before flushing;
   // arrivals during the flush still schedule another batch.
   select{case <-s.wafWake:default:}
   flush(false)
  }
 }
}
func(s *Service)takeWAFBatch()([]wafPendingEvent,[]Notice,uint64){
 s.wafMu.Lock();defer s.wafMu.Unlock()
 entries:=make([]wafPendingEvent,0,wafBatchSize)
 for id,e:=range s.wafPending{
  entries=append(entries,e);delete(s.wafPending,id)
  if len(entries)==wafBatchSize{break}
 }
 n:=min(len(s.wafBanPending),wafBatchSize)
 bans:=append([]Notice(nil),s.wafBanPending[:n]...)
 copy(s.wafBanPending,s.wafBanPending[n:])
 clear(s.wafBanPending[len(s.wafBanPending)-n:])
 s.wafBanPending=s.wafBanPending[:len(s.wafBanPending)-n]
 dropped:=s.wafDropped;s.wafDropped=0
 return entries,bans,dropped
}
func(s *Service)restoreWAFBatch(entries []wafPendingEvent,bans []Notice){
 s.wafMu.Lock();defer s.wafMu.Unlock()
 if s.wafPending==nil{s.wafPending=make(map[int64]wafPendingEvent)}
 for _,e:=range entries{
  if newer,ok:=s.wafPending[e.id];ok{
   e.count+=newer.count;e.name,e.ip,e.reason=newer.name,newer.ip,newer.reason
  }else if len(s.wafPending)>=wafPendingLimit{s.wafDropped+=uint64(e.count);continue}
  s.wafPending[e.id]=e
 }
 room:=wafPendingLimit-len(s.wafBanPending)
 if len(bans)>room{s.wafDropped+=uint64(len(bans)-room);bans=bans[:room]}
 s.wafBanPending=append(bans,s.wafBanPending...)
}
func(s *Service)persistWAFBatch(ctx context.Context,cfg RuntimeConfig,entries []wafPendingEvent,bans []Notice)(uint64,error){
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
 var dropped uint64
 if cfg.OnWAFBlock{
  for _,e:=range entries{
   var count int64
   err=tx.QueryRowContext(ctx,`INSERT INTO notification_waf_window(service_id,due_at,count,name,ip,reason)
 SELECT ?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM notification_waf_window WHERE service_id=?) OR (SELECT COUNT(*) FROM notification_waf_window)<1024
 ON CONFLICT(service_id) DO UPDATE SET count=count+?,name=excluded.name,ip=excluded.ip,reason=excluded.reason RETURNING count`,
   e.id,time.Now().Add(wafNoticeWindow).Unix(),e.count-1,e.name,e.ip,e.reason,e.id,e.count).Scan(&count)
   if errors.Is(err,sql.ErrNoRows){dropped+=uint64(e.count);continue}
   if err!=nil{return 0,err}
   if count==e.count-1{
    if err=insertEvent(ctx,tx,withNoticeTarget(noticeFor(EventWAFBlock,"WAF 已拒绝请求",fmt.Sprintf("服务：%s（#%d），来源 IP：%s，原因：%s。",e.firstName,e.id,e.firstIP,e.firstReason)),fmt.Sprint(e.id),e.firstIP),cfg);err!=nil{return 0,err}
   }
  }
 }
 if cfg.OnWAFBan{for _,n:=range bans{if err=insertEvent(ctx,tx,n,cfg);err!=nil{return 0,err}}}
 return dropped,tx.Commit()
}
func(s *Service)FlushWAFNotices(ctx context.Context)error{return s.flushWAFNotices(ctx,true)}
func(s *Service)flushWAFNotices(ctx context.Context,expire bool)error{
 if s==nil||s.historyDB==nil{return nil}
 s.wafFlushMu.Lock();defer s.wafFlushMu.Unlock()
 view,err:=s.store.Load(ctx);if err!=nil{return err};cfg:=view.Runtime("","","")
 // Each transaction is bounded; failures requeue aggregates without a busy loop.
 for i:=0;i<wafPendingLimit/wafBatchSize;i++{
  if err:=ctx.Err();err!=nil{return err}
  entries,bans,dropped:=s.takeWAFBatch()
  if dropped>0{s.logger.Warn("WAF notification queue capacity exceeded","dropped",dropped)}
  if len(entries)==0&&len(bans)==0{break}
  dropped,err=s.persistWAFBatch(ctx,cfg,entries,bans)
  if err!=nil{s.restoreWAFBatch(entries,bans);return err}
  if dropped>0{s.logger.Warn("WAF notification window capacity exceeded","dropped",dropped)}
 }
 // Expired windows need only the periodic tick or shutdown drain, not a
 // separate write transaction on every burst of WAF traffic.
 if !expire{return nil}
 // Committed windows survive restart; consume with the local notice and outbox.
 for i:=0;i<128;i++{
  if err:=ctx.Err();err!=nil{return err}
  found,err:=s.flushWAFWindow(ctx,cfg);if err!=nil{return err};if !found{return nil}
 }
 return nil
}
func(s *Service)flushWAFWindow(ctx context.Context,cfg RuntimeConfig)(bool,error){
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return false,err};defer tx.Rollback()
 var id int64;var count int;var name,ip,reason string
 err=tx.QueryRowContext(ctx,`DELETE FROM notification_waf_window WHERE service_id=(SELECT service_id FROM notification_waf_window WHERE due_at<=? ORDER BY due_at,service_id LIMIT 1) RETURNING service_id,count,name,ip,reason`,time.Now().Unix()).Scan(&id,&count,&name,&ip,&reason)
 if errors.Is(err,sql.ErrNoRows){return false,nil};if err!=nil{return false,err}
 if count>0&&cfg.OnWAFBlock{
  if err=insertEvent(ctx,tx,withNoticeTarget(noticeFor(EventWAFBlock,"WAF 拒绝请求汇总",fmt.Sprintf("服务：%s（#%d），新增拒绝 %d 次，最近来源 IP：%s，原因：%s。",name,id,count,ip,reason)),fmt.Sprint(id),""),cfg);err!=nil{return false,err}
  if _,err=tx.ExecContext(ctx,"INSERT INTO notification_waf_window(service_id,due_at,count,name,ip,reason) VALUES(?,?,0,?,?,?)",id,time.Now().Add(wafNoticeWindow).Unix(),name,ip,reason);err!=nil{return false,err}
 }
 return true,tx.Commit()
}
