package notify
import("context";"encoding/json";"net/http";"net/http/httptest";"sync/atomic";"path/filepath";"testing";"time";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings")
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

func TestOutboxRetryAfterRestart(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"delivery.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 st:=settings.NewStore(conn);var requests atomic.Int32
 endpoint:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if requests.Add(1)==1{w.WriteHeader(503);return};w.WriteHeader(200)}));defer endpoint.Close()
 raw,_:=json.Marshal(WebhookConfig{Provider:WebhookCustom,URL:endpoint.URL})
 if err=st.SetMany(ctx,map[string]string{settings.KeyNotifyType:"webhook",settings.KeyNotifyWebhookJSON:string(raw)});err!=nil{t.Fatal(err)}
 s:=New(st,nil,nil,conn);s.Alert(ctx,EventWAFBlock,"event","safe")
 if requests.Load()!=0{t.Fatal("event path performed external I/O")}
 if err=s.DrainOutbox(ctx);err!=nil{t.Fatal(err)}
 var attempts int;if err=conn.QueryRow("SELECT attempts FROM notification_outbox").Scan(&attempts);err!=nil||attempts!=1{t.Fatalf("retry %d %v",attempts,err)}
 if _,err=conn.Exec("UPDATE notification_outbox SET next_at=0");err!=nil{t.Fatal(err)}
 s=New(st,nil,nil,conn);if err=s.DrainOutbox(ctx);err!=nil{t.Fatal(err)}
 var pending int;if err=conn.QueryRow("SELECT COUNT(*) FROM notification_outbox").Scan(&pending);err!=nil||pending!=0||requests.Load()!=2{t.Fatalf("delivery %d %d %v",pending,requests.Load(),err)}
 box,err:=s.Inbox(ctx);if err!=nil||len(box.Rows)!=1||box.Unread!=1{t.Fatalf("duplicate local event %+v %v",box,err)}
}
