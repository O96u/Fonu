package api

import (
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
 "github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/logstore"
)
func TestDirectAccessHistoryIncludesOldAndNew(t *testing.T){
 ctx:=context.Background();cfg:=config.Config{DataDir:t.TempDir()}
 conn,err:=db.Open(cfg.DBPath());if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 if err=os.MkdirAll(cfg.LogsDir(),0700);err!=nil{t.Fatal(err)}
 path:=filepath.Join(cfg.LogsDir(),"access.log")
 old:=time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)+" example.com 443 GET /old 403 0.01 192.0.2.1 - 0 0 \"test\"\n"
 if err=os.WriteFile(path,[]byte(old),0600);err!=nil{t.Fatal(err)}
 svc:=ingest.NewService(ingest.NewStore(conn),path,nil,nil,nil,nil,nil)
 if err=svc.WriteAccessBatch([]logstore.AccessEntry{logstore.NormalizeNativeAccess(logstore.AccessEntry{Time:time.Now().UTC().Format(time.RFC3339),Domain:"example.com",ServerPort:443,Method:"GET",Path:"/new",ClientIP:"192.0.2.1",Status:403})});err!=nil{t.Fatal(err)}
 h:=NewLogsHandler(cfg,nil,nil);h.ingest=svc
 for i,want:=range []string{"/new","/old"}{
  query:="/api/logs/history?source=access&limit=1&status=403&count=1"
  if i==1{query+="&offset=1"}
  w:=httptest.NewRecorder();h.History(w,httptest.NewRequest(http.MethodGet,query,nil))
  var page historyPage
  if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&page)!=nil||page.Total==nil||*page.Total!=2||len(page.Rows)!=1||page.Rows[0].(map[string]any)["path"]!=want{t.Fatalf("%d %s",w.Code,w.Body.String())}
 }
}
