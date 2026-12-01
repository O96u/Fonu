package nativegateway

import (
 "net/http"
 "net/http/httptest"
 "net/netip"
 "strings"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

func whitelistRequest(peer,xff,path string)*http.Request{
 r:=httptest.NewRequest("GET","http://example.test"+path,nil)
 r.RemoteAddr=peer
 r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
 if xff!=""{r.Header.Set("X-Forwarded-For",xff)}
 return r
}

func TestUnifiedWhitelistWAF(t *testing.T){
 r:=routeRule()
 r.Security=proxy.SecurityConfig{WAFMode:"block",IPWhitelist:[]string{"192.0.2.1","2001:db8::/64"},IPWhitelistWAF:"off",IPBlacklist:[]string{"192.0.2.8"},BlockSensitivePaths:true}
 profiles:=proxy.DefaultWAFProfiles();profiles.Profiles[0].BanHits=2
 var decisions []Decision
 opts:=CompileOptions{GlobalWhitelist:[]string{"192.0.2.1","192.0.2.2","192.0.2.8","10.0.0.1"},GlobalBlacklist:[]string{"192.0.2.9"},Trusted:[]string{"10.0.0.1"},TrustedHeader:"X-Forwarded-For",WAFProfiles:profiles,Transport:memoryTransport{},OnDecision:func(_ proxy.Rule,_ *http.Request,d Decision){decisions=append(decisions,d)}}
 snap,report:=Compile([]proxy.Rule{r},opts);if !report.Ready{t.Fatalf("%+v",report)};defer snap.Discard()
 metrics:=&gatewayMetrics{};h:=metrics.wrap(snap.Handler(ListenerKey{"tcp4",18080}))
 const attack="/?q=1%27%20OR%201%3D1--"
 for _,tc:=range []struct{peer,xff,path string;status int;decision,white bool}{
  {"192.0.2.1:1234","",attack,200,false,false}, // overlapping local skip wins
  {"192.0.2.2:1234","",attack,200,true,true},
  {"[2001:db8::1]:1234","",attack,200,false,false},
  {"192.0.2.8:1234","",attack,403,false,false}, // blacklist wins
  {"192.0.2.9:1234","",attack,403,false,false},
  {"192.0.2.1:1234","","/.git/config",403,false,false},
  {"192.168.1.5:1234","",attack,403,true,false}, // private geo exemption is not WAF exemption
  {"198.51.100.2:1234","192.0.2.2",attack,403,true,false}, // untrusted XFF
  {"10.0.0.1:1234","192.0.2.2",attack,200,true,true},
  {"10.0.0.1:1234","",attack,403,true,false}, // missing client header
  {"10.0.0.1:1234","invalid",attack,403,true,false},
 }{
  before:=len(decisions);w:=httptest.NewRecorder();h.ServeHTTP(w,whitelistRequest(tc.peer,tc.xff,tc.path))
  if w.Code!=tc.status{t.Fatalf("%+v: got %d",tc,w.Code)}
  if (len(decisions)>before)!=tc.decision{t.Fatalf("%+v: decision count %d",tc,len(decisions)-before)}
  if tc.decision{d:=decisions[len(decisions)-1];if d.Whitelisted!=tc.white||len(d.RuleIDs)==0{t.Fatalf("%+v: decision %+v",tc,d)};if tc.white{if d.Status!=0{t.Fatal("whitelist blocked")};for _,id:=range d.RuleIDs{if id>=949000&&id<950000{t.Fatal("blocking evaluation leaked into whitelist event")}}}}
 }
 m:=metrics.status();if m.WhitelistRequests!=4||m.WAFWhitelistDetect!=2||m.WAFWhitelistSkip!=2{t.Fatalf("metrics %+v",m)}
 if snap.bans[r.ID].blocked(netip.MustParseAddr("192.0.2.2"),time.Now()){t.Fatal("whitelist auto-banned")}
}

func TestWhitelistPublicationClearsBansOnlyOnCommit(t *testing.T){
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 r:=routeRule();r.ListenPort=freePort(t);r.Security=proxy.SecurityConfig{WAFMode:"block"}
 profiles:=proxy.DefaultWAFProfiles();profiles.Profiles[0].BanHits=2
 opts:=CompileOptions{WAFProfiles:profiles,Transport:memoryTransport{}}
 compile:=func()*Snapshot{s,report:=m.Compile([]proxy.Rule{r},opts);if !report.Ready{t.Fatalf("%+v",report)};return s}
 old:=compile();if err:=m.Apply(old);err!=nil{t.Fatal(err)}
 ip:=netip.MustParseAddr("198.51.100.2");req:=whitelistRequest("198.51.100.2:1234","","/")
 b:=old.bans[r.ID];now:=time.Now();b.record(req,now);b.record(req,now)
 if !b.blocked(ip,now){t.Fatal("ban missing")}
 r.Security.IPWhitelist=[]string{ip.String()}
 candidate:=compile();_,abort,err:=m.Prepare(candidate);if err!=nil{t.Fatal(err)};abort()
 if !b.blocked(ip,now){t.Fatal("abort cleared active ban")}
 candidate=compile();if err=m.Apply(candidate);err!=nil{t.Fatal(err)}
 if b.blocked(ip,now)||len(m.WAFBans())!=0{t.Fatal("committed whitelist did not release ban")}
 r.Security.IPWhitelist=nil;candidate=compile();if err=m.Apply(candidate);err!=nil{t.Fatal(err)}
 if b.blocked(ip,now){t.Fatal("old ban resurrected")}
}

func TestWhitelistDoesNotOverrideIndependentAccessControls(t *testing.T){
 r:=routeRule();r.Security=proxy.SecurityConfig{WAFMode:"block",IPWhitelistMode:true,IPWhitelist:[]string{"192.0.2.1"},IPWhitelistWAF:"off",AllowedMethods:[]string{"GET"},MaxBodyMB:1}
 s,report:=Compile([]proxy.Rule{r},CompileOptions{GlobalWhitelist:[]string{"192.0.2.2"},Transport:memoryTransport{}});if !report.Ready{t.Fatalf("%+v",report)};defer s.Discard()
 h:=s.Handler(ListenerKey{"tcp4",18080})
 w:=httptest.NewRecorder();h.ServeHTTP(w,whitelistRequest("192.0.2.2:1234","","/"));if w.Code!=403{t.Fatal("global list widened service-only access")}
 req:=httptest.NewRequest("POST","http://example.test/",strings.NewReader("test"));req.RemoteAddr="192.0.2.1:1234";w=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=405{t.Fatal("whitelist bypassed method restriction")}
 req=httptest.NewRequest("GET","http://example.test/",strings.NewReader(strings.Repeat("x",1024*1024+1)));req.RemoteAddr="192.0.2.1:1234";w=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=413{t.Fatal("whitelist bypassed request size")}
}

func BenchmarkWhitelistGateway(b *testing.B){
 for _,mode:=range []string{"detect","off"}{b.Run(mode,func(b *testing.B){
  r:=routeRule();r.Security=proxy.SecurityConfig{WAFMode:"block",IPWhitelist:[]string{"192.0.2.1"},IPWhitelistWAF:mode}
  s,report:=Compile([]proxy.Rule{r},CompileOptions{Transport:memoryTransport{}});if !report.Ready{b.Fatalf("%+v",report)};defer s.Discard()
  h:=s.Handler(ListenerKey{"tcp4",18080});b.ReportAllocs();b.ResetTimer()
  for i:=0;i<b.N;i++{w:=httptest.NewRecorder();h.ServeHTTP(w,whitelistRequest("192.0.2.1:1234","","/"));if w.Code!=200{b.Fatal(w.Code)}}
 })}
}
