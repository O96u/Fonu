package logstore

import(
 "compress/gzip"
 "context"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"
 "time"
)

func TestRecordRetentionMixedFiles(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();path:=filepath.Join(dir,"app.log")
 old:=`{"time":"2026-11-06T00:00:00Z","msg":"expired"}`+"\n"
 recent:=`{"time":"2026-12-10T00:00:00Z","msg":"retained"}`+"\n"
 cutoff:=time.Date(2026,11,11,0,0,0,0,time.UTC)
 if err:=os.WriteFile(path,[]byte(old+recent),0600);err!=nil{t.Fatal(err)}
 archive:=path+".1.gz"
 f,err:=os.Create(archive);if err!=nil{t.Fatal(err)}
 z:=gzip.NewWriter(f);if _,err=z.Write([]byte(old+recent));err!=nil{t.Fatal(err)};if err=z.Close();err!=nil{t.Fatal(err)};if err=f.Close();err!=nil{t.Fatal(err)}
 if err=os.WriteFile(path+".2",[]byte(old),0600);err!=nil{t.Fatal(err)}
 other:=filepath.Join(dir,"other.log");if err=os.WriteFile(other,[]byte(old),0600);err!=nil{t.Fatal(err)}
 // A recent mtime must not protect expired records, nor an old mtime delete fresh ones.
 if err=os.Chtimes(archive,cutoff.Add(-time.Hour),cutoff.Add(-time.Hour));err!=nil{t.Fatal(err)}
 if err=MaintainHistory(ctx,path,"system",cutoff,true,false);err!=nil{t.Fatal(err)}
 var rows []string
 if err=VisitHistory(ctx,path,func(line string)bool{rows=append(rows,line);return true});err!=nil{t.Fatal(err)}
 if len(rows)!=2||!strings.Contains(rows[0],"retained")||!strings.Contains(rows[1],"retained"){t.Fatalf("retention: %v",rows)}
 if _,err=os.Stat(path+".2");!os.IsNotExist(err){t.Fatalf("expired archive: %v",err)}
 if _,err=os.Stat(other);err!=nil{t.Fatal(err)}
 if err=MaintainHistory(ctx,path,"system",cutoff,true,true);err!=nil{t.Fatal(err)}
 if names,err:=HistoryFiles(path);err!=nil||len(names)!=0{t.Fatalf("clear: %v %v",names,err)}
}
func TestManagedWriterKeepsConcurrentFreshRecords(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();w:=NewAppLogWriter(dir);now:=time.Now().UTC()
 line:=func(at time.Time,id int)[]byte{return []byte(fmt.Sprintf("{\"time\":%q,\"msg\":%q}\n",at.Format(time.RFC3339Nano),fmt.Sprintf("record-%d",id)))}
 if _,err:=w.Write(line(now.AddDate(0,0,-40),-1));err!=nil{t.Fatal(err)}
 var wg sync.WaitGroup
 wg.Add(1);go func(){defer wg.Done();for i:=0;i<200;i++{if _,err:=w.Write(line(now,i));err!=nil{t.Error(err);return}}}()
 for i:=0;i<3;i++{if err:=w.Maintain(ctx,now.AddDate(0,0,-30),false);err!=nil{t.Fatal(err)}}
 wg.Wait()
 count:=0
 if err:=VisitHistory(ctx,filepath.Join(dir,"app.log"),func(line string)bool{if strings.Contains(line,"record--1"){t.Error("expired record survived")};count++;return true});err!=nil{t.Fatal(err)}
 if count!=200{t.Fatalf("lost concurrent records: %d",count)}
 if err:=w.Maintain(ctx,time.Time{},true);err!=nil{t.Fatal(err)}
 if _,err:=w.Write(line(now,201));err!=nil{t.Fatal(err)}
 count=0;if err:=VisitHistory(ctx,filepath.Join(dir,"app.log"),func(line string)bool{count++;return true});err!=nil||count!=1{t.Fatalf("write after clear: %d %v",count,err)}
}
func TestExternalActiveFileIsNotRewritten(t *testing.T){
 path:=filepath.Join(t.TempDir(),"frpc.log");line:="2026-11-06 00:00:00 [I] old\n"
 if err:=os.WriteFile(path,[]byte(line),0600);err!=nil{t.Fatal(err)}
 cutoff:=time.Date(2026,11,11,0,0,0,0,time.Local)
 if err:=MaintainHistory(context.Background(),path,"frp",cutoff,false,false);err!=nil{t.Fatal(err)}
 raw,err:=os.ReadFile(path);if err!=nil||string(raw)!=line||RetainedLine("frp",strings.TrimSpace(line),cutoff){t.Fatalf("external writer retention: %s %v",raw,err)}
}
