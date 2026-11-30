package ddns
import(
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)
func TestBaiduCloudUpdateDefaultRecord(t *testing.T){
 var updated bool
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if !strings.HasPrefix(r.Header.Get("Authorization"),"bce-auth-v1/ak/"){t.Error("missing signature")}
  switch r.Method{
  case "GET": if r.URL.Query().Get("rr")!="www"{t.Error("missing host")};w.Write([]byte(`{"records":[{"id":"r1","rr":"www","type":"A","value":"192.0.2.1","ttl":600,"line":"default","status":"running"},{"id":"r2","rr":"www","type":"A","value":"192.0.2.3","line":"ct"}]}`))
  case "PUT":var b baiduRecord;if err:=json.NewDecoder(r.Body).Decode(&b);err!=nil||b.Value!="192.0.2.2"||b.TTL!=600||!strings.HasSuffix(r.URL.Path,"/r1"){t.Errorf("unexpected update %+v %s %v",b,r.URL.Path,err)};updated=true
  default:t.Errorf("unexpected method %s",r.Method)
  }
 }))
 defer srv.Close()
 b:=NewBaiduCloud();b.endpoint=srv.URL
 c:=Credentials{Provider:"baiducloud",Token:"ak",Secret:"sk"}
 if err:=b.UpdateRecord(context.Background(),c,"example.com","www","A","192.0.2.2");err!=nil||!updated{t.Fatalf("update=%v err=%v",updated,err)}
}
