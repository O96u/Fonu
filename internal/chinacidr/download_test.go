package chinacidr

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"strings"
)

func TestDownloadDefaultV6Sources(t *testing.T) {
	lines,err:=downloadFamily(context.Background(),false,defaultV6URLs...)
	if err!=nil{t.Fatalf("download v6: %v",err)}
	if len(lines)<10{t.Fatalf("expected at least 10 v6 entries, got %d",len(lines))}
}

func TestSourceFallbackValidatesAddressFamily(t *testing.T){
	bad:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){fmt.Fprintln(w,"0.0.0.0/0")}))
	defer bad.Close()
	good:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		for i:=0;i<101;i++{fmt.Fprintf(w,"192.0.%d.0/24\n",i)}
	}))
	defer good.Close()
	lines,err:=downloadFamily(context.Background(),true,bad.URL,good.URL)
	if err!=nil||len(lines)!=101{t.Fatalf("fallback: %d %v",len(lines),err)}
	if _,err=validateFamily([]string{"::/0"},false);err==nil{t.Fatal("default route accepted")}
	if _,err=validateFamily(strings.Split(strings.Repeat("192.0.2.0/24\n",100),"\n")[:100],true);err==nil{t.Fatal("duplicates accepted as coverage")}
	if got:=expandDownloadSources(good.URL,good.URL);len(got)!=1{t.Fatalf("expected deduplicated direct sources: %v",got)}
}
