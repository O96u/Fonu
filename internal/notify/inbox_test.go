package notify
import(
 "context"
 "path/filepath"
 "strings"
 "testing"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
)
func TestInboxPublicIPAndReadPersistence(t *testing.T){
 ctx:=context.Background()
 path:=filepath.Join(t.TempDir(),"inbox.db")
 conn,err:=db.Open(path);if err!=nil{t.Fatal(err)}
 defer func(){conn.Close()}()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(settings.NewStore(conn),nil,nil,conn)
 if err=s.ObservePublicIPs(ctx,"8.8.8.8","");err!=nil{t.Fatal(err)}
 if err=s.ObservePublicIPs(ctx,"","");err!=nil{t.Fatal(err)}
 box,err:=s.Inbox(ctx);if err!=nil||box.Unread!=0{t.Fatalf("initial %+v %v",box,err)}
 if err=s.ObservePublicIPs(ctx,"1.1.1.1","");err!=nil{t.Fatal(err)}
 if err=s.ObservePublicIPs(ctx,"1.1.1.1","");err!=nil{t.Fatal(err)}
 s.Alert(ctx,EventDDNSFailure,"DDNS 更新失败","secret-token=abc")
 box,err=s.Inbox(ctx);if err!=nil||box.Unread!=2||len(box.Rows)!=2{t.Fatalf("inbox %+v %v",box,err)}
 if strings.Contains(box.Rows[0].Detail,"secret-token")||box.Rows[1].Event!=EventPublicIPChange||!strings.Contains(box.Rows[1].Detail,"8.8.8.8 → 1.1.1.1"){t.Fatalf("notice %+v",box.Rows)}
 ids:=[]int64{box.Rows[0].ID,box.Rows[1].ID}
 s.Alert(ctx,EventCertRenewSuccess,"续签成功","example.test")
 if _,err=s.ReadInboxIDs(ctx,ids);err!=nil{t.Fatal(err)}
 if err=conn.Close();err!=nil{t.Fatal(err)}
 conn,err=db.Open(path);if err!=nil{t.Fatal(err)}
 s=New(settings.NewStore(conn),nil,nil,conn)
 box,err=s.Inbox(ctx);if err!=nil||box.Unread!=1||len(box.Rows)!=3||box.Rows[0].ReadAt!=""||box.Rows[1].ReadAt==""{t.Fatalf("read persistence %+v %v",box,err)}
 if err=s.ObservePublicIPs(ctx,"1.1.1.1","");err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||box.Unread!=1{t.Fatalf("duplicate %+v %v",box,err)}
 if err=s.settings.Set(ctx,settings.KeyNotifyOnPublicIPChange,"false");err!=nil{t.Fatal(err)}
 if err=s.ObservePublicIPs(ctx,"9.9.9.9","");err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||box.Unread!=1{t.Fatalf("disabled %+v %v",box,err)}
}
