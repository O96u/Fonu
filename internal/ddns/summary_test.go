package ddns

import ("testing";"time")

func TestSummaryIgnoresPausedAndACMEOnlyFailures(t *testing.T){
 now:=time.Now()
 configs:=[]Config{{Enabled:true,IPv4Enabled:true,LastStatus:"ok",LastUpdatedAt:&now},{Enabled:false,LastStatus:"error"},{AcmeOnly:true,LastStatus:"error"}}
 if status,_,count:=summarizeTasks(configs);status!="ok"||count!=2{t.Fatalf("%s %d",status,count)}
 configs[0].IPv4Enabled=false
 if status,_,_:=summarizeTasks(configs);status!="pending"{t.Fatal(status)}
 configs[0].IPv4Enabled=true
 configs[0].LastStatus=""
 if status,_,_:=summarizeTasks(configs);status!="pending"{t.Fatal(status)}
 configs[0].Enabled=false
 if status,_,_:=summarizeTasks(configs);status!="disabled"{t.Fatal(status)}
}
