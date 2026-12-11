package api

import(
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/settings"
)

func TestRetentionHistoryCountAndClearSystem(t *testing.T){
 ctx:=context.Background();cfg:=config.Config{DataDir:t.TempDir()}
 conn,err:=db.Open(cfg.DBPath());if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 h:=NewLogsHandler(cfg,nil,nil);h.settings=settings.NewStore(conn)
 if err=h.settings.SetMany(ctx,map[string]string{settings.KeyLogRetentionDays:"30"});err!=nil{t.Fatal(err)}
 h.appWriter=logstore.NewAppLogWriter(cfg.LogsDir())
 for _,at:=range []time.Time{time.Now().AddDate(0,0,-35),time.Now().Add(-time.Hour)}{
  line,_:=json.Marshal(map[string]string{"time":at.UTC().Format(time.RFC3339),"level":"INFO","module":"SYSTEM","msg":"record"})
  if _,err=h.appWriter.Write(append(line,'\n'));err!=nil{t.Fatal(err)}
 }
 if count,err:=h.countLogSource(ctx,"system");err!=nil||count!=1{t.Fatalf("retained count=%d %v",count,err)}
 w:=httptest.NewRecorder();h.History(w,httptest.NewRequest(http.MethodGet,"/api/logs/history?source=system&count=1",nil))
 var page historyPage;if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&page)!=nil||page.Total==nil||*page.Total!=1{t.Fatalf("history %d %s",w.Code,w.Body.String())}
 req:=httptest.NewRequest(http.MethodDelete,"/api/logs/system?clear_stats=1",nil);req.SetPathValue("source","system")
 w=httptest.NewRecorder();h.ClearSource(w,req);if w.Code!=400{t.Fatalf("invalid stats selection %d",w.Code)}
 req=httptest.NewRequest(http.MethodDelete,"/api/logs/system",nil);req.SetPathValue("source","system")
 w=httptest.NewRecorder();h.ClearSource(w,req);if w.Code!=200{t.Fatalf("clear %d %s",w.Code,w.Body.String())}
 if count,err:=h.countLogSource(ctx,"system");err!=nil||count!=0{t.Fatalf("count after clear=%d %v",count,err)}
 if _,err=os.Stat(filepath.Join(cfg.LogsDir(),"app.log"));!os.IsNotExist(err){t.Fatalf("system log not physically removed: %v",err)}
}
