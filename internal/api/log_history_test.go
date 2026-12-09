package api

import (
 "encoding/json"
 "context"
 "errors"
 "time"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "github.com/fonu/fonu/internal/config"
)

func TestHistorySummaryAndFilteredPages(t *testing.T){
 cfg:=config.Config{DataDir:t.TempDir()}
 if err:=os.MkdirAll(cfg.LogsDir(),0700);err!=nil{t.Fatal(err)}
 put:=func(name,content string){t.Helper();if err:=os.WriteFile(filepath.Join(cfg.LogsDir(),name),[]byte(content),0600);err!=nil{t.Fatal(err)}}
 put("access.log",strings.Join([]string{
 "2026-11-25T08:00:00Z example.com 443 GET /old 403 0.001 192.0.2.1 - 30 100 \"Browser\"",
 "2026-11-26T08:00:00Z example.com 443 GET /recent 200 0.001 192.0.2.1 - 30 100 \"Browser\"",
 "2026-11-26T09:00:00Z example.com 443 GET /new 403 0.001 192.0.2.1 - 30 100 \"Browser\"",
 "2026-11-26T10:00:00Z example.com 443 GET /different 403 0.001 192.0.2.2 - 30 100 \"Browser\"",
 },"\n")+"\n")
 put("access.log.1","2026-11-24T08:00:00Z example.com 443 GET /archive 403 0.001 192.0.2.1 - 30 100 \"Browser\"\n")
 put("app.log","{\"time\":\"2026-11-26T08:00:00Z\",\"level\":\"INFO\",\"module\":\"SYSTEM\",\"msg\":\"started\"}\n{\"time\":\"2026-11-26T08:00:00Z\",\"level\":\"INFO\",\"module\":\"HTTP\",\"msg\":\"noise\"}\n")
 put("error.log","2026/11/26 08:00:00 [error] upstream failed\n")
 put("frpc.log","2026-11-26 08:00:00 [I] login success\n")
 h:=NewLogsHandler(cfg,nil,nil)
 rec:=httptest.NewRecorder();h.Summary(rec,httptest.NewRequest(http.MethodGet,"/api/logs/summary",nil))
 var summary historySummary
 if rec.Code!=200||json.Unmarshal(rec.Body.Bytes(),&summary)!=nil{t.Fatalf("summary: %d %s",rec.Code,rec.Body.String())}
 if _,ok:=summary.Sources["nginx"];ok{t.Fatal("retired log source returned")}
 for source,want:=range map[string]int{"system":1,"access":5,"frp":1}{got:=summary.Sources[source];if got.Count!=want||got.Error!=""{t.Fatalf("%s: %+v",source,got)}}
 call:=func(query string) historyPage {t.Helper();w:=httptest.NewRecorder();h.History(w,httptest.NewRequest(http.MethodGet,"/api/logs/history?"+query,nil));var page historyPage;if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&page)!=nil{t.Fatalf("history: %d %s",w.Code,w.Body.String())};return page}
 filter:="source=access&ip=192.0.2.1&status=403&limit=1&count=1"
 first:=call(filter);second:=call(filter+"&offset=1");third:=call(filter+"&offset=2")
 for i,v:=range []struct{page historyPage;path string;more bool}{{first,"/new",true},{second,"/old",true},{third,"/archive",false}}{if v.page.Total==nil||*v.page.Total!=3||len(v.page.Rows)!=1||v.page.Rows[0].(map[string]any)["path"]!=v.path||v.page.HasMore!=v.more{t.Fatalf("page %d: %+v",i,v.page)}}
 empty:=call(filter+"&offset=3");if empty.Total==nil||*empty.Total!=3||len(empty.Rows)!=0||empty.HasMore{t.Fatalf("empty page: %+v",empty)}
 bounded:=call("source=access&from=2026-11-26T00:00:00Z&to=2026-11-26T09:30:00Z&status=403")
 if len(bounded.Rows)!=1||bounded.Rows[0].(map[string]any)["path"]!="/new"{t.Fatalf("date filter: %+v",bounded)}
 exported:=call("source=access&kind=intercept&export=1&limit=10000")
 if len(exported.Rows)!=4||exported.HasMore{t.Fatalf("export: %+v",exported)}
 w:=httptest.NewRecorder();h.History(w,httptest.NewRequest(http.MethodGet,"/api/logs/history?source=../../etc/passwd",nil));if w.Code!=400{t.Fatalf("invalid source accepted: %d",w.Code)}
}

func TestLogCountsIndependentTimeoutAndStaleValues(t *testing.T){
 old:=historySummary{Sources:map[string]logCount{"waf":{Count:149,CountedAt:"2026-12-09T00:00:00Z"},"access":{Count:72926,CountedAt:"2026-12-09T00:00:00Z"}}}
 got:=collectLogCounts(context.Background(),old,15*time.Millisecond,func(ctx context.Context,source string)(int,error){
  switch source{
  case "waf":<-ctx.Done();return 0,ctx.Err()
  case "access":return 42,errors.New("temporary SQL failure")
  case "system":if ctx.Err()!=nil{t.Fatal("source inherited another source's timeout")};return 17,nil
  default:return 0,nil
  }
 })
 if got.Sources["waf"].Count!=149||got.Sources["waf"].Error==""||got.Sources["waf"].CountedAt!=old.Sources["waf"].CountedAt{t.Fatalf("stale WAF: %+v",got)}
 if got.Sources["access"].Count!=72926||got.Sources["access"].Error==""{t.Fatalf("stale access: %+v",got)}
 if got.Sources["system"].Count!=17||got.Sources["system"].Error!=""||got.Sources["frp"].CountedAt==""{t.Fatalf("independent sources: %+v",got)}
 got.UpdatedAt=time.Now().Add(-6*time.Second)
 if logSummaryFresh(got){t.Fatal("partial failure must retry earlier")}
 recovered:=collectLogCounts(context.Background(),got,time.Second,func(context.Context,string)(int,error){return 0,nil})
 for k,v:=range recovered.Sources{if v.Count!=0||v.Error!=""||v.CountedAt==""{t.Fatalf("recovery %s: %+v",k,v)}}
 if !logSummaryFresh(recovered){t.Fatal("healthy result not cached")}
}
func TestLogCountsFirstFailureIsUnknown(t *testing.T){
 result:=collectLogCounts(context.Background(),historySummary{},time.Second,func(context.Context,string)(int,error){return 5,errors.New("unavailable")})
 for k,v:=range result.Sources{if v.Count!=0||v.Error==""||v.CountedAt!=""{t.Fatalf("unverified partial count %s: %+v",k,v)}}
}
