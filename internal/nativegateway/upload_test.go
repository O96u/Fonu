package nativegateway
import("io";"strings";"net/http/httptest";"testing";"github.com/fonu/fonu/internal/proxy")
func TestExplicitLargeBodyPath(t *testing.T){
 e,err:=newConfiguredEngine(Block,nil,[]string{"/upload"});if err!=nil{t.Fatal(err)}
 body:="field="+strings.Repeat("a",BodyLimit+20)
 for _,tc:=range []struct{method,path string;status int}{{"POST","/upload",0},{"PUT","/upload",0},{"PATCH","/upload",0},{"DELETE","/upload",413},{"POST","/upload/other",413},{"POST","/%75pload",413},{"GET","/upload",413}}{
  r:=httptest.NewRequest(tc.method,"http://example.test"+tc.path,strings.NewReader(body))
  r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil||d.Status!=tc.status||!d.Partial{t.Fatalf("%+v: %+v %v",tc,d,err)}
  if tc.status==0{got,err:=io.ReadAll(r.Body);if err!=nil||string(got)!=body{t.Fatal("body changed")}}
 }
 r:=httptest.NewRequest("POST","http://example.test/upload?q=1%27%20OR%201%3D1--",strings.NewReader(body));r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*");r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 d,err:=e.Inspect(r);if err!=nil||d.Status!=403{t.Fatalf("query not blocked: %+v %v",d,err)}
}

func TestExplicitDAVMethodException(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.HTTPPolicy=nil
 e,err:=newProfileEngine(Block,[]proxy.WAFException{{Path:"/dav",RuleID:911100}},[]string{"/dav"},p);if err!=nil{t.Fatal(err)}
 body:="field="+strings.Repeat("a",BodyLimit+20)
 for _,tc:=range []struct{path,contentType string;status int}{{"/dav","application/x-www-form-urlencoded",0},{"/dav","application/octet-stream",403},{"/other","application/x-www-form-urlencoded",413}}{
  r:=httptest.NewRequest("PUT","http://example.test"+tc.path,strings.NewReader(body));r.Header.Set("Content-Type",tc.contentType);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil||d.Status!=tc.status||!d.Partial{t.Fatalf("%+v %+v %v",tc,d,err)}
  if tc.contentType=="application/octet-stream"{found:=false;for _,id:=range d.RuleIDs{if id==920420{found=true}};if !found{t.Fatalf("content type policy not recorded: %+v",d)}}
 }
}

// A binary DAV upload requires its own explicitly scoped media-type exception.
func TestExplicitDAVBinaryUpload(t *testing.T) {
 p:=proxy.DefaultWAFProfile();p.HTTPPolicy=nil
 e,err:=newProfileEngine(Block,[]proxy.WAFException{{Path:"/dav",RuleID:911100},{Path:"/dav",RuleID:920420}},[]string{"/dav"},p)
 if err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{path string;status int}{{"/dav",0},{"/other",403}}{
  r:=httptest.NewRequest("PUT","http://example.test"+tc.path,strings.NewReader("binary body"))
  r.Header.Set("Content-Type","application/octet-stream");r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r);if err!=nil||d.Status!=tc.status{t.Fatalf("%+v %+v %v",tc,d,err)}
 }
}
