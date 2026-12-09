package notify

import ("context";"testing";"time")

func TestServiceFrequencyIsolationAndCooldown(t *testing.T){
 s:= &Service{store:&Store{},accessConfig:RuntimeConfig{Config:Config{OnIPFrequentAccess:true,IPFrequentThreshold:100,IPFrequentWindowSec:60}},accessConfigUntil:time.Now().Add(time.Hour),accessHits:map[string][]time.Time{},accessAlerted:map[string]time.Time{}}
 ctx:=context.Background();ip:="8.8.8.8"
 for i:=0;i<10;i++{s.RecordServiceAccessHit(ctx,ip,7,10)}
 k:="service:7:10:"+ip
 if len(s.accessHits[k])!=10||s.accessAlerted[k].IsZero(){t.Fatalf("service threshold not reached: %+v",s.accessHits)}
 old:=s.accessAlerted[k]
 s.RecordServiceAccessHit(ctx,ip,7,10)
 if !s.accessAlerted[k].Equal(old){t.Fatal("cooldown not preserved")}
 s.RecordServiceAccessHit(ctx,ip,8,10)
 if len(s.accessHits["service:8:10:"+ip])!=1{t.Fatal("service counts mixed")}
 s.RecordServiceAccessHit(ctx,ip,9,-1)
 s.RecordAccessHit(ctx,ip)
 if len(s.accessHits)!=3||len(s.accessHits[ip])!=1{t.Fatalf("disabled or inherited counting incorrect: %+v",s.accessHits)}
 s.accessConfig.OnIPFrequentAccess=false
 s.RecordServiceAccessHit(ctx,ip,10,10)
 if len(s.accessHits)!=3{t.Fatal("override bypassed global switch")}
}
