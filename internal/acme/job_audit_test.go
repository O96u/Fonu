package acme

import "testing"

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
