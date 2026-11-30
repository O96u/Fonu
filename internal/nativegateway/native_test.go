package nativegateway

import (
 "io"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"
)

func TestNativeSelfTest(t *testing.T){
 r,err:=NewPreview(nil).SelfTest()
 if err!=nil||!r.Passed{t.Fatalf("self-test: %+v, %v",r,err)}
}
func TestProxyForwardsBodyAndSanitizesHeaders(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  body,_:=io.ReadAll(r.Body)
  if string(body)!="hello"||r.URL.Path!="/base/test"||r.URL.RawQuery!="q=1"{t.Errorf("unexpected request: %s %s",r.URL,body)}
  if r.Header.Get("X-Fonu-Preview-Token")!=""||r.Header.Get("CF-Connecting-IP")!=""||strings.Contains(r.Header.Get("X-Forwarded-For"),"192.0.2.99"){t.Error("spoofed headers forwarded")}
  w.WriteHeader(204)
 }))
 defer upstream.Close()
 target,_:=url.Parse(upstream.URL+"/base")
 r:=httptest.NewRequest("POST","http://preview.test/test?q=1",strings.NewReader("hello"))
 r.Header.Set("X-Forwarded-For","192.0.2.99");r.Header.Set("CF-Connecting-IP","192.0.2.99");r.Header.Set("X-Fonu-Preview-Token","secret")
 w:=httptest.NewRecorder()
 NewProxy(target,nil,nil,nil).ServeHTTP(w,r)
 if w.Code!=204{t.Fatalf("status=%d",w.Code)}
}
func TestPreviewLoopbackAndToken(t *testing.T){
 token:=strings.Repeat("x",32)
 for _,addr:=range []string{"0.0.0.0:18081","[::]:18081","localhost:18081"}{
  if _,err:=validatePreview(addr,"http://127.0.0.1:18082",token);err==nil{t.Fatalf("accepted %s",addr)}
 }
 if _,err:=validatePreview("127.0.0.1:18081","http://192.0.2.1:18082",token);err==nil{t.Fatal("accepted remote upstream")}
 h:=protectedPreview(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Header.Get("X-Fonu-Preview-Token")!=""{t.Error("token forwarded")};w.WriteHeader(204)}),"127.0.0.1:18081",token)
 for _,tc:=range []struct{host,token string;status int}{{"evil.test",token,403},{"127.0.0.1:18081","",403},{"127.0.0.1:18081",token,204}}{
  r:=httptest.NewRequest("GET","http://"+tc.host+"/",nil);r.Header.Set("X-Fonu-Preview-Token",tc.token)
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=tc.status{t.Fatalf("%+v got %d",tc,w.Code)}
 }
}
func TestBodyLimitAndReplay(t *testing.T){
 p:=NewPreview(nil)
 for _,mode:=range []Mode{Detect,Block}{
  e,err:=p.engines.Get(mode);if err!=nil{t.Fatal(err)}
  body:="field="+strings.Repeat("a",BodyLimit+20)
  r:=httptest.NewRequest("POST","http://example.test/",strings.NewReader(body))
  r.Header.Set("Content-Type","application/x-www-form-urlencoded");r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
  d,err:=e.Inspect(r)
  if err!=nil||!d.Partial{t.Fatalf("%s %+v %v",mode,d,err)}
  if mode==Block{if d.Status!=413{t.Fatalf("expected 413: %+v",d)}}else{
   got,err:=io.ReadAll(r.Body);if err!=nil||string(got)!=body||d.Status!=0{t.Fatal("detect mode changed original request")}
  }
 }
}

func TestUnknownLengthBlockBody(t *testing.T){
 e,err:=NewEngine(Block);if err!=nil{t.Fatal(err)}
 r:=httptest.NewRequest("POST","http://example.test/",strings.NewReader("field="+strings.Repeat("a",BodyLimit+1)))
 r.ContentLength=-1
 r.TransferEncoding=[]string{"chunked"}
 r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
 d,err:=e.Inspect(r)
 if err!=nil||d.Status!=413||!d.Partial{t.Fatalf("%+v %v",d,err)}
}
