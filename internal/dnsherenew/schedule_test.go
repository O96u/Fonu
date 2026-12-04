package dnsherenew

import ("testing";"time")
func TestScheduledTimePreservesConfiguredTimezone(t *testing.T){
 loc:=time.FixedZone("UTC+8",8*3600)
 want:=time.Date(2026,12,4,0,0,0,0,time.UTC)
 for _,raw:=range []string{"2026-12-04 08:00:00","2026-12-04T00:00:00Z"}{
  got,ok:=parseScheduledTime(raw,loc)
  if !ok||!got.Equal(want){t.Fatalf("%s: %v",raw,got)}
 }
}
