package nativegateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fonu/fonu/internal/proxy"
)

const customTestRule = "SecRule REQUEST_URI \"@streq /fonu-test\" \"id:100001,phase:1,deny,status:403,log,msg:'Fonu test'\""

func TestCustomRuleProfileModes(t *testing.T) {
	p:=proxy.DefaultWAFProfile()
	p.CustomRules=[]proxy.CustomWAFRule{{Name:"local.conf",Content:customTestRule,Enabled:true}}
	for _,tc:=range []struct{mode Mode;enabled bool;status int;matched bool}{{Detect,true,0,true},{Block,true,http.StatusForbidden,true},{Block,false,0,false}}{
		p.CustomRules[0].Enabled=tc.enabled
		e,err:=newProfileEngine(tc.mode,nil,nil,p);if err!=nil{t.Fatal(err)}
		for _,path:=range []string{"/fonu-test","/normal"}{
			r:=httptest.NewRequest("GET","http://example.test"+path,nil)
			r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*")
			d,err:=e.Inspect(r);if err!=nil{t.Fatal(err)}
			found:=false;for _,id:=range d.RuleIDs{if id==100001{found=true}}
			wantStatus,wantMatch:=0,false
			if path=="/fonu-test"{wantStatus,wantMatch=tc.status,tc.matched}
			if d.Status!=wantStatus||found!=wantMatch{t.Fatalf("%+v %s: %+v",tc,path,d)}
		}
	}
}

func TestCustomRuleValidation(t *testing.T) {
	for _,tc:=range []struct{name,content string}{
		{"bad.txt",customTestRule},
		{"../local.conf",customTestRule},
		{"REQUEST-901-INITIALIZATION.conf",customTestRule},
		{"bad.conf","Include /etc/passwd"},
		{"bad.conf","SecRuleEngine Off"},
		{"bad.conf",strings.Replace(customTestRule,"@streq /fonu-test","@pmFromFile /etc/passwd",1)},
		{"bad.conf",strings.Replace(customTestRule,"deny","ctl:ruleEngine=Off",1)},
		{"bad.conf",strings.Replace(customTestRule,"deny","allow",1)},
		{"bad.conf",strings.Replace(customTestRule,"100001","949110",1)},
		{"bad.conf",strings.Replace(customTestRule,"phase:1","phase:3",1)},
		{"bad.conf",customTestRule+"\n"+customTestRule},
		{"bad.conf","# comment only"},
		{"bad.conf",strings.Repeat("a",proxy.MaxCustomWAFFileBytes+1)},
	}{
		t.Run(tc.name+"/"+tc.content[:min(len(tc.content),20)],func(t *testing.T){
			p:=proxy.DefaultWAFProfiles()
			// Disabled files must also be validated.
			p.Profiles[0].CustomRules=[]proxy.CustomWAFRule{{Name:tc.name,Content:tc.content,Enabled:false}}
			if err:=ValidateWAFProfiles(p);err==nil{t.Fatal("accepted invalid custom file")}
		})
	}
	p:=proxy.DefaultWAFProfiles()
	p.Profiles[0].CustomRules=[]proxy.CustomWAFRule{{Name:"a.conf",Content:customTestRule,Enabled:true},{Name:"b.conf",Content:customTestRule,Enabled:false}}
	if err:=ValidateWAFProfiles(p);err==nil{t.Fatal("accepted duplicate custom rule IDs")}
	p.Profiles[0].CustomRules=p.Profiles[0].CustomRules[:1]
	p.Profiles[0].CustomRules[0].Enabled=false
	if err:=CheckWAFProfiles(p);err!=nil{t.Fatal(err)}
}
