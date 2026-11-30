package proxy

import "testing"

func TestRegionISP(t *testing.T){
 p:=RegionPolicy{Mode:"allow",Regions:[]RegionMatch{{Province:"四川",ISP:"电信"}}}
 if err:=ValidateRegionPolicy(p,false);err!=nil{t.Fatal(err)}
 if !p.Permits("四川","成都","","中国电信/移动")||p.Permits("四川","成都","","联通")||p.Permits("四川","成都","",""){t.Fatal("ISP allow mismatch")}
 p.Mode="deny"
 if p.Permits("四川","成都","","电信")||p.Permits("四川","成都","","")||!p.Permits("四川","成都","","联通"){t.Fatal("ISP deny mismatch")}
}
