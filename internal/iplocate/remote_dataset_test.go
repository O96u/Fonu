package iplocate

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "testing"

 "github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/proxy"
)

func TestRemoteDatasetValidationAndPersistence(t *testing.T){
 payload:=DatasetPayload{Version:"test-1",Rows:[]DatasetRow{
  {CIDR:"192.0.2.0/25",Country:"中国",Province:"四川省",City:"成都市",District:"武侯区",ISP:"电信"},
  {CIDR:"192.0.2.128/25",Country:"中国",Province:"四川省",City:"成都市",District:"锦江区",ISP:"联通"},
  {CIDR:"2001:db8::/32",Country:"中国",Province:"四川省",City:"成都市",ISP:"电信"},
 }}
 fail:=false
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="GET"||r.Header.Get("Authorization")!="Bearer test-token"{t.Error("wrong provider request");w.WriteHeader(401);return}
  if fail{w.WriteHeader(503);return}
  _=json.NewEncoder(w).Encode(payload)
 }))
 defer server.Close()
 cfg:=config.Config{DataDir:t.TempDir()}
 s:=New(cfg)
 input:=DatasetConfig{URL:server.URL,Token:"test-token"}
 d,err:=s.FetchDataset(context.Background(),input);if err!=nil{t.Fatal(err)}
 if s.RemoteDataset()!=nil{t.Fatal("test activated provider")}
 if st:=d.Status();st.IPv4!=2||st.IPv6!=1||!st.DistrictV4||st.DistrictV6||!st.HasToken{t.Fatalf("bad capabilities: %+v",st)}
 if r:=d.Lookup("192.0.2.1");r.District!="武侯区"{t.Fatalf("bad lookup %+v",r)}
 p:=proxy.RegionPolicy{Mode:"allow",Regions:[]proxy.RegionMatch{{Province:"四川",City:"成都市",District:"武侯区",ISP:"电信"}}}
 rows,err:=d.Generate(context.Background(),p);if err!=nil||len(rows)!=1||rows[0].String()!="192.0.2.0/25"{t.Fatalf("bad policy %v %v",rows,err)}
 if err=s.CommitRemoteDataset(d);err!=nil{t.Fatal(err)}
 info,err:=os.Stat(s.datasetPath());if err!=nil||info.Mode().Perm()!=0600{t.Fatal("snapshot permissions")}
 fail=true
 if _,err=s.FetchDataset(context.Background(),DatasetConfig{URL:server.URL});err==nil{t.Fatal("failed update accepted")}
 restarted:=New(cfg);if restarted.RemoteDataset()==nil||restarted.RemoteDataset().Lookup("192.0.2.1").District!="武侯区"{t.Fatal("last good snapshot lost")}
 if err=restarted.CommitRemoteDataset(nil);err!=nil{t.Fatal(err)}
 if New(cfg).RemoteDataset()!=nil{t.Fatal("builtin reset failed")}
}
func TestRemoteDatasetRejectsOverlaps(t *testing.T){
 for _,cidr:=range []string{"192.0.2.1/24","192.0.2.0/25","invalid"}{
  file:=datasetFile{Config:DatasetConfig{URL:"https://example.test"},Data:DatasetPayload{Version:"test",Rows:[]DatasetRow{{CIDR:"192.0.2.0/24",Country:"中国"},{CIDR:cidr,Country:"中国"}}}}
  if _,err:=validateDataset(file);err==nil{t.Fatalf("invalid or overlapping CIDR accepted: %s",cidr)}
 }
}
