package nativegateway

import "testing"

func TestLiveStatusSeparatesListenersFromRegionPolicies(t *testing.T) {
	m:=NewDevelopmentManager(6893)
	m.active.Store(&Snapshot{regionPolicies:3,regionCIDRsV4:7})
	defer m.Close()
	got:=m.Status()
	if got.Listeners!=0||got.RegionPolicies!=3||got.RegionCIDRsV4!=7{
		t.Fatalf("incorrect listener/region counts: %+v",got)
	}
}
