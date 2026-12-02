package iplocate

import (
 "context"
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
 cfg:=config.Config{DataDir:t.TempDir()}
 s:=New(cfg)
 if _,err:=s.FetchDataset(context.Background(),DatasetConfig{Kind:"local_cidr",LocalData:&payload});err==nil{t.Fatal("country-only source accepted regional data")}
 input:=DatasetConfig{Kind:"local",LocalData:&payload}
 d,err:=s.FetchDataset(context.Background(),input);if err!=nil{t.Fatal(err)}
 if s.RemoteDataset()!=nil{t.Fatal("test activated provider")}
 if st:=d.Status();st.IPv4!=2||st.IPv6!=1||!st.DistrictV4||st.DistrictV6||st.HasToken{t.Fatalf("bad capabilities: %+v",st)}
 if r:=d.Lookup("192.0.2.1");r.District!="武侯区"{t.Fatalf("bad lookup %+v",r)}
 p:=proxy.RegionPolicy{Mode:"allow",Regions:[]proxy.RegionMatch{{Province:"四川",City:"成都市",District:"武侯区",ISP:"电信"}}}
 rows,err:=d.Generate(context.Background(),p);if err!=nil||len(rows)!=1||rows[0].String()!="192.0.2.0/25"{t.Fatalf("bad policy %v %v",rows,err)}
 if err=s.CommitRemoteDataset(d);err!=nil{t.Fatal(err)}
 info,err:=os.Stat(s.datasetPath());if err!=nil||info.Mode().Perm()!=0600{t.Fatal("snapshot permissions")}
 if _,err=s.FetchDataset(context.Background(),DatasetConfig{URL:"https://example.test"});err==nil{t.Fatal("retired online source accepted")}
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

func TestLegacySnapshotReadOnly(t *testing.T){
 s:=New(config.Config{DataDir:t.TempDir()})
 file:=datasetFile{Config:DatasetConfig{URL:"https://example.test",Token:"legacy"},Data:DatasetPayload{Version:"legacy",Rows:[]DatasetRow{{CIDR:"192.0.2.0/24",Country:"中国"}}}}
 d,err:=validateDataset(file);if err!=nil{t.Fatal(err)}
 if err=s.CommitRemoteDataset(d);err!=nil{t.Fatal(err)}
 restored:=New(s.cfg);if restored.RemoteDataset()==nil{t.Fatal("legacy snapshot unavailable")}
 if _,err=restored.FetchDataset(context.Background(),file.Config);err==nil{t.Fatal("legacy network refresh permitted")}
}
