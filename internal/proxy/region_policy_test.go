package proxy
import "testing"
func TestRegionPolicy(t *testing.T){
 global:=RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"浙江",City:"杭州市"}}}
 if err:=ValidateRegionPolicy(global,false);err!=nil{t.Fatal(err)}
 if !global.Permits("浙江","杭州")||global.Permits("浙江","宁波")||global.Permits("浙江","")||global.Permits("江苏","杭州"){t.Fatal("allow matching")}
 deny:=global;deny.Mode="deny"
 if deny.Permits("浙江","杭州")||deny.Permits("浙江","")||!deny.Permits("浙江","宁波")||!deny.Permits("江苏",""){t.Fatal("deny matching")}
 if ResolveRegionPolicy(nil,global).Mode!="allow"||ResolveRegionPolicy(&RegionPolicy{Mode:"off"},global).Mode!="off"{t.Fatal("inheritance")}
 if ValidateRegionPolicy(RegionPolicy{Mode:"allow"},false)==nil||ValidateRegionPolicy(RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"香港"}}},false)==nil{t.Fatal("invalid policy accepted")}
}
