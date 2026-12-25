package nativegateway

import (
 "net/http"
 "net/http/httptest"
 "testing"
 "strings"
 "slices"

 "github.com/fonu/fonu/internal/proxy"
)

func TestRecommendedRESTMethods(t *testing.T){
 p:=proxy.DefaultWAFProfile()
 e,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 for _,method:=range []string{"PUT","PATCH","DELETE"}{
  r:=httptest.NewRequest(method,"http://example.test/api/items/123",nil)
  r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil||d.Status!=0{t.Fatalf("%s: %+v %v",method,d,err)}
 }
 r:=httptest.NewRequest("TRACE","http://example.test/api/items",nil)
 r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
 d,err:=e.Inspect(r);if err!=nil||d.Status!=http.StatusForbidden{t.Fatalf("unexpected TRACE: %+v %v",d,err)}
}

func TestScopedDetectOnlyRuleKeepsDiagnostics(t *testing.T){
 p:=proxy.DefaultWAFProfile()
 original,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 p.DetectOnlyRules=[]int{930130}
 tuned,err:=newProfileEngine(Block,nil,nil,p);if err!=nil{t.Fatal(err)}
 inspect:=func(e *Engine,path string)Decision{
  r:=httptest.NewRequest("GET","http://example.test"+path,nil);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)};return d
 }
 base:=inspect(original,"/.git/config")
 next:=inspect(tuned,"/.git/config")
 found:=false;for _,id:=range next.RuleIDs{if id==930130{found=true}}
 if !found||base.Score<5||next.Score!=base.Score-5||next.DetectionScore==nil||*next.DetectionScore<base.Score{t.Fatalf("score override lost detection or incorrect delta: original=%+v tuned=%+v",base,next)}
 d:=inspect(tuned,"/?q=1%27%20OR%201%3D1--")
 if d.Status!=http.StatusForbidden||d.Score<5{t.Fatalf("unrelated SQLi protection weakened: %+v",d)}
 p.DetectOnlyRules=[]int{949110}
 if _,err=newProfileEngine(Block,nil,nil,p);err==nil{t.Fatal("evaluation override allowed")}
}
func TestDetectOnlyDoesNotTriggerBanByItself(t *testing.T){
 d:=Decision{Status:http.StatusForbidden,Reason:"inbound_threshold",RuleIDs:[]int{930130,911100,949110}}
 if shouldCountWAFBan(d,930130){t.Fatal("observe-only match counted as blocking attack")}
 d.RuleIDs=append(d.RuleIDs,942100)
 if !shouldCountWAFBan(d,930130){t.Fatal("unrelated attack no longer counts")}
}

func TestMediaRouteScoring(t *testing.T) {
 ex:=proxy.WAFException{Path:"/config.json/api/v1/**",RuleID:930130,Method:"GET",Variable:"REQUEST_FILENAME"}
 e,err:=newEngine(Block,[]proxy.WAFException{ex})
 if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{method,path string; observe bool}{
  {"GET","/config.json/api/v1/items/123",true},
  {"GET","/config.json/api/v1/items?limit=2",true},
  {"POST","/config.json/api/v1/items",false},
  {"GET","/config.json/api/v10/items",false},
  {"GET","/config.json/api/v1/.git/config",false},
  {"GET","/config.json/api/v1/%69tems",false},
  {"GET","/config.json/api/v1/items/../admin",false},
  {"GET","/config.json/api/v1/items?q=1%27%20OR%201%3D1--",false},
 }{
  r:=httptest.NewRequest(tc.method,tc.path,nil)
  r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r)
  if tc.observe{
   found:=false
   for _,m:=range d.Matches{if m.RuleID==930130&&len(m.Targets)>0&&m.Targets[0].Tag!=""{found=true}}
   if !found{t.Fatal("missing path tag")}
  }
  if err!=nil||tc.observe&&(d.Status!=0||d.Score!=0||d.DetectionScore==nil||*d.DetectionScore!=5)||!tc.observe&&(d.Status!=403||d.Score<5){t.Errorf("%+v: %+v %v",tc,d,err)}
 }
 for _,path:=range []string{"/**","/api/v1/**","/a/b/../**","/a/b/c//**","/a/b/*/**"}{
  ex.Path=path
  if proxy.ValidateWAFExceptions([]proxy.WAFException{ex})==nil{t.Error(path)}
 }
}

func TestApplicationFieldScope(t *testing.T) {
 field:=func(path,method,name string,id int)proxy.WAFException{
  return proxy.WAFException{Exact:true,Path:path,Method:method,Variable:"ARGS",Field:name,RuleID:id}
 }
 ex:=[]proxy.WAFException{
  field("/api/v1/example","GET","source",930120),
  field("/api/v1/example","GET","source",931100),
  field("/api/send","POST","json.payload.referrer",931100),
  field("/api/send","POST","json.payload.url",932235),
  field("/","POST","json.url",932260),
 }
 for _,n:=range []int{0,1,len(ex)}{
  e,err:=newEngine(Detect,ex[:n])
  if err!=nil{t.Fatal(err)}
  for _,tc:=range []struct{path,body string; scoped bool}{
   {"/api/v1/example?source=http://192.0.2.1/etc/passwd","",true},
   {"/api/v1/example?other=http://192.0.2.1/etc/passwd","",false},
   {"/api/send",`{"payload":{"referrer":"http://192.0.2.1/"}}`,true},
   {"/api/other",`{"payload":{"referrer":"http://192.0.2.1/"}}`,false},
  }{
   method:="GET";if tc.body!=""{method="POST"}
   r:=httptest.NewRequest(method,tc.path,strings.NewReader(tc.body))
   r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
   if tc.body!=""{r.Header.Set("Content-Type","application/json")}
   d,err:=e.Inspect(r)
   if err!=nil||slices.Contains(d.RuleIDs,931100)!=(n<len(ex)||!tc.scoped)||tc.body==""&&slices.Contains(d.RuleIDs,930120)!=(n==0||!tc.scoped){
    t.Errorf("exceptions=%d path=%s rules=%v err=%v",n,tc.path,d.RuleIDs,err)
   }
  }
 }
}
