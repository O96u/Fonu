package nativegateway

import (
 "testing"
 "net/http"
 "net/http/httptest"
 "strings"
 "time"
)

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

type deadlineRecorder struct{*httptest.ResponseRecorder; deadlines []time.Time}
func(w *deadlineRecorder)SetReadDeadline(t time.Time)error{w.deadlines=append(w.deadlines,t);return nil}
func TestWAFPrefixDeadlineReset(t *testing.T){
 e,err:=NewEngine(Detect);if err!=nil{t.Fatal(err)}
 w:=&deadlineRecorder{ResponseRecorder:httptest.NewRecorder()}
 r:=httptest.NewRequest(http.MethodPost,"http://example.test/",strings.NewReader("a=b"))
 r.Header.Set("Content-Type","application/x-www-form-urlencoded")
 if _,err:=inspectWithDeadline(w,r,e,nil,time.Second);err!=nil{t.Fatal(err)}
 if len(w.deadlines)!=2||w.deadlines[0].IsZero()||!w.deadlines[1].IsZero(){t.Fatal(w.deadlines)}
}
