package waflog

import (
 "context"
 "encoding/json"
 "fmt"
 "time"
)

// Groups use only already-redacted event metadata, never the request payload.
// A group is a review aid, not evidence that its members are all benign.
type ReviewGroup struct {
 SampleRequestID string `json:"sample_request_id,omitempty"`
 SampleID int64 `json:"sample_id"`
 ServiceID int64 `json:"service_id"`
 Service string `json:"service"`
 Domain string `json:"domain"`
 Port int `json:"port"`
 Method string `json:"method"`
 Path string `json:"path"`
 RuleIDs []int `json:"rule_ids"`
 Matches []Match `json:"matches"`
 Action string `json:"action"`
 PolicyRevision string `json:"policy_revision"`
 Count int `json:"count"`
 SourceIPs int `json:"source_ips"`
 FirstAtMS int64 `json:"first_at_ms"`
 LastAtMS int64 `json:"last_at_ms"`
 Unreviewed int `json:"unreviewed"`
 FalsePositive int `json:"false_positive"`
 ConfirmedAttack int `json:"confirmed_attack"`
 WouldBlock int `json:"would_block"`
}
type ReviewGroups struct {
 From time.Time `json:"from"`
 To time.Time `json:"to"`
 RuleCounts map[int]int `json:"rule_counts"`
 Total int `json:"total"`
 Predicted int `json:"predicted"`
 Unknown int `json:"unknown"`
 Pending int `json:"pending"`
 Groups []ReviewGroup `json:"groups"`
 HasMore bool `json:"has_more"`
}
func(s *Store) ReviewGroups24h(ctx context.Context)(ReviewGroups,error){
 return s.reviewWindow(ctx,true,0)
}
// ReviewTotals24h skips the expensive per-group distinct IP and target aggregation.
func(s *Store) ReviewTotals24h(ctx context.Context)(ReviewGroups,error){
 return s.reviewWindow(ctx,false,0)
}
func(s *Store) ServiceReviewGroups(ctx context.Context,id int64)(ReviewGroups,error){return s.reviewWindow(ctx,true,id)}
func(s *Store) reviewWindow(ctx context.Context,details bool,id int64)(ReviewGroups,error){
 now:=time.Now().UTC()
 from:=now.Add(-24*time.Hour)
 if cutoff:=time.UnixMilli(s.cutoff(ctx));cutoff.After(from){from=cutoff}
 out:=ReviewGroups{From:from,To:now,Groups:[]ReviewGroup{}}
 tx,err:=s.db.BeginTx(ctx,nil)
 if err!=nil{return out,err}
 defer tx.Rollback()
 args:=[]any{from.UnixMilli(),now.UnixMilli()}
 window:=" FROM waf_events WHERE at_ms>=? AND at_ms<=? AND service_id>0"
 if id>0{window+=" AND service_id=?";args=append(args,id)}
 // Aggregate before expanding rule arrays. Record deduplicates IDs per event.
 counts,err:=tx.QueryContext(ctx,`SELECT rule_ids,COUNT(*),
 COUNT(CASE WHEN whitelisted=0 AND action!='whitelist' AND would_block=1 THEN 1 END),
 COUNT(CASE WHEN whitelisted=0 AND action!='whitelist' AND would_block IS NULL THEN 1 END),
 COUNT(CASE WHEN whitelisted=0 AND action!='whitelist' AND would_block=1 AND review='' THEN 1 END)`+window+" GROUP BY rule_ids",args...)
 if err!=nil{return out,err}
 defer counts.Close()
 out.RuleCounts=make(map[int]int)
 for counts.Next(){
  var raw string
  var n,predicted,unknown,pending int
  if err=counts.Scan(&raw,&n,&predicted,&unknown,&pending);err!=nil{return out,err}
  var ids []int
  if err=json.Unmarshal([]byte(raw),&ids);err!=nil{return out,err}
  out.Total+=n;out.Predicted+=predicted;out.Unknown+=unknown;out.Pending+=pending
  for _,id:=range ids{if id!=949110&&id!=949111{out.RuleCounts[id]+=n}}
 }
 if err=counts.Err();err!=nil{return out,err}
 if !details{return out,nil}
 const limit=30
 // Bound output and time on this on-demand query. Do not merge distinct
 // actions or policy revisions.
 rows,err:=tx.QueryContext(ctx,`SELECT (SELECT request_id FROM waf_events WHERE id=g.sample),g.* FROM (SELECT MAX(id) AS sample,service_id,MAX(service),domain,port,method,path,rule_ids,matches,CASE WHEN whitelisted=1 THEN 'whitelist' ELSE action END,policy_revision,COUNT(*),COUNT(DISTINCT NULLIF(client_ip,'')),MIN(at_ms),MAX(at_ms),SUM(CASE WHEN review='' THEN 1 ELSE 0 END),SUM(CASE WHEN review='false_positive' THEN 1 ELSE 0 END),SUM(CASE WHEN review='confirmed_attack' THEN 1 ELSE 0 END),SUM(CASE WHEN whitelisted=0 AND action!='whitelist' AND would_block=1 THEN 1 ELSE 0 END)`+window+` GROUP BY service_id,domain,port,method,path,rule_ids,matches,action,whitelisted,policy_revision,coraza_version,crs_version,COALESCE(would_block,-1) ORDER BY COUNT(*) DESC,MAX(id) DESC LIMIT ?) g`,append(args,limit+1)...)
 if err!=nil{return out,err}
 defer rows.Close()
 for rows.Next(){
  if len(out.Groups)==limit{out.HasMore=true;break}
  var g ReviewGroup
  var ids,matches string
  if err=rows.Scan(&g.SampleRequestID,&g.SampleID,&g.ServiceID,&g.Service,&g.Domain,&g.Port,&g.Method,&g.Path,&ids,&matches,&g.Action,&g.PolicyRevision,&g.Count,&g.SourceIPs,&g.FirstAtMS,&g.LastAtMS,&g.Unreviewed,&g.FalsePositive,&g.ConfirmedAttack,&g.WouldBlock);err!=nil{return out,err}
  if err=json.Unmarshal([]byte(ids),&g.RuleIDs);err!=nil{return out,err}
  if err=json.Unmarshal([]byte(matches),&g.Matches);err!=nil{return out,err}
  out.Groups=append(out.Groups,g)
 }
 return out,rows.Err()
}

// SetReviews applies only explicitly selected event IDs, transactionally.
// It never creates exclusions, changes WAF decisions or alters bans.
func(s *Store) SetReviews(ctx context.Context,ids []int64,review string)(int,error){
 if len(ids)<1||len(ids)>100||(review!="false_positive"&&review!="confirmed_attack"&&review!=""){return 0,fmt.Errorf("invalid review")}
 seen:=map[int64]bool{}
 for _,id:=range ids{if id<=0||seen[id]{return 0,fmt.Errorf("invalid event IDs")};seen[id]=true}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return 0,err}
 defer tx.Rollback()
 for _,id:=range ids{
  result,err:=tx.ExecContext(ctx,"UPDATE waf_events SET review=? WHERE id=?",review,id)
  if err!=nil{return 0,err}
  n,err:=result.RowsAffected();if err!=nil{return 0,err};if n!=1{return 0,fmt.Errorf("event unavailable")}
 }
 if err=tx.Commit();err!=nil{return 0,err}
 return len(ids),nil
}
