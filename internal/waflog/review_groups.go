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
 Groups []ReviewGroup `json:"groups"`
 HasMore bool `json:"has_more"`
}
func(s *Store) ReviewGroups24h(ctx context.Context)(ReviewGroups,error){
 now:=time.Now().UTC()
 from:=now.Add(-24*time.Hour)
 if cutoff:=time.UnixMilli(s.cutoff(ctx));cutoff.After(from){from=cutoff}
 out:=ReviewGroups{From:from,To:now,Groups:[]ReviewGroup{}}
 const limit=30
 // Bound output and time on this on-demand query. Do not merge distinct
 // actions or policy revisions.
 rows,err:=s.db.QueryContext(ctx,`SELECT MAX(id),service_id,MAX(service),domain,port,method,path,rule_ids,matches,CASE WHEN whitelisted=1 THEN 'whitelist' ELSE action END,policy_revision,COUNT(*),COUNT(DISTINCT NULLIF(client_ip,'')),MIN(at_ms),MAX(at_ms),SUM(CASE WHEN review='' THEN 1 ELSE 0 END),SUM(CASE WHEN review='false_positive' THEN 1 ELSE 0 END),SUM(CASE WHEN review='confirmed_attack' THEN 1 ELSE 0 END),SUM(CASE WHEN would_block=1 THEN 1 ELSE 0 END) FROM waf_events WHERE at_ms>=? AND at_ms<=? AND service_id>0 GROUP BY service_id,domain,port,method,path,rule_ids,matches,action,whitelisted,policy_revision,COALESCE(would_block,-1) ORDER BY COUNT(*) DESC,MAX(id) DESC LIMIT ?`,from.UnixMilli(),now.UnixMilli(),limit+1)
 if err!=nil{return out,err}
 defer rows.Close()
 for rows.Next(){
  if len(out.Groups)==limit{out.HasMore=true;break}
  var g ReviewGroup
  var ids,matches string
  if err=rows.Scan(&g.SampleID,&g.ServiceID,&g.Service,&g.Domain,&g.Port,&g.Method,&g.Path,&ids,&matches,&g.Action,&g.PolicyRevision,&g.Count,&g.SourceIPs,&g.FirstAtMS,&g.LastAtMS,&g.Unreviewed,&g.FalsePositive,&g.ConfirmedAttack,&g.WouldBlock);err!=nil{return out,err}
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
