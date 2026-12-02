package auth

import (
 "context"
 "path/filepath"
 "testing"

 "github.com/fonu/fonu/internal/db"
)

func TestUpdateAccountOptionalAtomic(t *testing.T) {
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn)
 if err=s.Setup(ctx,"admin","password123");err!=nil{t.Fatal(err)}
 token,err:=s.Login(ctx,"admin","password123");if err!=nil{t.Fatal(err)}
 id,err:=s.AdminIDForSession(ctx,token);if err!=nil{t.Fatal(err)}
 // Even no-op updates now require the current password.
 if _,_,err:=s.UpdateAccount(ctx,id,"","","");err==nil{t.Fatal("unauthenticated no-op accepted")}
 if _,_,err:=s.UpdateAccount(ctx,id,"wrong","admin","");err==nil{t.Fatal("wrong password accepted for same username")}
 if name,relogin,err:=s.UpdateAccount(ctx,id,"password123","","");err!=nil||name!="admin"||relogin{t.Fatalf("empty update: %s %v %v",name,relogin,err)}
 if _,_,err=s.UpdateAccount(ctx,id,"wrong","renamed","newpassword123");err==nil{t.Fatal("wrong password accepted")}
 if _,_,err=s.UpdateAccount(ctx,id,"password123","renamed","x");err==nil{t.Fatal("invalid password accepted")}
 if name,err:=s.Username(ctx,id);err!=nil||name!="admin"{t.Fatalf("partial update: %s %v",name,err)}
 if name,relogin,err:=s.UpdateAccount(ctx,id,"password123","renamed","");err!=nil||name!="renamed"||relogin{t.Fatalf("username only: %s %v %v",name,relogin,err)}
 if err=s.ValidateSession(ctx,token);err!=nil{t.Fatal("username change revoked session")}
 if _,err=conn.Exec("CREATE TRIGGER fail_session_revoke BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT,'test rollback'); END");err!=nil{t.Fatal(err)}
 if _,_,err=s.UpdateAccount(ctx,id,"password123","finaladmin","newpassword123");err==nil{t.Fatal("transaction unexpectedly committed")}
 if name,err:=s.Username(ctx,id);err!=nil||name!="renamed"{t.Fatalf("partial rename: %s %v",name,err)}
 if _,err=s.Login(ctx,"renamed","password123");err!=nil{t.Fatal("old password not preserved")}
 if _,err=conn.Exec("DROP TRIGGER fail_session_revoke");err!=nil{t.Fatal(err)}
 if name,relogin,err:=s.UpdateAccount(ctx,id,"password123","finaladmin","newpassword123");err!=nil||name!="finaladmin"||!relogin{t.Fatalf("combined: %s %v %v",name,relogin,err)}
 if err=s.ValidateSession(ctx,token);err==nil{t.Fatal("old session survived password change")}
 if _,err=s.Login(ctx,"finaladmin","newpassword123");err!=nil{t.Fatal(err)}
 if name,relogin,err:=s.UpdateAccount(ctx,id,"newpassword123","","password456");err!=nil||name!="finaladmin"||!relogin{t.Fatalf("password only: %s %v %v",name,relogin,err)}
 if _,err=s.Login(ctx,"finaladmin","password456");err!=nil{t.Fatal(err)}
}
