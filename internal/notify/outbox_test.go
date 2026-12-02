package notify
import("context";"path/filepath";"testing";"time";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings")
func TestPersistentNoticeExactReadAndDedup(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"outbox.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 st:=settings.NewStore(conn);s:=New(st,nil,nil,conn)
 for i:=0;i<101;i++{s.Alert(ctx,EventWAFBlock,"test","safe")}
 box,err:=s.Inbox(ctx);if err!=nil||len(box.Rows)!=100||box.NextBefore==0||box.Unread!=101{t.Fatalf("page %+v %v",box,err)}
 ids:=make([]int64,0,100);for _,n:=range box.Rows{ids=append(ids,n.ID)}
 unread,err:=s.ReadInboxIDs(ctx,ids);if err!=nil||unread!=1{t.Fatalf("unseen marked read %d %v",unread,err)}
 old,err:=s.InboxPage(ctx,box.NextBefore);if err!=nil||len(old.Rows)!=1||old.Rows[0].ReadAt!=""{t.Fatalf("old page %+v %v",old,err)}
 s.AlertOnce(ctx,EventCertExpiry,"expiry","safe","a",time.Hour)
 New(st,nil,nil,conn).AlertOnce(ctx,EventCertExpiry,"expiry","safe","a",time.Hour)
 box,err=s.Inbox(ctx);if err!=nil||box.Unread!=2{t.Fatalf("dedup failed %+v %v",box,err)}
}
