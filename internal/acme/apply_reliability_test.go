package acme

import (
 "context"
 "testing"
 "time"
)

func TestApplyJobCancelDoesNotCloseService(t *testing.T) {
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 s:=&Service{applyJobID:"current",applyCancel:cancel}
 if s.CancelApplyJob("other"){t.Fatal("canceled another job")}
 if !s.CancelApplyJob("current")||ctx.Err()!=context.Canceled||s.applyClosed{t.Fatal("invalid user cancellation")}
}
func TestApplyJobStatusSnapshot(t *testing.T){
 m:=NewJobManager();j:=m.Create();j.Info("started")
 s:=&Service{jobs:m};snap,ok:=s.ApplyJobStatus(j.ID())
 if !ok||snap.Done||len(snap.Events)!=1||snap.StartedAt.IsZero(){t.Fatal(snap)}
 j.Finish(JobDonePayload{OK:true});snap,ok=s.ApplyJobStatus(j.ID())
 if !ok||!snap.Done||len(snap.Events)!=2{t.Fatal(snap)}
 if _,ok=s.ApplyJobStatus("missing");ok{t.Fatal("missing job")}
}
func TestDNSJobContextCancellation(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 if dnsJobContext([]context.Context{ctx}).Err()!=context.Canceled{t.Fatal("lost job context")}
 if dnsJobContext(nil).Err()!=nil{t.Fatal("invalid default context")}
 if retryableApplyError(context.Canceled){t.Fatal("cancel retried")}
 ctx2,cancel2:=context.WithTimeout(context.Background(),time.Nanosecond);defer cancel2();<-ctx2.Done()
 if !retryableApplyError(ctx2.Err()){t.Fatal("timeout not recognized")}
}
