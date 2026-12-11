package frp

import "testing"

func TestDatedSessionMarkerPreservesConnectionState(t *testing.T){
 ok,_,states:=sessionStatus([]string{"2026-12-11 11:00:00 "+sessionMarker,"login to server success","[fonu-http] start proxy success"})
 if !ok||states["fonu-http"]!="registered"{t.Fatalf("dated marker did not reset session: %v %v",ok,states)}
 ok,_,states=sessionStatus([]string{sessionMarker,"login to server success","2026-12-11 11:10:00 "+sessionMarker})
 if ok||len(states)!=0{t.Fatal("old session leaked")}
}
