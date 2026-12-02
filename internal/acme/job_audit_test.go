package acme

import ("testing";"context";"time")

func TestJobSnapshotSubscriptionAndBound(t *testing.T){
 m:=NewJobManager();j:=m.Create();j.Info("first")
 history,ch:=j.subscribeSnapshot();defer j.Unsubscribe(ch)
 j.Info("next")
 if len(history)!=1||history[0].Message!="first"{t.Fatal(history)}
 if ev:=<-ch;ev.Message!="next"{t.Fatal(ev)}
 j.Finish(JobDonePayload{OK:true})
 for i:=0;i<256;i++{x:=m.Create();if x==nil{t.Fatal("completed job should be evicted")};x.Finish(JobDonePayload{OK:true})}
 if len(m.jobs)>128{t.Fatal(len(m.jobs))}
}

func TestApplyCancellationAndWait(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background())
 s:=&Service{applyCancel:cancel,applyDone:make(chan struct{})}
 s.CancelApply()
 if ctx.Err()!=context.Canceled||!s.applyClosed{t.Fatal("not canceled")}
 waitCtx,stop:=context.WithTimeout(context.Background(),time.Millisecond);defer stop()
 if err:=s.WaitApply(waitCtx);err!=context.DeadlineExceeded{t.Fatal(err)}
 close(s.applyDone)
 if err:=s.WaitApply(context.Background());err!=nil{t.Fatal(err)}
 if _,err:=s.StartApply(context.Background(),nil,"","",ApplyOptions{},"");err==nil{t.Fatal("closed service accepted job")}
}
