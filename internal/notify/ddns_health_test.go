package notify
import(
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
)
func TestDDNSHealthThresholdAndReminder(t *testing.T){
 now:=time.Date(2026,12,8,1,0,0,0,time.UTC)
 var s ddnsHealthState
 var alerts []string
 var recovered bool
 for i:=0;i<3;i++{
  at:=now.Add(time.Duration(i)*time.Minute)
  s,alerts,recovered=nextDDNSHealth(s,[]string{"probe_A"},at,at)
  if (len(alerts)>0)!=(i==2)||recovered{t.Fatalf("attempt %d %+v",i,alerts)}
 }
 s,alerts,_=nextDDNSHealth(s,[]string{"probe_A","write_AAAA"},now.Add(3*time.Minute),now.Add(3*time.Minute))
 if len(alerts)!=1||!strings.Contains(alerts[0],"AAAA"){t.Fatalf("new fault suppressed: %v",alerts)}
 s,alerts,_=nextDDNSHealth(s,[]string{"probe_A","write_AAAA"},now.Add(34*time.Minute),now.Add(34*time.Minute))
 if len(alerts)!=2{t.Fatalf("reminders: %v",alerts)}
 s,_,recovered=nextDDNSHealth(s,nil,time.Time{},now.Add(35*time.Minute))
 if !recovered||s.HadAlert{t.Fatal("missing recovery")}
 _,alerts,_=nextDDNSHealth(s,[]string{"probe_A"},now.Add(36*time.Minute),now.Add(36*time.Minute))
 if len(alerts)!=0{t.Fatal("new failure should start at one")}
}
func TestDDNSHealthDoesNotCountCachedProbeTwice(t *testing.T){
 now:=time.Now();var s ddnsHealthState
 for i:=0;i<5;i++{var a []string;s,a,_=nextDDNSHealth(s,[]string{"probe_A"},now,now.Add(time.Duration(i)*time.Second));if len(a)>0{t.Fatal("duplicate probe alerted")}}
 if s.Faults["probe_A"].Count!=1{t.Fatal("duplicate probe counted")}
}
func TestDDNSHealthPersistsAndDoesNotSuppressSecurity(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"health.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO ddns_configs(id,root_domain,record_name) VALUES(1,'example.test','@')");err!=nil{t.Fatal(err)}
 st:=settings.NewStore(conn)
 if err=st.Set(ctx,settings.KeyNotifyOnWAFBan,"true");err!=nil{t.Fatal(err)}
 s:=New(st,nil,nil,conn)
 now:=time.Now()
 if err=s.RecordDDNSHealth(ctx,1,"example.test","cloudflare",[]string{"write_A"},now);err!=nil{t.Fatal(err)}
 s=New(st,nil,nil,conn)
 if err=s.RecordDDNSHealth(ctx,1,"example.test","cloudflare",[]string{"write_A"},now.Add(time.Minute));err!=nil{t.Fatal(err)}
 s.Alert(ctx,EventWAFBan,"WAF ban","safe")
 if err=s.RecordDDNSHealth(ctx,1,"example.test","cloudflare",nil,now.Add(2*time.Minute));err!=nil{t.Fatal(err)}
 box,err:=s.Inbox(ctx);if err!=nil{t.Fatal(err)}
 if len(box.Rows)!=3||box.Rows[0].Event!=EventDDNSRecovery||box.Rows[1].Event!=EventWAFBan||!strings.Contains(box.Rows[2].Detail,"example.test"){t.Fatalf("unexpected notices: %+v",box.Rows)}
}
