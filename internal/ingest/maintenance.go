package ingest

import(
 "context"
 "fmt"
 "time"

 "github.com/fonu/fonu/internal/logstore"
)

// Legacy files may still be read by the migration job. Never rewrite them
// until the durable migration-complete marker has been committed.
func(s *Service) MaintainLegacy(ctx context.Context,cutoff time.Time,clearAll bool)error{
 s.legacyMu.Lock();defer s.legacyMu.Unlock()
 done,err:=s.store.LoadState(ctx,s.path+"#native-complete");if err!=nil{return err}
 if done.Offset!=1{return fmt.Errorf("历史访问日志尚未完成迁移，请稍后重试")}
 return logstore.MaintainHistory(ctx,s.path,"access",cutoff,true,clearAll)
}

// ClearAccess serializes with the native writer, retains analytics by default,
// and preserves the durable migration marker so cleared data cannot return.
func(s *Service) ClearAccess(ctx context.Context,clearStats bool)(int64,error){
 if s.BackfillActive(){return 0,fmt.Errorf("历史访问日志正在迁移，请稍后重试")}
 s.directMu.Lock();defer s.directMu.Unlock()
 if err:=s.MaintainLegacy(ctx,time.Time{},true);err!=nil{return 0,err}
 // Legacy access timestamps have second precision. Discard queued records
 // at or before the clear second; fresh later records remain visible.
 cutoff:=time.Now().UTC().Truncate(time.Second).Add(time.Second)
 tx,err:=s.store.db.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
 res,err:=tx.ExecContext(ctx,"DELETE FROM access_events");if err!=nil{return 0,err}
 if clearStats{
  // Deletion triggers also remove access_minute_ip rollups.
  if _,err=tx.ExecContext(ctx,"DELETE FROM access_facts");err!=nil{return 0,err}
  if _,err=tx.ExecContext(ctx,"DELETE FROM access_minute_ip");err!=nil{return 0,err}
 }
 if err=tx.Commit();err!=nil{return 0,err}
 s.rawClearAt=cutoff
 if clearStats{s.statsClearAt=cutoff;s.realtime.Reset()}
 return res.RowsAffected()
}
