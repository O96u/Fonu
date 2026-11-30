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

func TestDistrictPolicy(t *testing.T){
 p:=RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"四川",City:"成都市",District:"武侯区"}}}
 if err:=ValidateRegionPolicy(p,false);err!=nil{t.Fatal(err)}
 if !p.Permits("四川","成都","武侯")||!p.Permits("四川","成都市","武侯区")||p.Permits("四川","成都市","")||p.Permits("四川","成都市","锦江区"){t.Fatal("district allow")}
 p.Mode="deny"
 if p.Permits("四川","成都","武侯")||p.Permits("四川","成都","")||!p.Permits("四川","成都","锦江区"){t.Fatal("district deny")}
 p=RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"北京",District:"海淀区"}}}
 if err:=ValidateRegionPolicy(p,false);err!=nil||!p.Permits("北京","北京市","海淀"){t.Fatalf("municipality district: %v",err)}
 if ValidateRegionPolicy(RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"四川",City:"成都市",District:"不存在区"}}},false)==nil{t.Fatal("invalid district accepted")}
}

func TestDistrictUnknownFamilyDoesNotBroadenPolicy(t *testing.T){
 p:=RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"浙江",City:"杭州市",District:"西湖区"}}}
 if p.Permits("浙江","杭州市",""){t.Fatal("unknown district allowed")}
 p.Mode="deny";if p.Permits("浙江","杭州市",""){t.Fatal("unknown district bypassed exclusion")}
 if !p.Permits("浙江","宁波市",""){t.Fatal("unrelated city denied")}
}
