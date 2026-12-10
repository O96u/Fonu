package nativegateway

import (
 "net/http"
 "net/http/httptest"
 "testing"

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
