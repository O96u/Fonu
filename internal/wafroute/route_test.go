package wafroute

import "testing"

func TestSignedRoute(t *testing.T){
	r:=Route{ID:42,Name:"NAS",Upstream:"http://127.0.0.1:8080",Mode:"block",VerifyTLS:true}
	token:=Sign("key",r)
	if got,err:=Open("key",token);err!=nil||got!=r{t.Fatalf("round trip: %v %v",got,err)}
	if _,err:=Open("wrong",token);err==nil{t.Fatal("accepted wrong key")}
	if _,err:=Open("key",token+"x");err==nil{t.Fatal("accepted modified token")}
	if _,err:=Open("key",Sign("key",Route{ID:42,Mode:"off"}));err==nil{t.Fatal("accepted invalid mode")}
}
