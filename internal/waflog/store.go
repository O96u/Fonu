// Package waflog stores request-level WAF events, not raw request payloads.
package waflog

import (
 "context"
 "database/sql"
 "encoding/json"
 "fmt"
 "net/netip"
 "strings"
 "sync/atomic"
 "sync"
 "encoding/hex"
 "time"
 "unicode/utf8"
 "github.com/fonu/fonu/internal/settings"
)

const maxRows=200000
const queueSize=1024

type Target struct {Tag string `json:"tag,omitempty"`;Variable string `json:"variable"`;Field string `json:"field,omitempty"`}
type Match struct {RuleID int `json:"rule_id"`;Name string `json:"name"`;Targets []Target `json:"targets,omitempty"`}
type Event struct {
 sequence uint64
 ID int64 `json:"id"`
 Time time.Time `json:"time"`
 ServiceID int64 `json:"service_id"`
 Service string `json:"service"`
 Domain string `json:"domain"`
 Port int `json:"port"`
 ClientIP string `json:"client_ip"`
 Method string `json:"method"`
 RuleIDs []int `json:"rule_ids"`
 Category string `json:"category"`
 Action string `json:"action"`
 Score int `json:"score"`
 Threshold int `json:"inbound_threshold,omitempty"`
 ThresholdReached *bool `json:"threshold_reached,omitempty"`
 WouldBlock *bool `json:"would_block,omitempty"`
 EffectiveMode string `json:"effective_mode,omitempty"`
 CRSVersion string `json:"crs_version,omitempty"`
 CorazaVersion string `json:"coraza_version,omitempty"`
 ProfileID string `json:"profile_id,omitempty"`
 ProfileName string `json:"profile_name,omitempty"`
 PolicyRevision string `json:"policy_revision,omitempty"`
 Reason string `json:"reason,omitempty"`
 InterruptRuleID int `json:"interrupt_rule_id,omitempty"`
 ResponseState string `json:"response_state,omitempty"`
 OutboundScore *int `json:"outbound_score,omitempty"`
 OutboundThreshold *int `json:"outbound_threshold,omitempty"`
 Path string `json:"path,omitempty"`
 RequestID string `json:"request_id,omitempty"`
 Matches []Match `json:"matches,omitempty"`
 Paranoia int `json:"paranoia"`
 DetectionParanoia int `json:"detection_paranoia,omitempty"`
 DetectionScore *int `json:"detection_score,omitempty"`
 LevelScores *[4]int `json:"level_scores,omitempty"`
 Review string `json:"review,omitempty"`
 DurationMS float64 `json:"duration_ms"`
 Partial bool `json:"partial"`
 Geo string `json:"geo,omitempty"`
}
type Store struct{
 db *sql.DB
 settings *settings.Store
 queue chan Event
 dropped atomic.Uint64
 writeMu sync.Mutex
 sequence atomic.Uint64
 clearedThrough uint64 // guarded by writeMu
 partial,partialBlocked atomic.Uint64
}
func New(db *sql.DB,settings *settings.Store)*Store{return &Store{db:db,settings:settings,queue:make(chan Event,queueSize)}}
func(s *Store) Dropped()uint64{return s.dropped.Load()}
func(s *Store) ObservePartial(blocked bool){s.partial.Add(1);if blocked{s.partialBlocked.Add(1)}}
func(s *Store) PartialCounts()(uint64,uint64){return s.partial.Load(),s.partialBlocked.Load()}
func bounded(s string,n int)string{
 s=strings.Map(func(r rune)rune{if r<32||r==127{return -1};return r},s)
 if len(s)>n{s=s[:n];for !utf8.ValidString(s){s=s[:len(s)-1]}}
 return s
}
// Record accepts events only from trusted in-process callers. No public write API.
// Never include headers, query strings, body data or matched payloads.
func(s *Store) Record(e Event)bool{return s.record(e,false)}
// RecordPreview is reserved for actual requests on the isolated native test listener.
func(s *Store) RecordPreview(e Event)bool{
 e.ServiceID=0;e.Service="原生网关测试";e.Domain="";e.Port=0
 return s.record(e,true)
}
func(s *Store) record(e Event,preview bool)bool{
 if e.Action!="detect"&&e.Action!="block"&&e.Action!="whitelist"{return false}
 limitEvent:=e.Partial&&e.WouldBlock!=nil&&*e.WouldBlock
 if (len(e.RuleIDs)==0&&!limitEvent)||(!preview&&e.ServiceID<=0){return false}
 ip,err:=netip.ParseAddr(e.ClientIP);if err!=nil{return false};e.ClientIP=ip.Unmap().String()
 e.sequence=s.sequence.Add(1)
 e.Time=time.Now().UTC()
 e.Path=bounded(e.Path,256)
 if raw,err:=hex.DecodeString(e.RequestID);err!=nil||len(raw)!=16{e.RequestID=""}
 if e.EffectiveMode!="block"&&e.EffectiveMode!="detect"{e.EffectiveMode=""}
 if e.Threshold<=0{e.Threshold=0;e.ThresholdReached=nil}
 if len(e.Matches)>16{e.Matches=e.Matches[:16]}
 e.Matches=append([]Match(nil),e.Matches...)
 for i:=range e.Matches{m:=&e.Matches[i];m.Name=bounded(m.Name,200);if len(m.Targets)>4{m.Targets=m.Targets[:4]};m.Targets=append([]Target(nil),m.Targets...);for j:=range m.Targets{if m.Targets[j].Tag!=""{m.Targets[j].Tag=scopeTag(e.ServiceID,m.Targets[j])};m.Targets[j].Variable=bounded(m.Targets[j].Variable,48);m.Targets[j].Field=bounded(m.Targets[j].Field,48)}}
 e.Service=bounded(e.Service,128);e.Domain=bounded(e.Domain,253);e.Method=bounded(e.Method,16)
 if e.Port<1||e.Port>65535{e.Port=0}
 if !ValidCategory(e.Category){e.Category="other"}
 e.CRSVersion=bounded(e.CRSVersion,64);e.CorazaVersion=bounded(e.CorazaVersion,64);e.ProfileID=bounded(e.ProfileID,40);e.ProfileName=bounded(e.ProfileName,128);e.PolicyRevision=bounded(e.PolicyRevision,64);e.Reason=bounded(e.Reason,40);e.ResponseState=bounded(e.ResponseState,32)
 e.Review=""
 if len(e.RuleIDs)>32{e.RuleIDs=e.RuleIDs[:32]}
 ids:=make([]int,0,len(e.RuleIDs));seen:=map[int]bool{}
 for _,id:=range e.RuleIDs{if id>0&&!seen[id]{ids=append(ids,id);seen[id]=true}}
 if len(ids)==0&&!limitEvent{return false};e.RuleIDs=ids
 if e.Score< -1{e.Score=-1};if e.Paranoia<1||e.Paranoia>4{e.Paranoia=1}
 if e.DurationMS<0||e.DurationMS>60000||e.DurationMS!=e.DurationMS{e.DurationMS=0}
 select{case s.queue<-e:return true;default:s.dropped.Add(1);return false}
}
func(s *Store) retention(ctx context.Context)int{
 if s.settings!=nil{if n,err:=s.settings.GetInt(ctx,settings.KeyWAFRetentionDays);err==nil&&n>=1&&n<=365{return n}}
 return 30
}
func(s *Store) cutoff(ctx context.Context)int64{return time.Now().UTC().AddDate(0,0,-s.retention(ctx)).UnixMilli()}
func(s *Store) prune(ctx context.Context)error{
 if _,err:=s.db.ExecContext(ctx,"DELETE FROM waf_events WHERE at_ms < ?",s.cutoff(ctx));err!=nil{return err}
 _,err:=s.db.ExecContext(ctx,"DELETE FROM waf_events WHERE id IN (SELECT id FROM waf_events ORDER BY id DESC LIMIT -1 OFFSET ?)",maxRows)
 return err
}
func(s *Store) flush(ctx context.Context,events []Event)error{
 if len(events)==0{return nil}
 s.writeMu.Lock();defer s.writeMu.Unlock()
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 for _,e:=range events{
  if s.clearedThrough!=0 && e.sequence<=s.clearedThrough{continue}
  ids,_:=json.Marshal(e.RuleIDs)
  matches,_:=json.Marshal(e.Matches)
  levels,_:=json.Marshal(e.LevelScores)
  action,white:=e.Action,e.Action=="whitelist";if white{action="detect"}
  if _,err=tx.ExecContext(ctx,"INSERT INTO waf_events(at_ms,service_id,service,domain,port,client_ip,method,rule_ids,category,action,score,paranoia,duration_ms,partial,whitelisted,inbound_threshold,threshold_reached,would_block,effective_mode,path,request_id,matches,detection_paranoia,detection_score,level_scores,crs_version,coraza_version,profile_id,profile_name,policy_revision,reason,interrupt_rule_id,response_state,outbound_score,outbound_threshold) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",e.Time.UnixMilli(),e.ServiceID,e.Service,e.Domain,e.Port,e.ClientIP,e.Method,string(ids),e.Category,action,e.Score,e.Paranoia,e.DurationMS,e.Partial,white,e.Threshold,e.ThresholdReached,e.WouldBlock,e.EffectiveMode,e.Path,e.RequestID,string(matches),e.DetectionParanoia,e.DetectionScore,string(levels),e.CRSVersion,e.CorazaVersion,e.ProfileID,e.ProfileName,e.PolicyRevision,e.Reason,e.InterruptRuleID,e.ResponseState,e.OutboundScore,e.OutboundThreshold);err!=nil{return err}
 }
 if _,err=tx.ExecContext(ctx,"DELETE FROM waf_events WHERE id <= (SELECT id FROM waf_events ORDER BY id DESC LIMIT 1 OFFSET ?)",maxRows);err!=nil{return err}
 return tx.Commit()
}
func(s *Store) Run(ctx context.Context){
 tick:=time.NewTicker(time.Second);defer tick.Stop()
 prune:=time.NewTicker(time.Hour);defer prune.Stop()
 _=s.prune(ctx)
 batch:=make([]Event,0,128)
 flush:=func(ctx context.Context){if err:=s.flush(ctx,batch);err!=nil{s.dropped.Add(uint64(len(batch)))};clear(batch);batch=batch[:0]}
 for{
  select{
  case <-ctx.Done():
   final,cancel:=context.WithTimeout(context.Background(),2*time.Second)
   for i:=0;i<queueSize;i++{select{case e:=<-s.queue:batch=append(batch,e);default:i=queueSize}}
   flush(final);cancel();return
  case e:=<-s.queue:batch=append(batch,e);if len(batch)>=128{flush(ctx)}
  case <-tick.C:flush(ctx)
  case <-prune.C:_=s.prune(ctx)
  }
 }
}
// Clear serializes with the writer and discards events queued before the clear.
func(s *Store) Clear(ctx context.Context)(int64,error){
 s.writeMu.Lock();defer s.writeMu.Unlock()
 cutoff:=s.sequence.Load()
 res,err:=s.db.ExecContext(ctx,"DELETE FROM waf_events");if err!=nil{return 0,err}
 s.clearedThrough=cutoff
 return res.RowsAffected()
}

// Review is a human label only. It never changes request processing or bans.
func(s *Store) SetReview(ctx context.Context,id int64,review string)(bool,error){
 if id<=0||(review!=""&&review!="false_positive"&&review!="confirmed_attack"){return false,fmt.Errorf("invalid review")}
 res,err:=s.db.ExecContext(ctx,"UPDATE waf_events SET review=? WHERE id=?",review,id);if err!=nil{return false,err};n,err:=res.RowsAffected();return n>0,err
}
type Filter struct{
 EventID int64
 RequestID string
 From,To,Snapshot time.Time
 Keyword,Service,IP,Action,Review string
 ServiceID int64
 GroupID int64
 RuleID int
 Offset,Limit int
}
func(s *Store) Count(ctx context.Context)(int,error){
 var count int
 err:=s.db.QueryRowContext(ctx,"SELECT COUNT(*) FROM waf_events WHERE at_ms>=?",s.cutoff(ctx)).Scan(&count)
 return count,err
}
func(s *Store) filterWhere(ctx context.Context,f Filter)(string,[]any,error){
 if f.Action!=""&&f.Action!="detect"&&f.Action!="block"&&f.Action!="whitelist"{return "",nil,fmt.Errorf("invalid action")}
 clauses:=[]string{"at_ms>=?"};args:=[]any{s.cutoff(ctx)}
 add:=func(clause string,value any){clauses=append(clauses,clause);args=append(args,value)}
 if !f.From.IsZero(){add("at_ms>=?",f.From.UnixMilli())}
 if !f.To.IsZero(){add("at_ms<=?",f.To.UnixMilli())}
 if !f.Snapshot.IsZero(){add("at_ms<=?",f.Snapshot.UnixMilli())}
 if f.IP!=""{add("client_ip=?",f.IP)}
 if f.Action=="whitelist"{clauses=append(clauses,"whitelisted=1")}else if f.Action!=""{add("action=?",f.Action);clauses=append(clauses,"whitelisted=0")}
 if f.Review=="unreviewed"{add("review=?","")}else if f.Review!=""{if f.Review!="false_positive"&&f.Review!="confirmed_attack"{return "",nil,fmt.Errorf("invalid review")};add("review=?",f.Review)}
 if f.ServiceID>0{add("service_id=?",f.ServiceID)}
 if f.EventID>0{add("id=?",f.EventID)}
 if f.RequestID!=""{add("request_id=?",f.RequestID)}
 if f.GroupID>0{add("(service_id,domain,port,method,path,rule_ids,matches,action,whitelisted,policy_revision,COALESCE(would_block,-1))=(SELECT service_id,domain,port,method,path,rule_ids,matches,action,whitelisted,policy_revision,COALESCE(would_block,-1) FROM waf_events WHERE id=? AND service_id>0)",f.GroupID)}
 if f.RuleID>0{add("EXISTS (SELECT 1 FROM json_each(rule_ids) WHERE value=?)",f.RuleID)}
 if f.Service!=""{add("instr(lower(service || ' ' || domain),lower(?))>0",f.Service)}
 if f.Keyword!=""{add("instr(lower(service || ' ' || domain || ' ' || client_ip || ' ' || rule_ids || ' ' || category || ' ' || method || ' ' || path),lower(?))>0",f.Keyword)}
 return strings.Join(clauses," AND "),args,nil
}
func(s *Store) CountFiltered(ctx context.Context,f Filter)(int,error){
 where,args,err:=s.filterWhere(ctx,f);if err!=nil{return 0,err}
 var total int
 err=s.db.QueryRowContext(ctx,"SELECT COUNT(*) FROM waf_events WHERE "+where,args...).Scan(&total)
 return total,err
}
func(s *Store) Query(ctx context.Context,f Filter)([]Event,bool,error){
 if f.Offset<0||f.Limit<1||f.Limit>10000{return nil,false,fmt.Errorf("invalid pagination")}
 if f.Action!=""&&f.Action!="detect"&&f.Action!="block"&&f.Action!="whitelist"{return nil,false,fmt.Errorf("invalid action")}
 where,args,err:=s.filterWhere(ctx,f);if err!=nil{return nil,false,err}
 args=append(args,f.Limit+1,f.Offset)
 rows,err:=s.db.QueryContext(ctx,"SELECT id,at_ms,service_id,service,domain,port,client_ip,method,rule_ids,category,CASE WHEN whitelisted=1 THEN 'whitelist' ELSE action END,score,paranoia,duration_ms,partial,inbound_threshold,threshold_reached,would_block,effective_mode,path,request_id,matches,detection_paranoia,detection_score,level_scores,review,crs_version,coraza_version,profile_id,profile_name,policy_revision,reason,interrupt_rule_id,response_state,outbound_score,outbound_threshold FROM waf_events WHERE "+where+" ORDER BY at_ms DESC,id DESC LIMIT ? OFFSET ?",args...)
 if err!=nil{return nil,false,err};defer rows.Close()
 out:=make([]Event,0,f.Limit)
 for rows.Next(){
  var e Event;var ms int64;var ids,matches,levels string;var reached,would sql.NullBool;var detection,outboundScore,outboundThreshold sql.NullInt64
  if err=rows.Scan(&e.ID,&ms,&e.ServiceID,&e.Service,&e.Domain,&e.Port,&e.ClientIP,&e.Method,&ids,&e.Category,&e.Action,&e.Score,&e.Paranoia,&e.DurationMS,&e.Partial,&e.Threshold,&reached,&would,&e.EffectiveMode,&e.Path,&e.RequestID,&matches,&e.DetectionParanoia,&detection,&levels,&e.Review,&e.CRSVersion,&e.CorazaVersion,&e.ProfileID,&e.ProfileName,&e.PolicyRevision,&e.Reason,&e.InterruptRuleID,&e.ResponseState,&outboundScore,&outboundThreshold);err!=nil{return nil,false,err}
  e.Time=time.UnixMilli(ms).UTC();if err=json.Unmarshal([]byte(ids),&e.RuleIDs);err!=nil{return nil,false,err}
  if reached.Valid{e.ThresholdReached=&reached.Bool};if would.Valid{e.WouldBlock=&would.Bool}
  if err=json.Unmarshal([]byte(matches),&e.Matches);err!=nil{return nil,false,err}
  if detection.Valid{n:=int(detection.Int64);e.DetectionScore=&n};if outboundScore.Valid{n:=int(outboundScore.Int64);e.OutboundScore=&n};if outboundThreshold.Valid{n:=int(outboundThreshold.Int64);e.OutboundThreshold=&n}
  if err=json.Unmarshal([]byte(levels),&e.LevelScores);err!=nil{return nil,false,err}
  if len(out)==f.Limit{return out,true,nil};out=append(out,e)
 }
 return out,false,rows.Err()
}

// Summary24h counts request events, not individual rule hits. Preview traffic
// is separate and never contributes to the production attack distribution.
type CategoryCount struct{
 Category string `json:"category"`
 Count int `json:"count"`
}
type TrendBucket struct {From time.Time `json:"from"`; Detect int `json:"detect"`; Block int `json:"block"`; Whitelist int `json:"whitelist"`}
type Summary struct{
 From time.Time `json:"from"`
 To time.Time `json:"to"`
 Detect int `json:"detect"`
 Block int `json:"block"`
 Whitelist int `json:"whitelist"`
 Preview int `json:"preview"`
 Inspected int `json:"inspected"`
 InspectedHits int `json:"inspected_hits"`
 ThresholdHits int `json:"threshold_hits"`
 WouldBlockHits int `json:"would_block_hits"`
 ScoreKnown int `json:"score_known"`
 Categories []CategoryCount `json:"categories"`
 Trend []TrendBucket `json:"trend"`
 Dropped uint64 `json:"dropped"`
}
func(s *Store) Summary24h(ctx context.Context)(Summary,error){return s.Summary24hForService(ctx,0)}
func(s *Store) Summary24hForService(ctx context.Context,serviceID int64)(Summary,error){
 now:=time.Now().UTC()
 from:=now.Add(-24*time.Hour)
 if c:=time.UnixMilli(s.cutoff(ctx));c.After(from){from=c}
 result:=Summary{From:from,To:now,Categories:[]CategoryCount{},Trend:[]TrendBucket{},Dropped:s.Dropped()}
 const step=4*time.Hour
 for at:=from;at.Before(now);at=at.Add(step){result.Trend=append(result.Trend,TrendBucket{From:at})}
 query:=`SELECT service_id=0,CASE WHEN whitelisted=1 THEN 'whitelist' ELSE action END,category,CAST((at_ms-?)/14400000 AS INTEGER),COUNT(*) FROM waf_events WHERE at_ms>=? AND at_ms<=? AND (EXISTS (SELECT 1 FROM json_each(rule_ids) WHERE value NOT BETWEEN 900000 AND 901999) OR (partial=1 AND would_block=1 AND json_array_length(rule_ids)=0))`
 args:=[]any{from.UnixMilli(),from.UnixMilli(),now.UnixMilli()}
 if serviceID>0{query+=" AND service_id=?";args=append(args,serviceID)}
 rows,err:=s.db.QueryContext(ctx,query+" GROUP BY 1,2,3,4",args...)
 if err!=nil{return result,err};defer rows.Close()
 categories:=map[string]int{}
 for rows.Next(){
  var preview bool;var action,category string;var bucket,n int
  if err=rows.Scan(&preview,&action,&category,&bucket,&n);err!=nil{return result,err}
  if preview{result.Preview+=n;continue}
  if bucket>=len(result.Trend){bucket=len(result.Trend)-1}
  if action=="whitelist"{result.Whitelist+=n;if bucket>=0{result.Trend[bucket].Whitelist+=n};continue}
  if action=="block"{result.Block+=n;if bucket>=0{result.Trend[bucket].Block+=n}}else{result.Detect+=n;if bucket>=0{result.Trend[bucket].Detect+=n}}
  categories[category]+=n
 }
 if err=rows.Err();err!=nil{return result,err}
 // Fixed category order avoids random visual jumps on refresh.
 for _,k:=range Categories{
  if n:=categories[k];n>0{result.Categories=append(result.Categories,CategoryCount{k,n})}
 }
 // The denominator and numerator come from the same completed native access
 // records, not from the independently retained/dropped WAF event queue.
 totals:="SELECT COUNT(*),COALESCE(SUM(waf_hit),0),COALESCE(SUM(waf_threshold_hit),0),COALESCE(SUM(waf_would_block),0),COALESCE(SUM(waf_score_known),0) FROM access_events WHERE waf_inspected=1 AND ts>=? AND ts<=?"
 totalArgs:=[]any{from.Format(time.RFC3339),now.Format(time.RFC3339)}
 if serviceID>0{totals+=" AND waf_service_id=?";totalArgs=append(totalArgs,serviceID)}
 if err=rows.Close();err!=nil{return result,err}
 if err=s.db.QueryRowContext(ctx,totals,totalArgs...).Scan(&result.Inspected,&result.InspectedHits,&result.ThresholdHits,&result.WouldBlockHits,&result.ScoreKnown);err!=nil{return result,err}
 return result,nil
}

// Apply the current retention policy on demand as well as on the scheduled tick.
func(s *Store) MaintainRetention(ctx context.Context)error{s.writeMu.Lock();defer s.writeMu.Unlock();return s.prune(ctx)}
