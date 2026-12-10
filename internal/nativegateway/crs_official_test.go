package nativegateway

import (
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "github.com/fonu/fonu/internal/proxy"
 "go.yaml.in/yaml/v3"
)

// The fixtures are verbatim from OWASP CRS v4.31.0 (Apache-2.0).
// This subset exercises Fonu's actual request processing in DetectionOnly,
// not a second separately configured WAF, and compares upstream rule IDs.
// No network requests are made. go-ftw raw/response tests are out of scope.
func TestOfficialCRSRequestFixtures(t *testing.T){
 type fixture struct{
  RuleID int `yaml:"rule_id"`
  Tests []struct{
   ID int `yaml:"test_id"`
   Stages []struct{
    Input struct{
     Method string
     URI string
     Version string
     Data string
     Headers map[string]string
    }
    Output struct{Log struct{Expect []int `yaml:"expect_ids"`;Absent []int `yaml:"no_expect_ids"`}}
   }
  }
 }
 // Official fixtures exercise the unmodified upstream HTTP method policy.
 p:=proxy.DefaultWAFProfile();p.HTTPPolicy=nil
 e,err:=newProfileEngine(Detect,nil,nil,p);if err!=nil{t.Fatal(err)}
 for _,name:=range []string{"911100","942290","901370"}{
  data,err:=os.ReadFile(filepath.Join("testdata","crs-4.31.0",name+".yaml"));if err!=nil{t.Fatal(err)}
  var f fixture;if err=yaml.Unmarshal(data,&f);err!=nil{t.Fatal(err)}
  if len(f.Tests)==0{t.Fatal("empty official fixture",name)}
  for _,tc:=range f.Tests{for i,stage:=range tc.Stages{t.Run(fmt.Sprintf("%d/%d/%d",f.RuleID,tc.ID,i),func(t *testing.T){
   in:=stage.Input
   if in.URI==""||in.Version==""{t.Fatal("unsupported fixture shape")}
   method:=in.Method;if method==""{method="GET"}
   r:=httptest.NewRequest(method,"http://localhost"+in.URI,strings.NewReader(in.Data))
   major,minor,ok:=http.ParseHTTPVersion(in.Version);if !ok{t.Fatal("unsupported HTTP version")};r.Proto=in.Version;r.ProtoMajor=major;r.ProtoMinor=minor
   for k,v:=range in.Headers{if strings.EqualFold(k,"Host"){r.Host=v}else{r.Header.Set(k,v)}}
   d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)}
   if d.Status!=0{t.Fatalf("DetectionOnly returned %d",d.Status)}
   ids:=map[int]bool{};for _,id:=range d.RuleIDs{ids[id]=true}
   checks:=stage.Output.Log
   if len(checks.Expect)+len(checks.Absent)==0{t.Fatal("no supported rule assertions")}
   for _,id:=range checks.Expect{if !ids[id]{t.Errorf("missing rule %d; got %v",id,d.RuleIDs)}}
   for _,id:=range checks.Absent{if ids[id]{t.Errorf("unexpected rule %d; got %v",id,d.RuleIDs)}}
  })}}
 }
}
