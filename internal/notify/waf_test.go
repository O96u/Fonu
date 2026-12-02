package notify
import("context";"path/filepath";"strings";"testing";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings")
func TestWAFWindowSurvivesRestart(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"waf-notice.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 st:=settings.NewStore(conn);s:=New(st,nil,nil,conn)
 for i:=0;i<3;i++{s.ObserveWAF(ctx,1,"service","8.8.8.8","threshold",true,false)}
 box,err:=s.Inbox(ctx);if err!=nil||len(box.Rows)!=1{t.Fatalf("first %+v %v",box,err)}
 if _,err=conn.Exec("UPDATE notification_waf_window SET due_at=0");err!=nil{t.Fatal(err)}
 s=New(st,nil,nil,conn);if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=2||!strings.Contains(box.Rows[0].Detail,"新增拒绝 2 次"){t.Fatalf("summary %+v %v",box,err)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=2{t.Fatalf("duplicate %+v %v",box,err)}
}
