package wafengine

import (
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCRSRequestInspection(t *testing.T){
	e,err:=newEngine();if err!=nil{t.Fatal(err)}
	for _,tc:=range []struct{name,mode,method,path,body,contentType string;block,match bool}{
		{"clean","block","GET","/api?q=hello","","",false,false},
		{"query-sqli","block","GET","/api?q="+url.QueryEscape("' OR 1=1 --"),"","",true,true},
		{"json-xss","block","POST","/api",`{"value":"<script>alert(1)</script>"}`,"application/json",true,true},
		{"detect-sqli","detect","GET","/api?q="+url.QueryEscape("' OR 1=1 --"),"","",false,true},
		{"clean-body","block","POST","/api",`{"value":"hello"}`,"application/json",false,false},
	}{
		t.Run(tc.name,func(t *testing.T){
			r:=httptest.NewRequest(tc.method,"http://nas.example.test"+tc.path,strings.NewReader(tc.body))
			r.Header.Set("User-Agent","Mozilla/5.0")
			r.Header.Set("Accept","*/*")
			if tc.contentType!=""{r.Header.Set("Content-Type",tc.contentType)}
			waf:=e.block;if tc.mode=="detect"{waf=e.detect}
			tx:=waf.NewTransaction();defer tx.Close()
			it,err:=inspect(tx,r,"192.0.2.10",443);if err!=nil{t.Fatal(err)}
			if (it!=nil)!=tc.block{t.Fatalf("unexpected interruption: %v",it)}
			event:=eventFrom(tx,it,time.Millisecond)
			if tc.match&&len(event.RuleIDs)==0{t.Fatal("missing rule IDs")}
			if !tc.match&&len(event.RuleIDs)!=0{t.Fatalf("unexpected rule IDs: %v",event.RuleIDs)}
			if !tc.block&&tc.body!=""{
				body,err:=io.ReadAll(r.Body);if err!=nil||string(body)!=tc.body{t.Fatalf("request body not preserved: %q %v",body,err)}
			}
		})
	}
}
