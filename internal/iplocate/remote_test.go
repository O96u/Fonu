package iplocate

import(
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "testing"
)
func TestRemoteBatchDistrictAndPrivateFiltering(t *testing.T){
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  var ips []string
  if err:=json.NewDecoder(r.Body).Decode(&ips);err!=nil||len(ips)!=2{t.Errorf("sent IPs: %v, %v",ips,err)}
  _=json.NewEncoder(w).Encode([]remoteBatchItem{
   {Status:"success",Query:"223.5.5.5",Country:"China",RegionName:"四川省",City:"成都市",District:"武侯区"},
   {Status:"success",Query:"2606:4700:4700::1111",Country:"United States"},
   {Status:"success",Query:"8.8.8.8",Country:"United States"},
  })
 }))
 defer srv.Close()
 got,err:=QueryRemote(context.Background(),srv.URL,[]string{"223.5.5.5","2606:4700:4700::1111","192.168.1.1"})
 if err!=nil||len(got)!=2||got["223.5.5.5"].Label!="中国 · 四川省 · 成都市 · 武侯区"||got["2606:4700:4700::1111"].Label!="美国"{t.Fatalf("%+v %v",got,err)}
}
func TestRemoteModeCacheIsolation(t *testing.T){
 a:=RemoteOptions{Enabled:true,URL:"http://a.example/batch"}
 b:=RemoteOptions{Enabled:true,URL:"http://b.example/batch"}
 if a.CacheKey("1.1.1.1")==b.CacheKey("1.1.1.1")||a.CacheKey("1.1.1.1")== (RemoteOptions{}).CacheKey("1.1.1.1"){t.Fatal("cache namespace collision")}
}
