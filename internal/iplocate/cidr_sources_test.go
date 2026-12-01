package iplocate
import (
 "context"
 "fmt"
 "strings"
 "testing"
 "github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/proxy"
)
func TestLocalCIDRCountryOnlyAndPreview(t *testing.T){
 ctx:=context.Background()
 c,err:=ReadLocalCIDR(ctx,strings.NewReader("192.0.2.0/24\n2001:db8::/32\n"),"true","false");if err!=nil{t.Fatal(err)}
 s:=New(config.Config{DataDir:t.TempDir()})
 d,err:=s.FetchDataset(ctx,c);if err!=nil{t.Fatal(err)}
 st:=d.Status();if !st.CountryOnly||st.IPv4!=1||st.IPv6!=0||st.ProvinceV4||d.UsesLegacyLookup(){t.Fatalf("unexpected status %+v",st)}
 rows,err:=d.Generate(ctx,proxy.RegionPolicy{Mode:"china"});if err!=nil||len(rows)!=1{t.Fatalf("country rules %v %v",rows,err)}
 if _,err=d.Generate(ctx,proxy.RegionPolicy{Mode:"allow",Regions:[]proxy.RegionMatch{{Province:"四川"}}});err==nil{t.Fatal("country-only data accepted fine policy")}
 if s.RemoteDataset()!=nil{t.Fatal("preview activated source")}
 if err=s.CommitRemoteDataset(d);err!=nil{t.Fatal(err)}
 restarted:=New(config.Config{DataDir:s.cfg.DataDir});got:=restarted.DatasetStatus();if got.Kind!="local_cidr"||len(got.History)!=1||got.IPv6Enabled{t.Fatalf("restart %+v",got)}
 // InspectIP invokes the independent XDB lookup, so test the CIDR lookup directly
 // without kicking off a network download in the test.
 if got:=restarted.RemoteDataset().Lookup("192.0.2.7");got.Country!="中国"{t.Fatalf("lookup %+v",got)}
}
func TestLocalCIDRRejectsEmptyFamilyAndDefaultRoute(t *testing.T){
 ctx:=context.Background()
 if _,err:=ReadLocalCIDR(ctx,strings.NewReader("0.0.0.0/0"),"true","false");err==nil{t.Fatal("default route accepted")}
 c,err:=ReadLocalCIDR(ctx,strings.NewReader("192.0.2.0/24"),"true","true");if err!=nil{t.Fatal(err)}
 s:=New(config.Config{DataDir:t.TempDir()});if _,err=s.FetchDataset(ctx,c);err==nil{t.Fatal("missing selected IPv6 accepted")}
}

func TestGeneratedCIDRModePersistsWithoutRemoteData(t *testing.T){
 ctx:=context.Background();cfg:=config.Config{DataDir:t.TempDir()};s:=New(cfg)
 d,err:=s.FetchDataset(ctx,DatasetConfig{Kind:"generated"});if err!=nil{t.Fatal(err)}
 if !d.IsGenerated()||d.Due(){t.Fatal("generated mode is not local")}
 if err=s.CommitRemoteDataset(d);err!=nil{t.Fatal(err)}
 restored:=New(cfg);if !restored.RemoteDataset().IsGenerated()||restored.DatasetStatus().Kind!="generated"{t.Fatal("generated selection lost")}
 if err=restored.CommitRemoteDataset(nil);err!=nil{t.Fatal(err)}
 if New(cfg).RemoteDataset()!=nil{t.Fatal("XDB selection not restored")}
}
func TestAPNICDelegatedExtendedVersions(t *testing.T){
 for _,v:=range []string{"2","2.3"}{
  var b strings.Builder
  fmt.Fprintf(&b,"%s|apnic|20261201|203|19830101|20261201|+1000\n",v)
  for i:=0;i<100;i++{
   fmt.Fprintf(&b,"apnic|CN|ipv4|10.0.%d.0|3|20260101|allocated|opaque\n",i)
   fmt.Fprintf(&b,"apnic|CN|ipv6|2001:db8:%x::|48|20260101|assigned|opaque\n",i)
  }
  b.WriteString("apnic|HK|ipv4|192.0.2.0|256|20260101|allocated|opaque\n")
  b.WriteString("apnic|CN|ipv4|198.51.100.0|256|20260101|reserved|opaque\n")
  d,err:=parseAPNICDataset(context.Background(),[]byte(b.String()))
  if err!=nil{t.Fatal(err)}
  if d.Version!="apnic-20261201"||len(d.Rows)!=300{t.Fatalf("unexpected version/count %s %d",d.Version,len(d.Rows))}
  for _,r:=range d.Rows{if r.Country!="中国"||r.Province!=""||r.CIDR=="192.0.2.0/24"||r.CIDR=="198.51.100.0/24"{t.Fatalf("invalid row %+v",r)}}
 }
 if _,err:=parseAPNICDataset(context.Background(),[]byte("2.3|apnic|20261201|100|19830101|20261201|+1000\n"));err==nil{t.Fatal("incomplete APNIC data accepted")}
}
