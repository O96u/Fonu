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

func TestInboxManagementAndTargets(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"inbox-management.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(settings.NewStore(conn),nil,nil,conn)
 s.AlertResource(ctx,EventDDNSFailure,"DDNS 更新失败","hidden","42","")
 s.AlertResource(ctx,EventDDNSFailure,"DDNS 更新失败","hidden","42","")
 s.AlertResource(ctx,EventDDNSFailure,"DDNS 更新失败","hidden","43","")
 s.AlertResource(ctx,EventCertRenewSuccess,"续签成功","safe","example.test","")
 filtered,err:=s.ListInboxFiltered(ctx,0,1,true,"network");if err!=nil||filtered.Total!=2||filtered.Unread!=3||len(filtered.Rows)!=1||filtered.Rows[0].Resource!="43"{t.Fatalf("filtered %+v %v",filtered,err)}
 offsetPage,err:=s.ListInboxOffset(ctx,0,1,true,"network",1);if err!=nil||offsetPage.Total!=2||len(offsetPage.Rows)!=1||offsetPage.Rows[0].Resource!="42"{t.Fatalf("offset page %+v %v",offsetPage,err)}
 if _,err=conn.Exec("DELETE FROM notification_inbox WHERE event=?",EventCertRenewSuccess);err!=nil{t.Fatal(err)}
 box,err:=s.ListInbox(ctx,0,1,true);if err!=nil||box.Unread!=2||len(box.Rows)!=1||box.Rows[0].Resource!="43"||box.NextBefore==0{t.Fatalf("page %+v %v",box,err)}
 older,err:=s.ListInbox(ctx,box.NextBefore,1,true);if err!=nil||len(older.Rows)!=1||older.Rows[0].Resource!="42"||older.Rows[0].Count!=2{t.Fatalf("merged %+v %v",older,err)}
 if n,err:=s.ReadInboxIDs(ctx,[]int64{older.Rows[0].ID});err!=nil||n!=1{t.Fatalf("read %d %v",n,err)}
 if _,err=conn.Exec("UPDATE notification_inbox SET read_at='2000-01-01T00:00:00Z' WHERE id=?",older.Rows[0].ID);err!=nil{t.Fatal(err)}
 if err=s.CleanupInbox(ctx);err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=1||box.Unread!=1{t.Fatalf("cleanup %+v %v",box,err)}
 if n,err:=s.ReadAllInbox(ctx);err!=nil||n!=0{t.Fatalf("all %d %v",n,err)}
 if n,err:=s.ClearReadInbox(ctx);err!=nil||n!=0{t.Fatalf("clear %d %v",n,err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=0{t.Fatalf("empty %+v %v",box,err)}
}
