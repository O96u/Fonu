package publicip
import(
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"
 "sync/atomic"
)
func TestConcurrentHTTPProbeCancelsSlowSource(t *testing.T){
 slow:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){<-r.Context().Done()}));defer slow.Close()
 fast:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte("8.8.8.8"))}));defer fast.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 ip,host,err:=probeHTTP(ctx,[]string{slow.URL,fast.URL},false,"system")
 if err!=nil||ip!="8.8.8.8"||host==""{t.Fatalf("race failed: %s %s %v",ip,host,err)}
}
func TestHTTPProbeRetriesAndRejectsReserved(t *testing.T){
 var calls atomic.Int32
 s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if calls.Add(1)==1{_,_=w.Write([]byte("100.64.0.1"));return};_,_=w.Write([]byte("8.8.4.4"))
 }));defer s.Close()
 ip,_,err:=probeHTTP(context.Background(),[]string{s.URL},false,"system")
 if err!=nil||ip!="8.8.4.4"||calls.Load()!=2{t.Fatalf("retry: %s %v calls=%d",ip,err,calls.Load())}
}
