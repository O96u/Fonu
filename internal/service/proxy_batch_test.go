package service

import (
	"context"
	"path/filepath"
	"testing"
	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/proxy"
)

func TestSaveBatchAtomic(t *testing.T){
	ctx:=context.Background()
	dir:=t.TempDir()
	conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)}
	defer conn.Close()
	if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
	cfg:=config.Config{DataDir:dir,LegacyProxyPIDFile:filepath.Join(dir,"nginx.pid")}
	store:=proxy.NewStore(conn)
	svc:=newTestProxyService(t,cfg,conn,store,certificate.NewStore(conn),nil)
	first:=proxy.CreateInput{Upstream:"http://127.0.0.1:3000",Hosts:[]string{"a.example.com"},ListenPort:8080,ListenIPv4:true,Enabled:true}
	second:=first
	second.Hosts=[]string{"b.example.com"}
	second.Upstream="invalid"
	if _,err:=svc.SaveBatch(ctx,0,nil,[]proxy.CreateInput{first,second});err==nil{t.Fatal("invalid batch accepted")}
	rows,err:=store.List(ctx);if err!=nil||len(rows)!=0{t.Fatalf("partial batch persisted: %v %d",err,len(rows))}
	second.Upstream=first.Upstream
	if rows,err=svc.SaveBatch(ctx,0,nil,[]proxy.CreateInput{first,second});err!=nil||len(rows)!=2{t.Fatalf("valid batch failed: %v",err)}
	ids:=[]int64{rows[0].ID,rows[1].ID}
	if _,err=svc.UpdateWAFModes(ctx,[]int64{ids[0],-1},"off");err==nil{t.Fatal("invalid ID accepted")}
	if _,err=svc.UpdateWAFModes(ctx,[]int64{ids[0],99999999},"block");err==nil{t.Fatal("missing service accepted")}
	unchanged,err:=store.Get(ctx,ids[0]);if err!=nil||unchanged.Security.WAFMode=="block"{t.Fatalf("partial WAF update persisted: %v",err)}
	if _,err=svc.UpdateWAFModes(ctx,ids,"off");err!=nil{t.Fatal(err)}
	for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||rule.Security.WAFMode!="off"||rule.Upstream!=first.Upstream{t.Fatalf("unexpected rule: %+v %v",rule,e)}}
	if _,err=svc.UpdateWAFModes(ctx,ids,"inherit");err!=nil{t.Fatal(err)}
	initial,err:=svc.WAFProfiles(ctx);if err!=nil{t.Fatal(err)}
	group:=proxy.DefaultWAFProfile();group.ID="files";group.Name="文件服务";group.WebDAV=true
	next:=proxy.DefaultWAFProfiles();next.Profiles=append(next.Profiles,group)
	saved,err:=svc.SaveWAFProfiles(ctx,next,initial.Revision,false);if err!=nil{t.Fatal(err)}
	if !saved.CanRollback||saved.Revision==initial.Revision{t.Fatal("missing profile revision")}
	if _,err=svc.SaveWAFProfiles(ctx,next,initial.Revision,false);err==nil{t.Fatal("stale revision accepted")}
	if _,err=svc.UpdateWAFPolicies(ctx,ids,nil,&group.ID);err!=nil{t.Fatal(err)}
	for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||rule.Security.WAFProfileID!=group.ID||rule.Security.WAFMode!="inherit"{t.Fatalf("batch profile changed mode: %+v %v",rule,e)}}
	bad:="missing"
	if _,err=svc.UpdateWAFPolicies(ctx,ids,nil,&bad);err==nil{t.Fatal("unknown profile accepted")}
	for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||rule.Security.WAFProfileID!=group.ID{t.Fatalf("invalid batch persisted: %+v %v",rule,e)}}
	if _,err=svc.SaveWAFProfiles(ctx,proxy.DefaultWAFProfiles(),saved.Revision,true);err==nil{t.Fatal("rollback removed referenced profile")}
 list:=[]string{"192.0.2.1","2001:db8::1"};whiteMode:="off"
 if _,err=svc.UpdateWAFPoliciesAndWhitelist(ctx,ids,nil,nil,&list,&whiteMode);err!=nil{t.Fatal(err)}
 for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||len(rule.Security.IPWhitelist)!=2||rule.Security.IPWhitelistWAF!="off"||rule.Security.WAFProfileID!=group.ID||rule.Security.IPWhitelistMode{t.Fatalf("unexpected whitelist update %+v %v",rule,e)}}
 badList:=[]string{"not-an-ip"};if _,err=svc.UpdateWAFPoliciesAndWhitelist(ctx,ids,nil,nil,&badList,nil);err==nil{t.Fatal("invalid list accepted")}
 if _,err=svc.UpdateWAFPoliciesAndWhitelist(ctx,[]int64{ids[0],99999999},nil,nil,&[]string{},nil);err==nil{t.Fatal("missing service accepted")}
 for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||len(rule.Security.IPWhitelist)!=2{t.Fatalf("batch rollback failed %+v %v",rule,e)}}
 if _,err=svc.UpdateWAFPoliciesAndWhitelist(ctx,ids,nil,nil,&[]string{},nil);err!=nil{t.Fatal(err)}
 for _,id:=range ids{rule,e:=store.Get(ctx,id);if e!=nil||len(rule.Security.IPWhitelist)!=0{t.Fatalf("clear failed %+v %v",rule,e)}}
	inherit:=""
	if _,err=svc.UpdateWAFPolicies(ctx,ids,nil,&inherit);err!=nil{t.Fatal(err)}
	if _,err=svc.SaveWAFProfiles(ctx,proxy.DefaultWAFProfiles(),saved.Revision,true);err!=nil{t.Fatal(err)}
}

