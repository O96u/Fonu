package notify

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "time"
)
const wafNoticeWindow=5*time.Minute

// WAF event details are already captured by the WAF log. Keep only bounded
// summary metadata here, in the same transaction as the first notice.
func(s *Service)ObserveWAF(ctx context.Context,id int64,name,ip,reason string,blocked,ban bool){
 if s==nil||s.store==nil||id<=0||!blocked{return}
 cfg,err:=s.cachedAccessConfig(ctx);if err!=nil{return}
 if ban&&cfg.OnWAFBan{s.enqueueAlert(EventWAFBan,"WAF 临时封禁",fmt.Sprintf("服务：%s（#%d），来源 IP：%s。已达到自动封禁条件。",name,id,ip))}
 if !cfg.OnWAFBlock||s.historyDB==nil{return}
 c,cancel:=context.WithTimeout(context.WithoutCancel(ctx),250*time.Millisecond);defer cancel()
 if err=s.recordWAFWindow(c,cfg,id,name,ip,reason);err!=nil{s.logger.Warn("WAF notification summary persistence failed","service_id",id,"error",err.Error())}
}
func(s *Service)recordWAFWindow(ctx context.Context,cfg RuntimeConfig,id int64,name,ip,reason string)error{
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 name=noticeText(name,120);ip=noticeText(ip,64);reason=noticeText(reason,120)
 var count int
 err=tx.QueryRowContext(ctx,`INSERT INTO notification_waf_window(service_id,due_at,count,name,ip,reason)
 SELECT ?,?,0,?,?,? WHERE EXISTS(SELECT 1 FROM notification_waf_window WHERE service_id=?) OR (SELECT COUNT(*) FROM notification_waf_window)<1024
 ON CONFLICT(service_id) DO UPDATE SET count=count+1,name=excluded.name,ip=excluded.ip,reason=excluded.reason RETURNING count`,
 id,time.Now().Add(wafNoticeWindow).Unix(),name,ip,reason,id).Scan(&count)
 if errors.Is(err,sql.ErrNoRows){return fmt.Errorf("WAF notification window capacity reached")}
 if err!=nil{return err}
 if count==0{
  if err=insertEvent(ctx,tx,noticeFor(EventWAFBlock,"WAF 已拒绝请求",fmt.Sprintf("服务：%s（#%d），来源 IP：%s，原因：%s。",name,id,ip,reason)),cfg);err!=nil{return err}
 }
 return tx.Commit()
}
func(s *Service)FlushWAFNotices(ctx context.Context)error{
 if s.historyDB==nil{return nil}
 view,err:=s.store.Load(ctx);if err!=nil{return err};cfg:=view.Runtime("","","")
 // Consume each window atomically with its local notice and outbox row.
 // A failed transaction leaves its count available for the next run.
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
  if err=insertEvent(ctx,tx,noticeFor(EventWAFBlock,"WAF 拒绝请求汇总",fmt.Sprintf("服务：%s（#%d），新增拒绝 %d 次，最近来源 IP：%s，原因：%s。",name,id,count,ip,reason)),cfg);err!=nil{return false,err}
  if _,err=tx.ExecContext(ctx,"INSERT INTO notification_waf_window(service_id,due_at,count,name,ip,reason) VALUES(?,?,0,?,?,?)",id,time.Now().Add(wafNoticeWindow).Unix(),name,ip,reason);err!=nil{return false,err}
 }
 return true,tx.Commit()
}
