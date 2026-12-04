package notify

import (
 "context"
 "database/sql"
 "errors"
 "time"
)
func insertEvent(ctx context.Context,tx *sql.Tx,n Notice,cfg RuntimeConfig)error{
 if err:=insertNotice(ctx,tx,n);err!=nil{return err}
 if cfg.Type==""{return nil}
 // Bound pending deliveries independently from the inbox. Overflow is recorded
 // as a skipped delivery; the local event remains available.
 channel:=deliveryChannel(cfg)
 res,err:=tx.ExecContext(ctx,"INSERT INTO notification_outbox(event,title,detail,channel) SELECT ?,?,?,? WHERE (SELECT COUNT(*) FROM notification_outbox)<1000",n.Event,n.Title,n.Detail,channel)
 if err!=nil{return err};count,err:=res.RowsAffected();if err!=nil{return err}
 if count==0{
  if _,err=tx.ExecContext(ctx,"INSERT INTO notify_delivery_history(at,event,channel,state,detail) VALUES(?,?,?,?,?)",n.At,n.Event,channel,"skipped","待推送队列已满；站内消息已保存");err!=nil{return err}
  _,err=tx.ExecContext(ctx,"DELETE FROM notify_delivery_history WHERE id <= (SELECT id FROM notify_delivery_history ORDER BY id DESC LIMIT 1 OFFSET ?)",deliveryHistoryLimit)
 }
 return err
}
func(s *Service)persistEvent(ctx context.Context,event,title,detail,key string,ttl time.Duration, target ...string)error{
 view,err:=s.store.Load(ctx);if err!=nil{return err};cfg:=view.Runtime("","","")
 if !s.enabledFor(cfg,event){return nil}
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if key!=""&&ttl>0{
  now:=time.Now().Unix()
  if _,err=tx.ExecContext(ctx,"DELETE FROM notification_dedup WHERE expires_at<=?",now);err!=nil{return err}
  res,e:=tx.ExecContext(ctx,"INSERT INTO notification_dedup(key,expires_at) VALUES(?,?) ON CONFLICT(key) DO NOTHING",event+":"+key,time.Now().Add(ttl).Unix());if e!=nil{return e}
  n,e:=res.RowsAffected();if e!=nil{return e};if n==0{return tx.Commit()}
 }
 n:=noticeFor(event,title,detail)
 if len(target)==2{n=withNoticeTarget(n,target[0],target[1])}
 if err=insertEvent(ctx,tx,n,cfg);err!=nil{return err}
 return tx.Commit()
}
// A single scheduled consumer retries failed deliveries with bounded backoff.
// Delivery is at-least-once: a crash after remote acknowledgement can duplicate
// a push, but never duplicates the local inbox entry.
func(s *Service)DrainOutbox(ctx context.Context)error{
 if s.historyDB==nil{return nil}
 if !s.outboxMu.TryLock(){return nil};defer s.outboxMu.Unlock()
 for i:=0;i<8&&ctx.Err()==nil;i++{
  var id int64;var event,title,detail,channel string;var attempts int
  err:=s.historyDB.QueryRowContext(ctx,"SELECT id,event,title,detail,channel,attempts FROM notification_outbox WHERE next_at<=? ORDER BY id LIMIT 1",time.Now().Unix()).Scan(&id,&event,&title,&detail,&channel,&attempts)
  if errors.Is(err,sql.ErrNoRows){return nil};if err!=nil{return err}
  sendCtx,cancel:=context.WithTimeout(ctx,15*time.Second);done:=s.deliver(sendCtx,event,title,detail,channel);cancel()
  saveCtx,stop:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second)
  if done||attempts>=2{_,err=s.historyDB.ExecContext(saveCtx,"DELETE FROM notification_outbox WHERE id=?",id)}else{_,err=s.historyDB.ExecContext(saveCtx,"UPDATE notification_outbox SET attempts=attempts+1,next_at=? WHERE id=?",time.Now().Add(time.Duration(30*(1<<attempts))*time.Second).Unix(),id)}
  stop();if err!=nil{return err}
 }
 return ctx.Err()
}
