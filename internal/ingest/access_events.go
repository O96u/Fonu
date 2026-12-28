package ingest

import (
 "context"
 "fmt"
 "io"
 "os"
 "strings"
 "time"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/settings"
)

type AccessEvent struct{
 ID int64
 At time.Time
 ClientIP string
 Status int
 Line string
 RequestID string
 WAFInspected,WAFHit,WAFThresholdHit,WAFWouldBlock,WAFScoreKnown bool
 WAFServiceID int64
}

type AccessQuery struct{
 ServiceID int64
 From,To,Snapshot time.Time
 IP string
 Status int
 RequestID string
}


// WriteAccessBatch is called by one bounded native queue worker. Persist raw
// history and facts atomically, then fan out to traffic and live subscribers.
func(s *Service) WriteAccessBatch(entries []logstore.AccessEntry)error{
 if len(entries)==0{return nil}
 s.directMu.Lock();defer s.directMu.Unlock()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 s.mu.RLock()
 bindings:=s.bindings
 handlers:=append([]LineHandler(nil),s.handlers...)
 s.mu.RUnlock()
 events:=make([]AccessEvent,0,len(entries))
 facts:=make([]FactRow,0,len(entries))
 parsed:=make([]ParsedLine,0,len(entries))
 for _,entry:=range entries{
  at,ok:=logstore.ParseAccessTime(entry.Time);if !ok{at=time.Now()}
  if s.rawClearAt.IsZero()||!at.Before(s.rawClearAt){events=append(events,AccessEvent{At:at,ClientIP:entry.ClientIP,Status:entry.Status,Line:logstore.FormatAccess(entry),RequestID:entry.RequestID,WAFInspected:entry.WAFInspected,WAFHit:entry.WAFHit,WAFThresholdHit:entry.WAFThresholdHit,WAFWouldBlock:entry.WAFWouldBlock,WAFScoreKnown:entry.WAFScoreKnown,WAFServiceID:entry.WAFServiceID})}
  if row,ok:=s.entryToFact(entry,bindings);ok{
   if s.statsClearAt.IsZero()||!row.TS.Before(s.statsClearAt){facts=append(facts,row)}
   parsed=append(parsed,ParsedLine{Entry:entry,At:row.TS})
  }
 }
 if err:=db.RetryBusy(ctx,func(ctx context.Context)error{return s.store.insertBatch(ctx,facts,"",nil,events)});err!=nil{s.logger.Error("native access batch failed","error",err.Error(),"count",len(entries));return err}
 if len(events)>0{s.publishAccess(events)}
 for _,row:=range facts{s.realtime.Add(row)}
 for _,event:=range parsed{for _,handler:=range handlers{if handler!=nil{handler(event)}}}
 return nil
}

// Historic current-file statistics resume at their transactional offset.
// Old archives remain available to the history API, but never become a live
// producer again. Maintenance may rewrite legacy files only after the
// durable completion marker has been committed.
func(s *Service) importLegacyAccess(ctx context.Context){
 s.legacyMu.Lock();defer s.legacyMu.Unlock()
 complete,err:=s.store.LoadState(ctx,s.path+"#native-complete");if err!=nil{s.logger.Warn("legacy migration marker unavailable","error",err);return};if complete.Offset==1{return}
 markComplete:=func(){if err:=s.store.SaveState(ctx,s.path+"#native-complete",IngestState{Offset:1});err!=nil{s.logger.Warn("legacy migration marker save failed","error",err)}}
 st,err:=s.store.LoadState(ctx,s.path);if err!=nil{s.logger.Warn("legacy access migration state unavailable","error",err.Error());return}
 info,err:=os.Stat(s.path);if os.IsNotExist(err){markComplete();return};if err!=nil{s.logger.Warn("legacy access file unavailable","error",err.Error());return}
 offset:=st.Offset
 if offset==0&&s.settings!=nil{skip,_:=s.settings.GetBool(ctx,settings.KeyAnalyticsSkipHistoryBackfill);if skip{if err:=s.store.SaveState(ctx,s.path,IngestState{Offset:info.Size(),FileSize:info.Size(),MtimeNs:info.ModTime().UnixNano()});err!=nil{s.logger.Warn("legacy skip marker failed","error",err);return};markComplete();return}}
 if offset>info.Size(){offset=0}
 for offset<info.Size(){
  if ctx.Err()!=nil{return}
  next,rows:=s.readFrom(offset)
  if next<=offset{return}
  if err:=s.commitRead(ctx,next,rows);err!=nil{
   s.logger.Warn("legacy access migration batch failed","error",err.Error())
   select{case <-ctx.Done():return;case <-time.After(time.Second):continue}
  }
  offset=next
 }
 markComplete()
 s.logger.Info("legacy access migration complete","offset",offset)
}

func(s *Store) PurgeAccessEvents(ctx context.Context,cutoff time.Time)error{
 for{
  res,err:=s.db.ExecContext(ctx,"DELETE FROM access_events WHERE id IN (SELECT id FROM access_events WHERE ts<? ORDER BY ts LIMIT 2000)",cutoff.UTC().Format(time.RFC3339))
  if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n<2000{return nil}
  select{case <-ctx.Done():return ctx.Err();case <-time.After(10*time.Millisecond):}
 }
}

func(s *Service) CountAccessEvents(ctx context.Context)(int,error){
 var n int;err:=s.store.db.QueryRowContext(ctx,"SELECT count(*) FROM access_events").Scan(&n);return n,err
}
func(s *Service) CountRetainedAccessEvents(ctx context.Context,cutoff time.Time)(int,error){
 if cutoff.IsZero(){return s.CountAccessEvents(ctx)}
 var n int;err:=s.store.db.QueryRowContext(ctx,"SELECT count(*) FROM access_events WHERE ts>=?",cutoff.UTC().Format(time.RFC3339)).Scan(&n);return n,err
}

// VisitAccessHistory reads the database first and then pre-cutover files.
// Returning false stops both sources, avoiding scans of old logs for recent
// pages. The direct writer never appends to the old files, so no duplicate
// record is introduced by querying both sources.
func(s *Service) VisitAccessHistory(ctx context.Context,q AccessQuery,visit func(string)bool)error{
 where:=[]string{"1=1"};args:=[]any{}
 if !q.From.IsZero(){where=append(where,"ts>=?");args=append(args,q.From.UTC().Format(time.RFC3339))}
 if !q.To.IsZero(){where=append(where,"ts<=?");args=append(args,q.To.UTC().Format(time.RFC3339))}
 if !q.Snapshot.IsZero(){where=append(where,"ts<=?");args=append(args,q.Snapshot.UTC().Format(time.RFC3339))}
 if q.ServiceID>0{where=append(where,"waf_service_id=?");args=append(args,q.ServiceID)}
 if q.RequestID!=""{where=append(where,"request_id=?");args=append(args,q.RequestID)}
 if q.IP!=""{where=append(where,"client_ip=? COLLATE NOCASE");args=append(args,q.IP)}
 if q.Status>0{where=append(where,"status=?");args=append(args,q.Status)}
 rows,err:=s.store.db.QueryContext(ctx,"SELECT line FROM access_events WHERE "+strings.Join(where," AND ")+" ORDER BY id DESC",args...)
 if err!=nil{return err}
 defer rows.Close()
 for rows.Next(){var line string;if err:=rows.Scan(&line);err!=nil{return err};if !visit(line){return nil}}
 if err:=rows.Err();err!=nil{return err};if err:=rows.Close();err!=nil{return err}
 if q.RequestID!=""||q.ServiceID>0{return nil}
 return logstore.VisitHistory(ctx,s.path,visit)
}

func(s *Service) recentAccess(ctx context.Context,limit int,through int64)([]AccessEvent,error){
 if limit<1{return nil,nil}
 rows,err:=s.store.db.QueryContext(ctx,"SELECT id,line FROM access_events WHERE id<=? ORDER BY id DESC LIMIT ?",through,limit)
 if err!=nil{return nil,err};defer rows.Close()
 out:=make([]AccessEvent,0,limit)
 for rows.Next(){var e AccessEvent;if err:=rows.Scan(&e.ID,&e.Line);err!=nil{return nil,err};out=append(out,e)}
 if err:=rows.Err();err!=nil{return nil,err}
 for i,j:=0,len(out)-1;i<j;i,j=i+1,j-1{out[i],out[j]=out[j],out[i]}
 return out,nil
}
func(s *Service) latestAccessID(ctx context.Context)(int64,error){
 var id int64;err:=s.store.db.QueryRowContext(ctx,"SELECT COALESCE(max(id),0) FROM access_events").Scan(&id);return id,err
}
func(s *Service) TailAccessLines(ctx context.Context,limit int)([]string,error){
 if limit<1{return []string{},nil};if limit>8000{limit=8000}
 id,err:=s.latestAccessID(ctx);if err!=nil{return nil,err}
 events,err:=s.recentAccess(ctx,limit,id);if err!=nil{return nil,err}
 var lines []string
 if len(events)<limit{lines,err=logstore.TailLines(s.path,limit-len(events));if err!=nil{return nil,err}}
 for _,event:=range events{lines=append(lines,event.Line)}
 return lines,nil
}

func(s *Service) subscribeAccess()(chan []AccessEvent,func()){
 ch:=make(chan []AccessEvent,8)
 s.accessMu.Lock();s.accessSubscribers[ch]=struct{}{};s.accessMu.Unlock()
 return ch,func(){s.accessMu.Lock();if _,ok:=s.accessSubscribers[ch];ok{delete(s.accessSubscribers,ch);close(ch)};s.accessMu.Unlock()}
}
func(s *Service) publishAccess(events []AccessEvent){
 s.accessMu.Lock();defer s.accessMu.Unlock()
 for ch:=range s.accessSubscribers{
  select{case ch<-events:default:delete(s.accessSubscribers,ch);close(ch)}
 }
}

// One fan-out producer; no per-connection polling or open file handles. A
// slow client is disconnected and can reconnect using its initial tail.
func(s *Service) StreamAccess(ctx context.Context,w io.Writer,flush func()error,tail int,filter logstore.LineFilter)error{
 if tail<0{tail=0};if tail>1000{tail=1000}
 ch,unsubscribe:=s.subscribeAccess();defer unsubscribe()
 cursor,err:=s.latestAccessID(ctx);if err!=nil{return err}
 initial,err:=s.recentAccess(ctx,tail,cursor);if err!=nil{return err}
 emit:=func(line string)error{
  line=strings.TrimRight(line,"\r\n")
  if strings.TrimSpace(line)==""||(filter!=nil&&!filter(line)){return nil}
  _,err:=fmt.Fprintf(w,"event: log\ndata: %s\n\n",strings.ReplaceAll(line,"\r"," "));return err
 }
 if len(initial)<tail{
  legacy,err:=logstore.TailLines(s.path,tail-len(initial));if err!=nil{return err}
  for _,line:=range legacy{if err:=emit(line);err!=nil{return err}}
 }
 for _,event:=range initial{if err:=emit(event.Line);err!=nil{return err}}
 if _,err:=io.WriteString(w,": connected\n\n");err!=nil{return err}
 if err:=flush();err!=nil{return err}
 heartbeat:=time.NewTicker(15*time.Second);defer heartbeat.Stop()
 for{
  select{
  case <-ctx.Done():return ctx.Err()
  case <-heartbeat.C:
   if _,err:=io.WriteString(w,": heartbeat\n\n");err!=nil{return err};if err:=flush();err!=nil{return err}
  case events,ok:=<-ch:
   if !ok{return nil}
   for _,event:=range events{if event.ID>cursor{if err:=emit(event.Line);err!=nil{return err};cursor=event.ID}}
   if err:=flush();err!=nil{return err}
  }
 }
}
