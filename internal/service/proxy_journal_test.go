package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/proxy"
 "encoding/json"
	"github.com/fonu/fonu/internal/settings"
)

func TestLegacyPublicationRequiresV2Recovery(t *testing.T){
 for _,committed:=range []bool{false,true}{
  t.Run(map[bool]string{false:"uncommitted",true:"committed"}[committed],func(t *testing.T){
   ctx:=context.Background();dir:=t.TempDir()
   conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
   if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
   cfg:=config.Config{DataDir:dir}
   svc:=newTestProxyService(t,cfg,conn,proxy.NewStore(conn),certificate.NewStore(conn),settings.NewStore(conn))
   path:=filepath.Join(cfg.LegacyConfigDir(),"custom","global.conf")
   if err=writePublicationJournal(path,[]byte("gzip on;"));err!=nil{t.Fatal(err)}
   j:=proxyJournal{Token:"0123456789abcdef0123456789abcdef",Files:json.RawMessage(`{"global":"Z3ppcCBvZmY7","rules":{},"auth":{}}`)}
   data,err:=json.Marshal(j);if err!=nil{t.Fatal(err)}
   if err=writePublicationJournal(svc.legacyJournalPath(),data);err!=nil{t.Fatal(err)}
   if committed{if _,err=conn.ExecContext(ctx,"INSERT INTO proxy_publication_commit(id,token) VALUES(1,?)",j.Token);err!=nil{t.Fatal(err)}}
   err=svc.recoverPendingLocked(ctx)
   if committed&&err!=nil||!committed&&err==nil{t.Fatalf("unexpected recovery: %v",err)}
   got,err:=os.ReadFile(path);if err!=nil||string(got)!="gzip on;"{t.Fatalf("old file was modified: %q %v",got,err)}
   _,err=os.Stat(svc.legacyJournalPath())
   if committed&&!os.IsNotExist(err)||!committed&&err!=nil{t.Fatalf("journal preservation: %v",err)}
  })
 }
}

func TestPendingCIDRPublicationRecovery(t *testing.T){
	for _,test:=range []struct{name string;oldExists,committed bool}{
		{"restore old",true,false},{"remove uncommitted new",false,false},{"keep committed",true,true},
	}{
		t.Run(test.name,func(t *testing.T){
			ctx:=context.Background()
			dir:=t.TempDir()
			conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)}
			defer conn.Close()
			if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
			cfg:=config.Config{DataDir:dir,LegacyProxyPIDFile:filepath.Join(dir,"nginx.pid")}
			svc:=newTestProxyService(t,cfg,conn,proxy.NewStore(conn),certificate.NewStore(conn),settings.NewStore(conn))
			if err=os.MkdirAll(cfg.GatewayDir(),0755);err!=nil{t.Fatal(err)}
			old,newBody:=[]byte("10.0.0.0/8\n"),[]byte("192.168.0.0/16\n")
			if test.oldExists{if err=os.WriteFile(cfg.ChinaCIDRPath(),old,0644);err!=nil{t.Fatal(err)}}
			j,err:=svc.beginProxyJournalWithCIDR(&cidrSnapshot{Exists:test.oldExists,Body:old});if err!=nil{t.Fatal(err)}
			if err=os.WriteFile(cfg.ChinaCIDRPath(),newBody,0644);err!=nil{t.Fatal(err)}
			if test.committed{
				if _,err=conn.ExecContext(ctx,"INSERT INTO proxy_publication_commit(id,token) VALUES(1,?)",j.Token);err!=nil{t.Fatal(err)}
			}
			if err=svc.ReloadAll(ctx);err!=nil{t.Fatal(err)}
			body,err:=os.ReadFile(cfg.ChinaCIDRPath())
			if !test.oldExists&&!test.committed{if !os.IsNotExist(err){t.Fatalf("uncommitted new CIDR not removed: %v",err)}}else{
				want:=old;if test.committed{want=newBody}
				if err!=nil||string(body)!=string(want){t.Fatalf("got %q want %q: %v",body,want,err)}
			}
			if _,err=os.Stat(svc.journalPath());!os.IsNotExist(err){t.Fatal("journal not cleared")}
		})
	}
}

func TestLegacyCIDRRecoveryAndNativeMigration(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 cfg:=config.Config{DataDir:dir}
 svc:=newTestProxyService(t,cfg,conn,proxy.NewStore(conn),certificate.NewStore(conn),settings.NewStore(conn))
 if err=svc.ReloadAll(ctx);err!=nil{t.Fatal(err)}
 if _,err=os.Stat(cfg.LegacyConfigDir());!os.IsNotExist(err){t.Fatal("fresh install created legacy directory")}
 if err=os.MkdirAll(cfg.LegacyConfigDir(),0755);err!=nil{t.Fatal(err)}
 old:=[]byte("10.0.0.0/8 1;\n2001:db8::/32 1;\n")
 if err=os.WriteFile(cfg.LegacyChinaCIDRPath(),[]byte("192.168.0.0/16 1;\n"),0644);err!=nil{t.Fatal(err)}
 journal:=proxyJournal{Token:"0123456789abcdef0123456789abcdef",CIDR:&cidrSnapshot{Exists:true,Body:old}}
 data,err:=json.Marshal(journal);if err!=nil{t.Fatal(err)}
 if err=writePublicationJournal(svc.legacyJournalPath(),data);err!=nil{t.Fatal(err)}
 if err=svc.ReloadAll(ctx);err!=nil{t.Fatal(err)}
 native,err:=os.ReadFile(cfg.ChinaCIDRPath());if err!=nil||string(native)!="10.0.0.0/8\n2001:db8::/32\n"{t.Fatalf("native migration: %q %v",native,err)}
 preserved,err:=os.ReadFile(cfg.LegacyChinaCIDRPath());if err!=nil||string(preserved)!=string(old){t.Fatalf("legacy recovery: %q %v",preserved,err)}
 if err=svc.ApplyChinaCIDR(ctx,"192.168.0.0/16\n");err!=nil{t.Fatal(err)}
 if err=svc.ReloadAll(ctx);err!=nil{t.Fatal(err)}
 native,err=os.ReadFile(cfg.ChinaCIDRPath());if err!=nil||string(native)!="192.168.0.0/16\n"{t.Fatal("legacy CIDR overwrote native data")}
}
