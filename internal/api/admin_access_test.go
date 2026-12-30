package api

import(
 "context"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "testing"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
)
func adminRequest(addr,xff string)*http.Request{
 r:=httptest.NewRequest("GET","/api/auth/status",nil);r.RemoteAddr=addr
 if xff!=""{r.Header.Set("X-Forwarded-For",xff)}
 return r
}
func TestAdminAccessPolicy(t *testing.T){
 p,err:=compileAdminAccess(adminAccessConfig{LANOnly:true,Allowed:[]string{"100.64.0.0/10","203.0.113.7"},TrustedProxies:[]string{"192.168.1.2","127.0.0.1"}})
 if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{addr,xff string;allow bool}{
 {"192.168.1.10:1234","",true},{"10.0.0.1:1234","",true},{"172.16.0.1:1234","",true},{"[fd00::1]:1234","",true},
 {"[::1]:1234","",true},{"[::ffff:192.168.1.10]:1234","",true},{"100.64.0.2:1234","",true},{"203.0.113.7:1234","",true},
 {"8.8.8.8:1234","",false},{"[2001:4860::1]:1234","",false},{"8.8.8.8:1234","192.168.1.5",false},{"192.168.1.10:1234","192.168.1.5",false},
 {"192.168.1.2:1234","",false},{"192.168.1.2:1234","8.8.8.8",false},{"192.168.1.2:1234","192.168.1.5, 8.8.8.8",false},
 {"127.0.0.1:1234","192.168.1.5, 192.168.1.2",true},{"192.168.1.2:1234","garbage",false},{"192.168.1.2:1234","127.0.0.1",false},
 }{if got:=p.allows(adminRequest(tc.addr,tc.xff));got!=tc.allow{t.Errorf("%s %q: got %v want %v",tc.addr,tc.xff,got,tc.allow)}}
 for _,cfg:=range []adminAccessConfig{{Allowed:[]string{"0.0.0.0/0"}},{Allowed:[]string{"::/0"}},{TrustedProxies:[]string{"192.168.1.0/24"}},{Allowed:[]string{"bad"}}}{if _,err:=compileAdminAccess(cfg);err==nil{t.Fatal("accepted invalid config",cfg)}}
}
func TestAdminAccessMiddlewareAndLockout(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=settings.NewStore(conn);h:=newAdminAccessHandler(store)
 next:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(204)})
 mw:=restrictAdminAccess(store,next)
 w:=httptest.NewRecorder();mw.ServeHTTP(w,adminRequest("8.8.8.8:1234",""));if w.Code!=204{t.Fatal("upgrade compatibility",w.Code)}
 body:=`{"lan_only":true,"allowed":[],"trusted_proxies":[]}`
 req:=httptest.NewRequest("PUT","/api/settings/admin-access",strings.NewReader(body));req.RemoteAddr="8.8.8.8:1234";w=httptest.NewRecorder();h.Put(w,req);if w.Code!=400{t.Fatal("lockout not rejected",w.Code)}
 req=httptest.NewRequest("PUT","/api/settings/admin-access",strings.NewReader(body));req.RemoteAddr="192.168.1.10:1234";w=httptest.NewRecorder();h.Put(w,req);if w.Code!=200{t.Fatal(w.Code,w.Body.String())}
 for _,path:=range []string{"/","/api/auth/login","/api/logs/stream","/api/certificates/jobs/id/stream","/assets/app.js"}{
  req=httptest.NewRequest("GET",path,nil);req.RemoteAddr="8.8.8.8:1234";w=httptest.NewRecorder();mw.ServeHTTP(w,req);if w.Code!=403{t.Fatal("public management allowed",path,w.Code)}
 }
 for _, path := range []string{"/", "/api/auth/status"} {
  req = httptest.NewRequest("GET", path, nil)
  req.RemoteAddr = "203.0.113.5:1234"
  req.Header.Set("Accept", "text/html")
  w = httptest.NewRecorder()
  mw.ServeHTTP(w, req)
  html := strings.HasPrefix(w.Header().Get("Content-Type"), "text/html")
  if w.Code != 403 || html != (path == "/") || w.Header().Get("Cache-Control") != "no-store" {
   t.Fatal("unexpected denial response", path, w.Code, w.Header())
  }
  if html && !strings.Contains(w.Body.String(), "后台仅允许内网") {
   t.Fatal("missing access guidance")
  }
 }
 req=httptest.NewRequest("GET","/healthz",nil);req.RemoteAddr="8.8.8.8:1234";w=httptest.NewRecorder();mw.ServeHTTP(w,req);if w.Code!=204{t.Fatal("health probe blocked")}
 w=httptest.NewRecorder();mw.ServeHTTP(w,adminRequest("192.168.1.10:1234",""));if w.Code!=204{t.Fatal("LAN denied")}
}
