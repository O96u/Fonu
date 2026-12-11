package api

import (
 "context"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
 "time"
 "github.com/fonu/fonu/internal/awareness"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/waflog"
 "github.com/fonu/fonu/internal/settings"
)

var historySources=[]string{"waf","access","system","frp"}
type logCount struct {
 Count int `json:"count"`
 Error string `json:"error,omitempty"`
 CountedAt string `json:"counted_at,omitempty"`
}
type historySummary struct {Sources map[string]logCount `json:"sources"`; UpdatedAt time.Time `json:"updated_at"`}
type historyPage struct {Rows []any `json:"rows"`; HasMore bool `json:"has_more"`; Offset int `json:"offset"`; Limit int `json:"limit"`; Total *int `json:"total,omitempty"`}
type historyRecord struct {value any; at time.Time; level,search,service,ip,kind string;status int}
var historyLineTime=regexp.MustCompile(`^(\d{4}[-/]\d{2}[-/]\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?)\s+\[([^\]]+)\]`)
func (h *LogsHandler) historyPath(source string)string{
 switch source{case "system":return filepath.Join(h.cfg.LogsDir(),"app.log");case "access":return filepath.Join(h.cfg.LogsDir(),"access.log");case "frp":return h.cfg.FrpLogPath()};return ""
}
func historyTime(s string)time.Time{
 if t,e:=time.Parse(time.RFC3339Nano,s);e==nil{return t}
 s=strings.ReplaceAll(s,"/","-")
 if t,e:=time.ParseInLocation("2006-01-02 15:04:05",s,time.Local);e==nil{return t}
 return time.Time{}
}
func historyLevel(s string)string{
 switch strings.ToUpper(s){case "E","ERROR","EMERG","ALERT","CRIT":return "ERROR";case "W","WARN","WARNING":return "WARN";case "I","INFO","NOTICE":return "INFO";case "D","DEBUG":return "DEBUG"};return "UNKNOWN"
}
func parseHistoryRecord(source,line string,bindings proxy.BindingIndex) (historyRecord,bool){
 switch source{
 case "access":
  e,ok:=logstore.ParseAccess(line);if !ok{return historyRecord{},false}
  service:=proxy.ResolveServiceLabel(e.Domain,e.ServerPort,e.Upstream,bindings)
  kind,reason:=awareness.ClassifyAccess(e)
  row:=awareness.EnrichedAccessLog{AccessEntry:e,Service:service,AwarenessKind:string(kind)}
  if kind!=awareness.KindAccess{row.BlockReason=reason}
  diagnostic:="";if e.Gateway!=nil{diagnostic=e.Gateway.Failure+" "+e.Gateway.Resource+" "+e.Gateway.RequestID}
  return historyRecord{value:row,at:historyTime(e.Time),search:strings.Join([]string{service,e.Domain,e.Path,e.ClientIP,e.Method,e.Upstream,e.UserAgent,reason,diagnostic,strconv.Itoa(e.Status)}," "),service:service+" "+e.Domain,ip:e.ClientIP,kind:string(kind),status:e.Status},true
 case "system":
  e,ok:=logstore.ParseHistorySystem(line);if !ok{return historyRecord{},false}
  return historyRecord{value:e,at:historyTime(e.Time),level:historyLevel(e.Level),search:e.Module+" "+e.Message,service:e.Module},true
 default:
  r:=historyRecord{value:line,search:line,service:line,level:"UNKNOWN"}
  if m:=historyLineTime.FindStringSubmatch(line);len(m)==3{r.at=historyTime(m[1]);r.level=historyLevel(m[2])}
  return r,true
 }
}
func (h *LogsHandler) acquireHistory(ctx context.Context)bool{
 select{case h.historyGate<-struct{}{}:return true;case <-ctx.Done():return false}
}
// A partial refresh must not erase a previously successful count. Each
// source gets its own bounded budget; a timed-out file scan or SQL query
// cannot consume the next source's budget.
func collectLogCounts(ctx context.Context,previous historySummary,budget time.Duration,count func(context.Context,string)(int,error)) historySummary {
 result:=historySummary{Sources:make(map[string]logCount,len(historySources))}
 for _,source:=range historySources{
  sourceCtx,cancel:=context.WithTimeout(ctx,budget)
  n,err:=count(sourceCtx,source)
  if err==nil{err=sourceCtx.Err()}
  cancel()
  if err==nil{
   result.Sources[source]=logCount{Count:n,CountedAt:time.Now().UTC().Format(time.RFC3339Nano)}
   continue
  }
  last:=previous.Sources[source]
  last.Error="统计失败，请刷新重试"
  if errors.Is(err,context.DeadlineExceeded){last.Error="统计超时，请刷新重试"}
  if last.CountedAt==""{last.Count=0}
  result.Sources[source]=last
 }
 result.UpdatedAt=time.Now()
 return result
}
func logSummaryFresh(s historySummary)bool{
 if s.UpdatedAt.IsZero(){return false}
 ttl:=30*time.Second
 for _,c:=range s.Sources{if c.Error!=""{ttl=5*time.Second;break}}
 return time.Since(s.UpdatedAt)<ttl
}
func (h *LogsHandler) retentionCutoff(ctx context.Context)time.Time{
 if h.settings==nil{return time.Time{}}
 days,err:=h.settings.GetInt(ctx,settings.KeyLogRetentionDays);if err!=nil||days<1||days>365{days=30}
 return time.Now().UTC().AddDate(0,0,-days)
}
func (h *LogsHandler) invalidateLogSummary(){h.historyMu.Lock();h.historySummary=historySummary{};h.historySummaryRevision++;h.historyMu.Unlock()}
func (h *LogsHandler) countLogSource(ctx context.Context,source string)(int,error){
 if source=="waf"{
  if h.waf==nil{return 0,errors.New("WAF store unavailable")}
  return h.waf.Count(ctx)
 }
 cutoff:=h.retentionCutoff(ctx)
 count:=0
 if source=="access"&&h.ingest!=nil{
  var err error
  count,err=h.ingest.CountRetainedAccessEvents(ctx,cutoff)
  if err!=nil{return 0,err}
 }
 err:=logstore.VisitHistory(ctx,h.historyPath(source),func(line string)bool{
  if !logstore.RetainedLine(source,line,cutoff){return true};if source=="access"{if _,ok:=logstore.ParseAccess(line);ok{count++}}else if source=="system"{if _,ok:=logstore.ParseHistorySystem(line);ok{count++}}else{count++};return true
 })
 return count,err
}
func (h *LogsHandler) Summary(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 force:=r.URL.Query().Get("force")=="1"
 h.historyMu.Lock();cached:=h.historySummary;h.historyMu.Unlock()
 if !force&&logSummaryFresh(cached){writeJSON(w,http.StatusOK,cached);return}
 // Serialize count refreshes across tabs; do not compete indefinitely with
 // the existing bounded history queries. Four 5s source budgets plus up
 // to 3s admission remain inside the frontend's 30s request deadline.
 gateCtx,cancelGate:=context.WithTimeout(r.Context(),3*time.Second)
 defer cancelGate()
 select{case h.summaryGate<-struct{}{}:case <-gateCtx.Done():writeError(r,w,http.StatusServiceUnavailable,"日志统计繁忙，请重试");return}
 defer func(){<-h.summaryGate}()
 h.historyMu.Lock();cached=h.historySummary;revision:=h.historySummaryRevision;h.historyMu.Unlock()
 if !force&&logSummaryFresh(cached){writeJSON(w,http.StatusOK,cached);return}
 if !h.acquireHistory(gateCtx){writeError(r,w,http.StatusServiceUnavailable,"日志统计繁忙，请重试");return}
 defer func(){<-h.historyGate}()
 cancelGate()
 result:=collectLogCounts(r.Context(),cached,5*time.Second,h.countLogSource)
 if r.Context().Err()==nil{
  h.historyMu.Lock()
  if h.historySummaryRevision==revision{h.historySummary=result}
  h.historyMu.Unlock()
 }
 writeJSON(w,http.StatusOK,result)
}
func (h *LogsHandler) ClearWAF(w http.ResponseWriter,r *http.Request){
 if h.waf==nil{writeError(r,w,http.StatusServiceUnavailable,"WAF 日志存储未初始化");return}
 n,err:=h.waf.Clear(r.Context());if err!=nil{writeError(r,w,http.StatusInternalServerError,"清空 WAF 日志失败");return}
 h.invalidateLogSummary()
 writeJSON(w,http.StatusOK,map[string]int64{"deleted":n})
}
func (h *LogsHandler) ReviewWAF(w http.ResponseWriter,r *http.Request){
 if h.waf==nil{writeError(r,w,http.StatusServiceUnavailable,"WAF 日志存储未初始化");return}
 var req struct{ID int64 `json:"id"`;Review string `json:"review"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1024)).Decode(&req);err!=nil||req.ID<=0||(req.Review!=""&&req.Review!="false_positive"&&req.Review!="confirmed_attack"){writeError(r,w,http.StatusBadRequest,"无效审核状态");return}
 found,err:=h.waf.SetReview(r.Context(),req.ID,req.Review);if err!=nil{writeError(r,w,http.StatusInternalServerError,"更新审核状态失败");return};if !found{writeError(r,w,http.StatusNotFound,"事件不存在");return}
 writeJSON(w,http.StatusOK,map[string]string{"review":req.Review})
}
func (h *LogsHandler) History(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 q:=r.URL.Query();source:=q.Get("source");path:=h.historyPath(source)
 if path==""&&source!="waf"{writeError(r,w,http.StatusBadRequest,"未知日志类型");return}
 offset,limit:=queryInt(r,"offset",0),queryInt(r,"limit",20)
 countTotal:=q.Get("count")== "1" && q.Get("export")!="1"
 maxLimit:=100
 if q.Get("export")=="1"{maxLimit=10000}
 if offset<0||limit<1||limit>maxLimit{writeError(r,w,http.StatusBadRequest,"分页参数无效");return}
 if q.Get("export")=="1"&&offset!=0{writeError(r,w,http.StatusBadRequest,"导出偏移无效");return}
 parseBound:=func(key string)(time.Time,error){if q.Get(key)==""{return time.Time{},nil};return time.Parse(time.RFC3339Nano,q.Get(key))}
 from,e1:=parseBound("from");to,e2:=parseBound("to");snapshot,e3:=parseBound("snapshot")
 if e1!=nil||e2!=nil||e3!=nil||(!from.IsZero()&&!to.IsZero()&&from.After(to)){writeError(r,w,http.StatusBadRequest,"时间范围无效");return}
 kw,level,svc,ip,kind:=strings.ToLower(strings.TrimSpace(q.Get("keyword"))),strings.ToUpper(q.Get("level")),strings.ToLower(strings.TrimSpace(q.Get("service"))),strings.TrimSpace(q.Get("ip")),q.Get("kind")
 status:=queryInt(r,"status",0)
 if len(kw)>512||len(svc)>256||len(ip)>128{writeError(r,w,http.StatusBadRequest,"筛选条件过长");return}
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 if !h.acquireHistory(ctx){writeError(r,w,http.StatusServiceUnavailable,"日志查询繁忙，请重试");return};defer func(){<-h.historyGate}()
 if source=="waf"{
  if h.waf==nil{writeError(r,w,http.StatusServiceUnavailable,"WAF 日志存储未初始化");return}
  if kind!=""&&kind!="block"&&kind!="detect"&&kind!="whitelist"{writeError(r,w,http.StatusBadRequest,"无效 WAF 事件类型");return}
  var serviceID int64
  if raw:=q.Get("service_id");raw!=""{var e error;serviceID,e=strconv.ParseInt(raw,10,64);if e!=nil||serviceID<1{writeError(r,w,http.StatusBadRequest,"无效服务 ID");return}}
  ruleID:=0
  if raw:=q.Get("rule_id");raw!=""{var e error;ruleID,e=strconv.Atoi(raw);if e!=nil||ruleID<1{writeError(r,w,http.StatusBadRequest,"无效规则 ID");return}}
  review:=q.Get("review");if review!=""&&review!="unreviewed"&&review!="false_positive"&&review!="confirmed_attack"{writeError(r,w,http.StatusBadRequest,"无效审核状态");return}
  var groupID int64
  if raw:=q.Get("group_id");raw!=""{var e error;groupID,e=strconv.ParseInt(raw,10,64);if e!=nil||groupID<1{writeError(r,w,http.StatusBadRequest,"无效事件组");return}}
  filter:=waflog.Filter{GroupID:groupID,Review:review,RuleID:ruleID,ServiceID:serviceID,From:from,To:to,Snapshot:snapshot,Keyword:kw,Service:svc,IP:ip,Action:kind,Offset:offset,Limit:limit}
  rows,more,err:=h.waf.Query(ctx,filter)
  if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取 WAF 日志失败");return}
  result:=historyPage{Rows:make([]any,0,len(rows)),HasMore:more,Offset:offset,Limit:limit}
  if countTotal{total,err:=h.waf.CountFiltered(ctx,filter);if err!=nil{writeError(r,w,http.StatusInternalServerError,"统计 WAF 日志失败，请重试");return};result.Total=&total}
  cache:=map[string]string{}
  for _,row:=range rows{if h.geo!=nil&&q.Get("export")!="1"{row.Geo=h.geo.LookupCached(row.ClientIP,cache)};result.Rows=append(result.Rows,row)}
  writeJSON(w,http.StatusOK,result);return
 }
 requestID:=q.Get("request_id")
 if requestID!=""{raw,e:=hex.DecodeString(requestID);if e!=nil||len(raw)!=16||source!="access"||h.ingest==nil{writeError(r,w,http.StatusBadRequest,"无效关联请求 ID");return}}
 cutoff:=h.retentionCutoff(ctx)
 var bindings proxy.BindingIndex
 if source=="access"&&h.proxySvc!=nil{if rules,err:=h.proxySvc.List(ctx);err==nil{bindings=proxy.BuildBindingIndex(rules)}}
 result:=historyPage{Rows:make([]any,0,limit),Offset:offset,Limit:limit}
 matched:=0
 resultBytes:=0
 oversized:=false
 visit:=func(line string)bool{
  if !logstore.RetainedLine(source,line,cutoff){return true}
  row,ok:=parseHistoryRecord(source,line,bindings);if !ok{return true}
  if !snapshot.IsZero()&&!row.at.IsZero()&&row.at.After(snapshot){return true}
  if (!from.IsZero()||!to.IsZero())&&row.at.IsZero(){return true}
  if (!from.IsZero()&&row.at.Before(from))||(!to.IsZero()&&row.at.After(to)){return true}
  if kw!=""&&!strings.Contains(strings.ToLower(row.search),kw){return true}
  if level!=""&&row.level!=level{return true}
  if svc!=""&&!strings.Contains(strings.ToLower(row.service),svc){return true}
  if ip!=""&&!strings.EqualFold(ip,row.ip){return true}
  if status!=0&&row.status!=status{return true}
  if kind!=""&&!awareness.MatchKindFilter(awareness.EventKind(row.kind),kind){return true}
  matched++
  if matched<=offset{return true}
  if len(result.Rows)>=limit{result.HasMore=true;return countTotal}
  resultBytes+=len(line)
  if resultBytes>16*1024*1024{oversized=true;return false}
  result.Rows=append(result.Rows,row.value);return true
 }
 var err error
 if source=="access"&&h.ingest!=nil{
  rawFrom:=from;if rawFrom.Before(cutoff){rawFrom=cutoff}
  err=h.ingest.VisitAccessHistory(ctx,ingest.AccessQuery{From:rawFrom,To:to,Snapshot:snapshot,IP:ip,Status:status,RequestID:requestID},visit)
 }else{err=logstore.VisitHistory(ctx,path,visit)}
 if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取历史日志失败或超时，请缩小范围后重试");return}
 if oversized{writeError(r,w,http.StatusRequestEntityTooLarge,"日志结果过大，请缩小时间范围或减少每页条数");return}
 if countTotal{result.Total=&matched}
 if source=="access"&&h.geo!=nil&&q.Get("export")!="1"{
  cache:=map[string]string{}
  for i,item:=range result.Rows{if row,ok:=item.(awareness.EnrichedAccessLog);ok{row.Geo=h.geo.LookupCached(row.ClientIP,cache);result.Rows[i]=row}}
 }
 writeJSON(w,http.StatusOK,result)
}
