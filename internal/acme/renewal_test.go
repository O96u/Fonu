package acme

import (
 "context"
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/x509"
 "encoding/pem"
 "errors"
 "fmt"
 "io"
 "log/slog"
 "math/big"
 "path/filepath"
 "testing"
 "time"

 certstore "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/edition"
 "github.com/fonu/fonu/internal/secret"
 "github.com/fonu/fonu/internal/settings"
)

func renewalFixture(t *testing.T)(*Service,func()*Service){
 t.Helper()
 ctx:=context.Background();path:=filepath.Join(t.TempDir(),"fonu.db")
 conn,err:=db.Open(path);if err!=nil{t.Fatal(err)};t.Cleanup(func(){conn.Close()})
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox("renewal-fixture-key")
 makeService:=func()*Service{return &Service{store:certstore.NewStore(conn,box),settings:settings.NewStore(conn),logger:slog.New(slog.NewTextHandler(io.Discard,nil))}}
 return makeService(),makeService
}
func insertRenewalFixture(t *testing.T,s *Service,domain,ca string,expires time.Time,enabled bool)certstore.Record{
 t.Helper();ctx:=context.Background()
 row,err:=s.store.Upsert(ctx,domain,false,EncodeCertDomains([]string{domain}),ca,"old-cert","old-key",expires,"ok","")
 if err!=nil{t.Fatal(err)}
 if err=s.store.SetAutoRenew(ctx,domain,enabled);err!=nil{t.Fatal(err)}
 row,err=s.store.GetForRenewal(ctx,domain);if err!=nil{t.Fatal(err)}
 return row
}
func TestRenewalExactThreshold(t *testing.T){
 now:=time.Date(2026,12,3,1,0,0,0,time.UTC)
 for _,tc:=range []struct{offset time.Duration;due bool}{{7*24*time.Hour+time.Second,false},{7*24*time.Hour,true},{7*24*time.Hour-time.Second,true},{time.Hour,true},{-time.Second,true}}{
  expires:=now.Add(tc.offset)
  if got:=renewalDue(certstore.Record{ExpiresAt:&expires},7,now);got!=tc.due{t.Fatalf("%s got %v",tc.offset,got)}
 }
 if renewalDue(certstore.Record{},7,now){t.Fatal("missing certificate scheduled")}
 if retryDelayForCertificate(1)!=15*time.Minute||retryDelayForCertificate(2)!=30*time.Minute||retryDelayForCertificate(20)!=6*time.Hour{t.Fatal("bad retry delay")}
}
func TestRenewalStagesPersistAcrossRestartWithoutReissuing(t *testing.T){
 if edition.ManualOnly { t.Skip("full edition deployment retries are covered separately from TestFnStoreRenewalSkipsLegacyTargets") }
 ctx:=context.Background();s,reopen:=renewalFixture(t)
 row:=insertRenewalFixture(t,s,"example.test",CALetsEncrypt,time.Now().Add(48*time.Hour),true)
 cfg:=certstore.ExportConfig{Enabled:true,Targets:[]string{"/test"},SSH:certstore.SSHExportConfig{Enabled:true,Password:"fixture"}}
 if err:=s.store.SetExport(ctx,row.Domain,cfg);err!=nil{t.Fatal(err)}
 row,err:=s.store.GetForRenewal(ctx,row.Domain);if err!=nil{t.Fatal(err)}
 issue,gateway,local,ssh:=0,0,0,0
 ops:=renewalActions{
  issue:func(ctx context.Context,r certstore.Record,ca string)(certstore.Record,error){issue++;return s.store.UpsertRenewed(ctx,r.Domain,false,EncodeCertDomains(r.Domains),ca,"new-cert","new-key",time.Now().Add(90*24*time.Hour))},
  gateway:func(context.Context)error{gateway++;if gateway==1{return errors.New("gateway fixture")};return nil},
  deploy:func(_ context.Context,_ string,channel string)error{if channel=="local"{local++;return nil};ssh++;if ssh==1{return errors.New("ssh fixture")};return nil},
 }
 got,err:=s.renewLocked(ctx,row,row.ACMECA,ops)
 if err==nil||!got.Renewal.Pending()||got.Renewal.Gateway!="failed"||got.Renewal.Local!="ok"||got.Renewal.SSH!="failed"||got.Renewal.NextAttemptAt==nil||got.Renewal.CompletedAt!=nil{t.Fatalf("first attempt: %+v %v",got.Renewal,err)}
 s=reopen()
 got,err=s.store.GetForRenewal(ctx,row.Domain);if err!=nil{t.Fatal(err)}
 if got.CertPath!="new-cert"||got.Renewal.Local!="ok"||!got.Renewal.Pending(){t.Fatal("persisted generation lost")}
 got,err=s.renewLocked(ctx,got,got.ACMECA,ops)
 if err!=nil||got.Renewal.Pending()||got.Renewal.CompletedAt==nil||got.LastError!=""||issue!=1||gateway!=2||local!=1||ssh!=2{t.Fatalf("resume: %+v issue=%d gateway=%d local=%d ssh=%d err=%v",got.Renewal,issue,gateway,local,ssh,err)}
 // Crash after last successful stage was saved but before finalization.
 st:=got.Renewal;st.CompletedAt=nil
 if err=s.store.SaveRenewal(ctx,row.Domain,st,nil);err!=nil{t.Fatal(err)}
 got,err=s.store.GetForRenewal(ctx,row.Domain);if err!=nil{t.Fatal(err)}
 got,err=s.renewLocked(ctx,got,got.ACMECA,ops)
 if err!=nil||got.Renewal.CompletedAt==nil||issue!=1||gateway!=2||local!=1||ssh!=2{t.Fatalf("finalization repeated work: %+v %v",got.Renewal,err)}
}
func TestRenewalSchedulerIndependentRecordsAndBackoff(t *testing.T){
 ctx:=context.Background();s,_:=renewalFixture(t)
 if err:=s.settings.Set(ctx,settings.KeyCertRenewThreshold,"7");err!=nil{t.Fatal(err)}
 now:=time.Now()
 for _,tc:=range []struct{domain,ca string;expires time.Time;enabled bool}{{"first.test",CALetsEncrypt,now.Add(time.Hour),true},{"second.test",CALetsEncrypt,now.Add(3*time.Hour),true},{"outside.test",CALetsEncrypt,now.Add(8*24*time.Hour),true},{"disabled.test",CALetsEncrypt,now.Add(time.Hour),false},{"imported.test","imported",now.Add(time.Hour),true}}{insertRenewalFixture(t,s,tc.domain,tc.ca,tc.expires,tc.enabled)}
 calls:=map[string]int{}
 ops:=renewalActions{issue:func(ctx context.Context,r certstore.Record,ca string)(certstore.Record,error){
  calls[r.Domain]++
  deadline,ok:=ctx.Deadline();if !ok||time.Until(deadline)>30*time.Minute{t.Error("missing per-certificate deadline")}
  if r.Domain=="first.test"{return r,&renewalFailure{stage:"credentials",message:"DNS 凭据不可用",cause:fmt.Errorf("secret-fixture-do-not-persist")}}
  return s.store.UpsertRenewed(ctx,r.Domain,false,EncodeCertDomains(r.Domains),ca,"new","new-key",now.Add(90*24*time.Hour))
 },gateway:func(context.Context)error{return nil},deploy:func(context.Context,string,string)error{t.Error("unexpected deployment");return nil}}
 if err:=s.tickWithActions(ctx,ops);err==nil{t.Fatal("expected partial failure")}
 if len(calls)!=2||calls["first.test"]!=1||calls["second.test"]!=1{t.Fatal(calls)}
 a,err:=s.store.GetForRenewal(ctx,"first.test");if err!=nil{t.Fatal(err)}
 b,err:=s.store.GetForRenewal(ctx,"second.test");if err!=nil{t.Fatal(err)}
 if a.LastError!="DNS 凭据不可用"||a.CertPath!="old-cert"||a.Renewal.IssueStage!="credentials"||a.Renewal.NextAttemptAt==nil||b.Renewal.CompletedAt==nil{t.Fatalf("first=%+v second=%+v",a.Renewal,b.Renewal)}
 if err=s.tickWithActions(ctx,ops);err!=nil{t.Fatal(err)}
 if calls["first.test"]!=1||calls["second.test"]!=1{t.Fatal("backoff ignored")}
}
func TestRenewalCARetryAfter(t *testing.T){
 ctx:=context.Background();s,_:=renewalFixture(t)
 rec:=insertRenewalFixture(t,s,"rate.test",CALetsEncrypt,time.Now().Add(time.Hour),true)
 until:=time.Now().Add(8*time.Hour).UTC()
 count:=0
 ops:=renewalActions{issue:func(context.Context,certstore.Record,string)(certstore.Record,error){count++;return rec,&caRetryError{until:until,cause:errors.New("fixture")}}}
 got,err:=s.renewLocked(ctx,rec,rec.ACMECA,ops)
 if err==nil||got.Renewal.RateLimitedUntil==nil||!got.Renewal.RateLimitedUntil.Equal(until)||got.Renewal.NextAttemptAt.Before(until){t.Fatalf("%+v %v",got.Renewal,err)}
 got,err=s.store.GetForRenewal(ctx,rec.Domain);if err!=nil{t.Fatal(err)}
 if _,err=s.renewLocked(ctx,got,got.ACMECA,ops);err==nil||count!=1{t.Fatal("manual bypassed cooldown")}
 now:=time.Now().UTC().Truncate(time.Second)
 if !retryAfter("3600",now).Equal(now.Add(time.Hour))||!retryAfter("invalid",now).Equal(now.Add(6*time.Hour)){t.Fatal("Retry-After parsing")}
}
func TestIssuedCertificateValidation(t *testing.T){
 now:=time.Now();key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
 tmpl:=&x509.Certificate{SerialNumber:big.NewInt(1),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),DNSNames:[]string{"example.test","*.example.test"}}
 der,err:=x509.CreateCertificate(rand.Reader,tmpl,tmpl,&key.PublicKey,key);if err!=nil{t.Fatal(err)}
 kd,err:=x509.MarshalECPrivateKey(key);if err!=nil{t.Fatal(err)}
 cert:=pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der});priv:=pem.EncodeToMemory(&pem.Block{Type:"EC PRIVATE KEY",Bytes:kd})
 if _,err=validateIssuedCertificate(cert,priv,tmpl.DNSNames,now);err!=nil{t.Fatal(err)}
 if _,err=validateIssuedCertificate(cert,priv,[]string{"missing.test"},now);err==nil{t.Fatal("wrong SAN accepted")}
 if _,err=validateIssuedCertificate(cert,priv,tmpl.DNSNames,now.Add(2*time.Hour));err==nil{t.Fatal("expired issued cert accepted")}
}

func TestRenewalSwitchControlsNextScheduledExecution(t *testing.T){
 ctx:=context.Background();s,reopen:=renewalFixture(t)
 row:=insertRenewalFixture(t,s,"toggle.test",CALetsEncrypt,time.Now().Add(time.Hour),false)
 calls:=0
 ops:=renewalActions{issue:func(ctx context.Context,r certstore.Record,ca string)(certstore.Record,error){
  calls++;return s.store.UpsertRenewed(ctx,r.Domain,false,EncodeCertDomains(r.Domains),ca,"new-cert","new-key",time.Now().Add(90*24*time.Hour))
 },gateway:func(context.Context)error{return nil},deploy:func(context.Context,string,string)error{return nil}}
 if err:=s.tickWithActions(ctx,ops);err!=nil||calls!=0{t.Fatalf("disabled: %d %v",calls,err)}
 if _,err:=s.SetAutoRenew(ctx,row.Domain,true);err!=nil{t.Fatal(err)}
 s=reopen()
 if err:=s.tickWithActions(ctx,ops);err!=nil||calls!=1{t.Fatalf("enabled: %d %v",calls,err)}
 if _,err:=s.SetAutoRenew(ctx,row.Domain,false);err!=nil{t.Fatal(err)}
 s=reopen()
 if err:=s.tickWithActions(ctx,ops);err!=nil||calls!=1{t.Fatalf("disabled again: %d %v",calls,err)}
}
