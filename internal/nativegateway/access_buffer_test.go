package nativegateway

import (
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"

 "github.com/fonu/fonu/internal/logstore"
)

func TestBufferedAccessDrain(t *testing.T){
 path:=filepath.Join(t.TempDir(),"access.log")
 a:=NewBufferedAccessLog(path)
 var wg sync.WaitGroup
 for i:=0;i<4;i++{
  wg.Add(1);go func(){defer wg.Done();for j:=0;j<75;j++{
   a.Write(logstore.AccessEntry{Time:"2026-01-01T00:00:00Z",Domain:"test.example",ServerPort:443,Method:"GET",Path:"/",Status:200,ClientIP:"192.0.2.1"})
  }}()
 }
 wg.Wait()
 if err:=a.Close();err!=nil{t.Fatal(err)}
 if a.Completed()!=300||a.Failures()!=0{t.Fatalf("completed=%d failed=%d",a.Completed(),a.Failures())}
 raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
 lines:=strings.Split(strings.TrimSpace(string(raw)),"\n")
 if len(lines)!=300{t.Fatalf("got %d lines",len(lines))}
 for _,line:=range lines{if _,ok:=logstore.ParseAccess(line);!ok{t.Fatalf("invalid row: %s",line)}}
}
