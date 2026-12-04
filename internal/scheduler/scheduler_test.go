package scheduler

import (
	"context"
	"testing"
	"time"
)

func TestJobDeadlineAndShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	s := New(Job{Name: "test", Timeout: 10*time.Millisecond, Interval: time.Hour, Run: func(ctx context.Context) {
		<-ctx.Done()
		done <- ctx.Err()
	}})
	s.Start(ctx)
	s.Start(ctx)
	select {
	case err := <-done:
		if err != context.DeadlineExceeded { t.Fatalf("job error: %v", err) }
	case <-time.After(time.Second): t.Fatal("job did not finish")
	}
	cancel()
	wait, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if err := s.Wait(wait); err != nil { t.Fatal(err) }
	select { case <-done: t.Fatal("job started twice"); default: }
}

func TestRetryDelayBounded(t *testing.T) {
	for i, want := range []time.Duration{time.Second, 2*time.Second, 4*time.Second, 5*time.Second, 5*time.Second} {
		if got := retryDelay(time.Second, 5*time.Second, i+1); got != want { t.Fatalf("retry %d: %v want %v", i+1, got, want) }
	}
}

func TestPeriodicJobReadsLatestEnabledState(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 enabled:=make(chan bool,1);enabled<-false
 calls:=make(chan bool,10)
 s:=New(Job{Name:"switch",Interval:10*time.Millisecond,Run:func(context.Context){v:=<-enabled;enabled<-v;calls<-v}})
 s.Start(ctx)
 check:=func(want bool){
  t.Helper();deadline:=time.After(time.Second)
  for{select{case v:=<-calls:if v==want{return};case <-deadline:t.Fatalf("worker did not observe %v",want)}}
 }
 check(false);<-enabled;enabled<-true;check(true);<-enabled;enabled<-false;check(false)
 cancel();wait,stop:=context.WithTimeout(context.Background(),time.Second);defer stop();if err:=s.Wait(wait);err!=nil{t.Fatal(err)}
}
