package nativegateway

import (
 "net/http/httptest"
 "testing"
 "github.com/fonu/fonu/internal/proxy"
)
func TestConfiguredWAFModeAndExactException(t *testing.T){
 r:=routeRule();r.Security.WAFMode="block"
 r.Security.WAFExceptions=[]proxy.WAFException{{Path:"/api/test",RuleID:942100}}
 s,report:=Compile([]proxy.Rule{r},CompileOptions{WAFDefaultMode:"detect",Transport:memoryTransport{}})
 if !report.Ready||report.WAFBlock!=1{t.Fatalf("%+v",report)}
 // Observe real engine decision metadata to check exact exclusion, rather
 // than assume excluding one rule allows a request (other rules may match).
 e,err:=newEngine(Block,r.Security.WAFExceptions);if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{path string;excluded bool}{{"/api/test",true},{"/api/test/other",false},{"/api/%74est",false}}{
  req:=httptest.NewRequest("GET","http://example.test"+tc.path+"?q=1%27%20OR%201%3D1--",nil)
  req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
  d,err:=e.Inspect(req);if err!=nil{t.Fatal(err)}
  for _,id:=range d.RuleIDs{if tc.excluded&&id==942100{t.Fatalf("excluded rule matched %+v",d)}}
  if !tc.excluded&&len(d.RuleIDs)==0{t.Fatalf("expected rule match %s",tc.path)}
 }
 _=s
 r.Security.WAFMode="off"
 if _,report=Compile([]proxy.Rule{r},CompileOptions{WAFDefaultMode:"block"});!report.Ready||report.WAFOff!=1{t.Fatalf("%+v",report)}
 r.Security.WAFExceptions=[]proxy.WAFException{{Path:"/api/test",RuleID:949110}}
 if _,report=Compile([]proxy.Rule{r},CompileOptions{WAFDefaultMode:"block"});report.Ready{t.Fatal("blocking evaluation exclusion accepted")}
}
