package nativegateway

import (
 "bytes"
 "encoding/json"
 "io"
 "mime/multipart"
 crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
 "github.com/fonu/fonu/internal/logstore"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/proxy"
)

func TestDefaultProfileAndInitializationNoise(t *testing.T) {
 profiles,err:=ParseWAFProfiles("")
 if err!=nil{t.Fatal(err)}
 profile,err:=profiles.Resolve("")
 if err!=nil||profile.ID!="default"||profile.Paranoia!=1||len(profile.DisabledFiles)!=0{t.Fatalf("default profile: %+v %v",profile,err)}
 for _,mode:=range []Mode{Detect,Block}{
  engine,err:=newProfileEngine(mode,nil,nil,profile);if err!=nil{t.Fatal(err)}
  req:=httptest.NewRequest("GET","http://example.test/api/accounts/revision-date",nil)
  req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
  decision,err:=engine.Inspect(req)
  if err!=nil||decision.Status!=0||len(decision.RuleIDs)!=0{t.Fatalf("%s normal request generated attack event: %+v %v",mode,decision,err)}
  req=httptest.NewRequest("GET","http://example.test/?q=1%27%20OR%201%3D1--",nil)
  req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
  decision,err=engine.Inspect(req);if err!=nil{t.Fatal(err)}
  found:=false
  for _,id:=range decision.RuleIDs{
   if id>=900000&&id<902000{t.Fatalf("initialization rule leaked into attack: %d",id)}
   if id>=942000&&id<943000{found=true}
  }
  if !found||(mode==Detect&&decision.Status!=0)||(mode==Block&&decision.Status!=http.StatusForbidden){t.Fatalf("%s actual SQLi not preserved: %+v",mode,decision)}
  if decision.Score<5||decision.Threshold!=5||decision.ThresholdReached==nil||!*decision.ThresholdReached||decision.WouldBlock==nil||!*decision.WouldBlock||decision.Mode!=mode||len(decision.Matches)==0{t.Fatalf("%s missing actual diagnostics: %+v",mode,decision)}
 }
}

func TestRuleCatalogAndProfiles(t *testing.T) {
	files,err:=RuleCatalog();if err!=nil||len(files)<10{t.Fatalf("catalog %d: %v",len(files),err)}
	locked,optional:="",""
	for _,f:=range files{
		if f.Group==949&&f.Active&&f.Locked{locked=f.Name}
		if f.Group==942&&f.Active&&!f.Locked{optional=f.Name}
	}
	if locked==""||optional==""{t.Fatal("missing CRS groups")}
	s:=proxy.DefaultWAFProfiles()
	s.Profiles[0].DisabledFiles=[]string{locked}
	if ValidateWAFProfiles(s)==nil{t.Fatal("allowed disabling blocking evaluation")}
	s.Profiles[0].DisabledFiles=[]string{"../bad.conf"}
	if ValidateWAFProfiles(s)==nil{t.Fatal("unknown path accepted")}
	s.Profiles[0].DisabledFiles=[]string{optional}
	p:=s.Profiles[0]
	if err=ValidateWAFProfiles(s);err!=nil{t.Fatal(err)}
	enabled,err:=newProfileEngine(Detect,nil,nil,proxy.DefaultWAFProfile());if err!=nil{t.Fatal(err)}
	disabled,err:=newProfileEngine(Detect,nil,nil,p);if err!=nil{t.Fatal(err)}
	for _,tc:=range []struct{engine *Engine;want bool}{{enabled,true},{disabled,false}}{
		req:=httptest.NewRequest("GET","http://example.test/?q=1%27%20OR%201%3D1--",nil)
		req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
		d,err:=tc.engine.Inspect(req);if err!=nil{t.Fatal(err)}
		found:=false;for _,id:=range d.RuleIDs{if id>=942000&&id<943000{found=true}}
		if found!=tc.want{t.Fatalf("SQLi group expected %v, got %+v",tc.want,d)}
	}
}

func TestEveryOptionalRuleGroupCompiles(t *testing.T){
 files,err:=RuleCatalog();if err!=nil{t.Fatal(err)}
 for _,file:=range files{
  if file.Locked{continue}
  t.Run(file.Name,func(t *testing.T){
   p:=proxy.DefaultWAFProfile();p.DisabledFiles=[]string{file.Name}
   if _,err:=newProfileEngine(Detect,nil,nil,p);err!=nil{t.Fatal(err)}
  })
 }
}

func TestProfileBodyLimitAndWebDAV(t *testing.T){
	p:=proxy.DefaultWAFProfile();p.BodyLimitKiB=16;p.WebDAV=true;p.Paranoia=2;p.InboundThreshold=10
	e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
	r:=httptest.NewRequest("PUT","http://example.test/upload",strings.NewReader(strings.Repeat("a",16*1024+1)))
	r.Header.Set("Content-Type","application/octet-stream")
	d,err:=e.Inspect(r);if err!=nil||d.Status!=http.StatusRequestEntityTooLarge||d.Paranoia!=2{t.Fatalf("%+v %v",d,err)}
	directives,err:=profileDirectives(p);if err!=nil||!strings.Contains(directives,"tx.inbound_anomaly_score_threshold=10")||!strings.Contains(directives,"PROPFIND"){t.Fatalf("missing profile directives: %v",err)}
	p.Overflow="partial"
	e,err=newProfileEngine(Detect,nil,nil,p);if err!=nil{t.Fatal(err)}
	r=httptest.NewRequest("PUT","http://example.test/upload",strings.NewReader(strings.Repeat("a",16*1024+1)))
	r.Header.Set("Content-Type","application/octet-stream")
	r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
	d,err=e.Inspect(r);if err!=nil||!d.Partial||d.Status!=0{t.Fatalf("%+v %v",d,err)}
}

func TestTemporaryWAFBan(t *testing.T){
	p:=proxy.DefaultWAFProfile();p.BanHits=2
	b:=newWAFBanState(p);now:=time.Now()
	r:=httptest.NewRequest("GET","http://example.test/",nil);r.RemoteAddr="192.0.2.10:1234"
	ip:=netip.MustParseAddr("192.0.2.10")
	b.record(r,now);if b.blocked(ip,now){t.Fatal("banned too early")}
	b.record(r,now.Add(time.Second));if !b.blocked(ip,now.Add(2*time.Second)){t.Fatal("ban not applied")}
	if len(b.list(1,now.Add(2*time.Second)))!=1{t.Fatal("ban missing")}
	b.release(ip);if b.blocked(ip,now){t.Fatal("release failed")}
	b.record(r,now);b.record(r,now)
	if b.blocked(ip,now.Add(2*time.Hour)){t.Fatal("expired ban")}
	r.RemoteAddr="192.168.1.2:1234";b.record(r,now);b.record(r,now)
	if b.blocked(netip.MustParseAddr("192.168.1.2"),now){t.Fatal("private IP was banned")}
}

func TestUploadProfileElevenMiB(t *testing.T) {
 p:=proxy.DefaultWAFProfile()
 p.BodyLimitKiB=11*1024
 profiles:=proxy.WAFProfiles{DefaultID:p.ID,Profiles:[]proxy.WAFProfile{p}}
 if err:=ValidateWAFProfiles(profiles);err!=nil{t.Fatal(err)}
 e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 // A 10 MiB multipart file plus framing fits in the 11 MiB inspection limit.
 const boundary="FonuTestBoundary"
 body:="--"+boundary+"\r\nContent-Disposition: form-data; name=\"file\"; filename=\"image.png\"\r\nContent-Type: image/png\r\n\r\n"+strings.Repeat("a",10*1024*1024)+"\r\n--"+boundary+"--\r\n"
 r:=httptest.NewRequest("POST","http://example.test/upload",strings.NewReader(body))
 r.Header.Set("Content-Type","multipart/form-data; boundary="+boundary)
 r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
 d,err:=e.Inspect(r);if err!=nil||d.Status!=0||d.Partial{t.Fatalf("10 MiB multipart: %+v %v",d,err)}
 for _,unknown:=range []bool{false,true}{
  r:=httptest.NewRequest("POST","http://example.test/upload",strings.NewReader("field="+strings.Repeat("a",11*1024*1024+1)))
  r.Header.Set("Content-Type","application/x-www-form-urlencoded")
  r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  if unknown{r.ContentLength=-1;r.TransferEncoding=[]string{"chunked"}}
  d,err:=e.Inspect(r);if err!=nil||d.Status!=http.StatusRequestEntityTooLarge{t.Fatalf("unknown=%v decision=%+v err=%v",unknown,d,err)}
 }
 profiles.Profiles[0].BodyLimitKiB=proxy.MaxWAFBodyKiB+1
 if ValidateWAFProfiles(profiles)==nil{t.Fatal("accepted excessive inspection limit")}
}

func TestReadRuleFileUsesEmbeddedCatalog(t *testing.T) {
	files, err := RuleCatalog()
	if err != nil { t.Fatal(err) }
	for _, file := range files {
		data, err := ReadRuleFile(file.Name)
		if err != nil || int64(len(data)) != file.Size { t.Fatalf("%s size=%d want=%d err=%v", file.Name, len(data), file.Size, err) }
	}
	for _, name := range []string{"../crs-setup.conf.example", "@owasp_crs/REQUEST-901-INITIALIZATION.conf", "missing.conf", ""} {
		if _, err := ReadRuleFile(name); err == nil { t.Fatalf("accepted non-catalogued path %q", name) }
	}
}

func TestWAFDiagnosticPrivacyAndCorrelation(t *testing.T){
 rule:=routeRule()
 // Keep ordinary and explicitly whitelisted traffic separate; routeRule
 // otherwise enables a whitelist covering the entire test subnet.
 rule.Security=proxy.SecurityConfig{WAFMode:"detect",IPWhitelist:[]string{"192.0.2.8"},IPWhitelistWAF:"detect"}
 var decisions []Decision
 var access []logstore.AccessEntry
 opts:=CompileOptions{WAFProfiles:proxy.DefaultWAFProfiles(),Transport:memoryTransport{},OnDecision:func(_ proxy.Rule,_ *http.Request,d Decision){decisions=append(decisions,d)},OnAccess:func(e logstore.AccessEntry){access=append(access,e)}}
 snap,report:=Compile([]proxy.Rule{rule},opts);if !report.Ready{t.Fatalf("%+v",report)};defer snap.Discard()
 h:=snap.Handler(ListenerKey{"tcp4",18080})
 req:=whitelistRequest("192.0.2.7:1234","","/api/accounts/never-store-path?q=1%27%20OR%201%3D1--&token=never-store-token")
 req.Header.Set("Cookie","session=never-store-cookie")
 req.Header.Set("Authorization","Bearer never-store-authorization")
 w:=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=200||len(decisions)!=1||len(access)!=1{t.Fatalf("status=%d decisions=%d access=%d",w.Code,len(decisions),len(access))}
 d,a:=decisions[0],access[0]
 if len(d.RequestID)!=32||d.RequestID!=a.RequestID||!a.WAFInspected||!a.WAFHit||!a.WAFThresholdHit||!a.WAFWouldBlock||!a.WAFScoreKnown{t.Fatalf("correlation: %+v %+v",d,a)}
 raw,err:=json.Marshal(d);if err!=nil{t.Fatal(err)}
 if strings.Contains(string(raw),"never-store")||strings.Contains(string(raw),"1%27"){t.Fatal("sensitive input in diagnostic decision")}
 if path:=diagnosticPath(req);path!="/api/accounts/[已隐藏]"{t.Fatalf("unexpected redacted path %q",path)}
 if safeField("never-store-key")!="[已隐藏]"||safeField("Authorization")!="authorization"{t.Fatal("unsafe diagnostic field")}
 clean:=whitelistRequest("192.0.2.7:1234","","/api/sync")
 w=httptest.NewRecorder();h.ServeHTTP(w,clean)
 if w.Code!=200||len(access)!=2||!access[1].WAFInspected||access[1].WAFHit||access[1].RequestID!=""{t.Fatalf("clean inspection: %+v",access)}
 white:=whitelistRequest("192.0.2.8:1234","","/api/sync?q=1%27%20OR%201%3D1--")
 w=httptest.NewRecorder();h.ServeHTTP(w,white)
 if w.Code!=200||len(access)!=3||!access[2].WAFInspected||!access[2].WAFHit||!access[2].WAFThresholdHit||access[2].WAFWouldBlock||!access[2].WAFScoreKnown{t.Fatalf("whitelist inspection: %+v",access)}
 if last:=decisions[len(decisions)-1];!last.Whitelisted||last.RequestID!=access[2].RequestID{t.Fatalf("whitelist correlation: %+v",last)}
}

func TestCRSReportedVersionMatchesEmbeddedRules(t *testing.T){
 if "v"+CRSVersion!=crs.Version{t.Fatalf("reported CRS %s != embedded %s",CRSVersion,crs.Version)}
 data,err:=ReadRuleFile("REQUEST-942-APPLICATION-ATTACK-SQLI.conf");if err!=nil{t.Fatal(err)}
 if !strings.Contains(string(data),"OWASP_CRS/"+CRSVersion){t.Fatal("catalog does not match reported CRS")}
}

// Regression for upstream OWASP CRS issue #4349 / PR #4588. All requests
// are synthetic and stay inside the engine; never use a real session Cookie.
func TestCRSMongoDBCookieFalsePositive(t *testing.T){
 for _,mode:=range []Mode{Detect,Block}{
  engine,err:=newProfileEngine(mode,nil,nil,proxy.DefaultWAFProfile());if err!=nil{t.Fatal(err)}
  for _,tc:=range []struct{name,cookie string;want bool}{
   {"analytics-prefix",`analytics={"$initial":"test"}`,false},
   {"official-issue",`mp_123_mixpanel={"distinct_id":"test","$device_id":"test","$initial_referrer":"https://example.com"}`,false},
   {"plain-cookie","session=test-123",false},
   {"operator-control",`filter={"$in":["test"]}`,true},
  }{
   t.Run(string(mode)+"/"+tc.name,func(t *testing.T){
    req:=httptest.NewRequest("GET","http://example.test/api/accounts/revision-date",nil)
    req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*");req.Header.Set("Cookie",tc.cookie)
    d,err:=engine.Inspect(req);if err!=nil{t.Fatal(err)}
    hit:=false;for _,id:=range d.RuleIDs{if id==942290{hit=true}}
    if hit!=tc.want{t.Fatalf("942290 hit=%v expected=%v decision=%+v",hit,tc.want,d)}
    if mode==Detect&&d.Status!=0{t.Fatalf("detection-only rejected request: %+v",d)}
    if tc.want&&mode==Block&&d.Status!=http.StatusForbidden{t.Fatalf("expected block: %+v",d)}
    if !tc.want&&d.Status!=0{t.Fatalf("benign cookie blocked: %+v",d)}
   })
  }
 }
}

func TestCRSHTTPPolicyMethodCompatibility(t *testing.T){
 for _,compat:=range []bool{false,true}{
  p:=proxy.DefaultWAFProfile();p.HTTPPolicy=nil;p.WebDAV=compat
  e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
  for _,tc:=range []struct{method string;want bool}{{"GET",false},{"POST",false},{"PUT",!compat},{"PROPFIND",!compat},{"ET",true}}{
   r:=httptest.NewRequest(tc.method,"http://example.test/api/sync",nil)
   r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
   d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)}
   hit:=false;for _,id:=range d.RuleIDs{if id==911100{hit=true};if id==920430{t.Fatalf("HTTP version policy incorrectly rejected ordinary request: %+v",d)}}
   if hit!=tc.want||(tc.want&&d.Status!=http.StatusForbidden)||(!tc.want&&d.Status!=0){t.Fatalf("compat=%v method=%s: %+v",compat,tc.method,d)}
  }
 }
}

func TestWAFScopedFieldExclusion(t *testing.T){
 ex:=proxy.WAFException{Path:"/api/sync",RuleID:942290,Variable:"REQUEST_COOKIES",Field:"session"}
 e,err:=newProfileEngine(Detect,[]proxy.WAFException{ex},nil,proxy.DefaultWAFProfile());if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{path,cookie string;hit bool}{
  {"/api/sync","session=$in",false},
  {"/api/sync","other=$in",true},
  {"/api/other","session=$in",true},
  {"/api/%73ync","session=$in",true},
  {"/api/sync?q=%24in","session=$in",true},
 }{
  r:=httptest.NewRequest("GET","http://example.test"+tc.path,nil);r.Header.Set("Cookie",tc.cookie);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)};hit:=false;for _,id:=range d.RuleIDs{if id==942290{hit=true}}
  if hit!=tc.hit{t.Fatalf("path=%s hit=%v want=%v decision=%+v",tc.path,hit,tc.hit,d)}
 }
 for _,bad:=range []proxy.WAFException{{Path:"/api/sync",RuleID:942290,Field:"session"},{Path:"/api/sync",RuleID:942290,Variable:"REQUEST_COOKIES",Field:"a,b"},{Path:"/api/sync",RuleID:949110,Variable:"ARGS"},{Path:"/api/sync",RuleID:942290,Variable:"TX"}}{
  if proxy.ValidateWAFExceptions([]proxy.WAFException{bad})==nil{t.Fatalf("invalid exception accepted: %+v",bad)}
 }
}
func TestWAFIndependentParanoia(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.DetectionParanoia=2
 e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("GET","http://example.test/api/sync?q=hello",nil);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
 d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)}
 if d.Status!=0||d.Paranoia!=1||d.DetectionParanoia!=2||d.DetectionScore==nil||d.LevelScores==nil{t.Fatalf("dual paranoia diagnostics: %+v",d)}
 // 920451 is a PL2-only restricted header policy. It contributes to the
 // detection score while PL1 blocking remains unaffected.
 r=httptest.NewRequest("GET","http://example.test/api/sync",nil)
 r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*");r.Header.Set("Accept-Charset","utf-8")
 d,err=e.Inspect(r);if err!=nil{t.Fatal(err)}
 hit:=false;for _,id:=range d.RuleIDs{if id==920451{hit=true}}
 if !hit||d.Status!=0||d.Score>=5||d.DetectionScore==nil||*d.DetectionScore<5||d.LevelScores==nil||(*d.LevelScores)[1]<5{t.Fatalf("PL2-only detection: %+v",d)}
 p.Paranoia=2
 strict,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 d,err=strict.Inspect(r);if err!=nil||d.Status!=http.StatusForbidden{t.Fatalf("PL2 blocking: %+v %v",d,err)}
 p.Paranoia=1
 directives,err:=profileDirectives(p);if err!=nil||!strings.Contains(directives,"tx.blocking_paranoia_level=1")||!strings.Contains(directives,"tx.detection_paranoia_level=2"){t.Fatalf("invalid dual directives: %v",err)}
 p.Paranoia=3
 if _,err:=newProfileEngine(Block,nil,nil,p);err==nil{t.Fatal("detection PL below blocking PL accepted")}
}

func TestCatalogExceptionAndEngineKey(t *testing.T) {
 if err:=validateCatalogExceptions([]proxy.WAFException{{Path:"/api",RuleID:942290}});err!=nil{t.Fatal(err)}
 if err:=validateCatalogExceptions([]proxy.WAFException{{Path:"/api",RuleID:942999}});err==nil{t.Fatal("nonexistent rule accepted")}
 p:=proxy.DefaultWAFProfile();key:=wafEngineKey(Block,nil,nil,p)
 p.Name="renamed";p.ID="other";p.BanHits=5
 if key!=wafEngineKey(Block,nil,nil,p){t.Fatal("metadata caused recompilation")}
 p.InboundThreshold++
 if key==wafEngineKey(Block,nil,nil,p){t.Fatal("different thresholds reused engine")}
}

func TestHTTPPolicyPluginValidation(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.HTTPPolicy=&proxy.WAFHTTPPolicy{Methods:[]string{"PROPFIND"},ContentTypes:[]string{"text/plain"},Headers:[]string{"if"}}
 directives,err:=profileDirectives(p);if err!=nil{t.Fatal(err)}
 for _,want:=range []string{"plugin_allowed_methods_19998=|PROPFIND|","plugin_allowed_request_content_type_19998=|text/plain|"}{if !strings.Contains(directives,want){t.Fatalf("missing %s",want)}}
 if _,err:=newProfileEngine(Detect,nil,nil,p);err!=nil{t.Fatal(err)}
 p.HTTPPolicy.Methods=[]string{"GET'"};if _,err:=newProfileEngine(Detect,nil,nil,p);err==nil{t.Fatal("unsafe method accepted")}
}
func TestBanDecisionCategories(t *testing.T){
 for _,tc:=range []struct{reason string;ids []int;want bool}{{"inbound_threshold",[]int{942290,949110},true},{"inbound_threshold",[]int{911100,949110},false},{"request_parser",[]int{200003},false},{"custom_rule",[]int{100123},false},{"outbound_threshold",[]int{951100,959100},false}}{
  d:=Decision{Status:403,Reason:tc.reason,RuleIDs:tc.ids};if shouldCountWAFBan(d)!=tc.want{t.Fatalf("%+v",tc)}
  d.Whitelisted=true;if shouldCountWAFBan(d){t.Fatal("whitelist counted")}
 }
}
func BenchmarkWAFInspect(b *testing.B){
 e,err:=newProfileEngine(Detect,nil,nil,proxy.DefaultWAFProfile());if err!=nil{b.Fatal(err)}
 b.ReportAllocs();b.ResetTimer()
 for i:=0;i<b.N;i++{r:=httptest.NewRequest("GET","http://example.test/api/status",nil);r.Header.Set("Accept","*/*");r.Header.Set("User-Agent","Fonu-test");if _,err:=e.Inspect(r);err!=nil{b.Fatal(err)}}
}

func TestNativeProcessPartialMultipartReplay(t *testing.T){
 var body bytes.Buffer;mw:=multipart.NewWriter(&body)
 part,err:=mw.CreateFormFile("file","example.txt");if err!=nil{t.Fatal(err)}
 if _,err=io.WriteString(part,strings.Repeat("a",32*1024));err!=nil{t.Fatal(err)};if err=mw.Close();err!=nil{t.Fatal(err)}
 p:=proxy.DefaultWAFProfile();p.BodyLimitKiB=16;p.Overflow="partial"
 e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 for _,unknown:=range []bool{false,true}{
  r:=httptest.NewRequest("POST","http://example.test/upload",bytes.NewReader(body.Bytes()));r.Header.Set("Content-Type",mw.FormDataContentType());r.Header.Set("Accept","*/*");r.Header.Set("User-Agent","Fonu-test");if unknown{r.ContentLength=-1}
  d,err:=e.Inspect(r);if err!=nil||d.Status!=0||!d.Partial{t.Fatalf("multipart unknown=%v decision=%+v err=%v",unknown,d,err)}
  got,err:=io.ReadAll(r.Body);if err!=nil||!bytes.Equal(got,body.Bytes()){t.Fatal("upload replay changed")}
 }
}

func TestCatalogRejectsDisabledAndControlExceptions(t *testing.T){
 p:=proxy.DefaultWAFProfile();files,err:=RuleCatalog();if err!=nil{t.Fatal(err)}
 for _,f:=range files{if f.Group==942{p.DisabledFiles=[]string{f.Name};break}}
 if err:=validateProfileExceptions([]proxy.WAFException{{Path:"/api",RuleID:942290}},p);err==nil{t.Fatal("disabled rule exception accepted")}
 if err:=validateCatalogExceptions([]proxy.WAFException{{Path:"/api",RuleID:921011}});err==nil{t.Fatal("control rule exception accepted")}
 rules:=parseRuleMetadata("SecRule ARGS|!ARGS:secret|REQUEST_HEADERS \"@rx test\" \"id:942290,phase:2,pass\"",942)
 if len(rules)!=1||len(rules[0].Targets)!=2||rules[0].Targets[0]!="ARGS"{t.Fatalf("targets %+v",rules)}
}

func TestLegacyHTTPPolicyNormalization(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.WebDAV=true;p.HTTPPolicy=&proxy.WAFHTTPPolicy{Methods:[]string{"CUSTOM"}}
 want:=p.EffectiveHTTPPolicy();s:=proxy.WAFProfiles{DefaultID:p.ID,Profiles:[]proxy.WAFProfile{p}}
 s.NormalizeHTTPPolicies()
 got:=s.Profiles[0]
 if got.WebDAV||got.HTTPPolicy==nil||strings.Join(got.HTTPPolicy.Methods,",")!=strings.Join(want.Methods,",")||strings.Join(got.HTTPPolicy.Headers,",")!=strings.Join(want.Headers,",")||strings.Join(got.HTTPPolicy.ContentTypes,",")!=strings.Join(want.ContentTypes,","){t.Fatalf("normalization changed allowances: %+v",got)}
 if err:=ValidateWAFProfiles(s);err!=nil{t.Fatal(err)}
}

func TestAppMethodPolicyNarrowCompatibility(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.HTTPPolicy=&proxy.WAFHTTPPolicy{Methods:[]string{"PUT"}}
 e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 // Synthetic fixtures, not captured private requests.
 for _,tc:=range []struct{method,path string;want int}{
  {"GET","/static/index.css",0},{"GET","/api/accounts/revision-date",0},{"PUT","/api/sync",0},{"PROPFIND","/api/sync",403},
 }{
  r:=httptest.NewRequest(tc.method,"http://example.test"+tc.path,nil);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil||d.Status!=tc.want{t.Fatalf("%s %s: %+v %v",tc.method,tc.path,d,err)}
 }
}

func TestWAFMethodScopedExclusion(t *testing.T){
 ex:=proxy.WAFException{Path:"/api/sync",Method:"GET",RuleID:942290,Variable:"REQUEST_COOKIES",Field:"session"}
 e,err:=newProfileEngine(Detect,[]proxy.WAFException{ex},nil,proxy.DefaultWAFProfile());if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{method,path,cookie string;hit bool}{
  {"GET","/api/sync","session=$in",false},
  {"POST","/api/sync","session=$in",true},
  {"GET","/api/other","session=$in",true},
  {"GET","/api/%73ync","session=$in",true},
  {"GET","/api/sync","other=$in",true},
 }{
  r:=httptest.NewRequest(tc.method,"http://example.test"+tc.path,nil)
  r.Header.Set("Cookie",tc.cookie);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)}
  hit:=false;for _,id:=range d.RuleIDs{if id==942290{hit=true}}
  if hit!=tc.hit{t.Fatalf("method=%s path=%s hit=%v want=%v decision=%+v",tc.method,tc.path,hit,tc.hit,d)}
 }
 for _,method:=range []string{"get","GET POST","GET,POST","*","GET\""}{
  bad:=ex;bad.Method=method
  if proxy.ValidateWAFExceptions([]proxy.WAFException{bad})==nil{t.Fatalf("invalid method accepted: %q",method)}
 }
}
