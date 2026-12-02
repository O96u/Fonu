package nativegateway

import (
 "io"
 "context"
 "errors"
 "time"
 "net/http"
 "net/http/httptest"
 "net/url"
 "strings"
 "testing"

 "github.com/fonu/fonu/internal/proxy"
)

type responseFixtureTransport struct{body,media string;length int64}
func(t responseFixtureTransport)RoundTrip(r *http.Request)(*http.Response,error){
 return &http.Response{StatusCode:200,Status:"200 OK",Proto:"HTTP/1.1",Header:http.Header{"Content-Type":[]string{t.media}},Body:io.NopCloser(strings.NewReader(t.body)),ContentLength:t.length,Request:r},nil
}
func TestResponseInspectionOptInAndStreaming(t *testing.T){
 target,_:=url.Parse("http://upstream.test")
 for _,tc:=range []struct{enabled bool;media string;length int64;want string}{{false,"text/plain",2,""},{true,"text/plain",2,"complete"},{true,"text/event-stream",-1,"headers_only"},{true,"application/octet-stream",2,"headers_only"}}{
  p:=proxy.DefaultWAFProfile();p.ResponseInspection=tc.enabled
  engine,err:=newProfileEngine(Detect,nil,nil,p);if err!=nil{t.Fatal(err)}
  var got Decision;calls:=0
  h:=NewProxy(target,engine,func(_ *http.Request,d Decision){got=d;calls++},responseFixtureTransport{"ok",tc.media,tc.length})
  r:=httptest.NewRequest(http.MethodGet,"http://example.test/",nil);r.Header.Set("Accept","*/*");r.Header.Set("User-Agent","Fonu-test")
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=200||w.Body.String()!="ok"||calls!=1||got.ResponseState!=tc.want{t.Fatalf("response state=%q status=%d calls=%d body=%q want=%q",got.ResponseState,w.Code,calls,w.Body.String(),tc.want)}
 }
}
func TestResponseBodyEligibility(t *testing.T){
 for _,tc:=range []struct{media string;size int64;want bool}{{"text/plain",1,true},{"text/html; charset=utf-8",256*1024,true},{"text/xml",256*1024+1,false},{"text/plain",-1,false},{"text/event-stream",20,false},{"application/octet-stream",20,false}}{
  resp:=&http.Response{StatusCode:200,Header:http.Header{"Content-Type":[]string{tc.media}},ContentLength:tc.size,Body:io.NopCloser(strings.NewReader(""))}
  if responseBodyEligible(resp)!=tc.want{t.Fatalf("%+v",tc)}
  resp.Header.Set("Content-Disposition","attachment");if responseBodyEligible(resp){t.Fatal("attachment buffered")}
 }
}

func BenchmarkWAFBoundedResponse(b *testing.B){
 p:=proxy.DefaultWAFProfile();p.ResponseInspection=true
 engine,err:=newProfileEngine(Detect,nil,nil,p);if err!=nil{b.Fatal(err)}
 target,_:=url.Parse("http://upstream.test")
 body:=strings.Repeat("a",16*1024)
 h:=NewProxy(target,engine,nil,responseFixtureTransport{body,"text/plain",int64(len(body))})
 b.ReportAllocs();b.ResetTimer()
 for i:=0;i<b.N;i++{r:=httptest.NewRequest("GET","http://example.test/",nil);r.Header.Set("Accept","*/*");r.Header.Set("User-Agent","Fonu-test");w:=httptest.NewRecorder();h.ServeHTTP(w,r);if w.Code!=200{b.Fatal(w.Code)}}
}

type stalledResponseBody struct{closed chan struct{}}
func(b *stalledResponseBody)Read([]byte)(int,error){<-b.closed;return 0,io.ErrClosedPipe}
func(b *stalledResponseBody)Close()error{close(b.closed);return nil}
func TestResponseInspectionBodyDeadline(t *testing.T){
 b:=&stalledResponseBody{closed:make(chan struct{})}
 if _,err:=readInspectionBody(b,10*time.Millisecond);!errors.Is(err,context.DeadlineExceeded){t.Fatalf("expected deadline, got %v",err)}
}
func TestResponseAdmissionPreservesRequestSlots(t *testing.T){
 p:=proxy.DefaultWAFProfile();p.ResponseInspection=true
 e,err:=newProfileEngine(Detect,nil,nil,p);if err!=nil{t.Fatal(err)}
 for i:=0;i<cap(wafResponseSlots);i++{wafResponseSlots<-struct{}{}}
 defer func(){for i:=0;i<cap(wafResponseSlots);i++{<-wafResponseSlots}}()
 r:=httptest.NewRequest("GET","http://example.test/",nil)
 if _,err=e.inspect(r,&responseInspection{});!errors.Is(err,errWAFCapacity){t.Fatalf("response admitted: %v",err)}
 if _,err=e.Inspect(r);err!=nil{t.Fatalf("request-only denied: %v",err)}
}
