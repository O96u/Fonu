package iplocate
import (
 "context"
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
