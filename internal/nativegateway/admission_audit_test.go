package nativegateway

import "testing"

func TestWAFServiceAdmissionIsolation(t *testing.T){
 a,b:=newWAFAdmission(),newWAFAdmission()
 for _,slots:=range []chan struct{}{a.requests,a.responses}{
  var releases []func()
  for i:=0;i<cap(slots);i++{release,ok:=tryWAFSlot(slots);if !ok{t.Fatal("unexpected rejection")};releases=append(releases,release)}
  if _,ok:=tryWAFSlot(slots);ok{t.Fatal("service limit exceeded")}
  release,ok:=tryWAFSlot(b.responses);if !ok{t.Fatal("other service denied")};release()
  for _,release:=range releases{release();release()}
  if len(slots)!=0{t.Fatal("slot leaked")}
 }
}
