package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestFrontendDNSWarnings(t *testing.T) {
	if got:=frontendDNSWarnings(true,true,true,false);len(got)!=1||!strings.Contains(got[0],"AAAA"){t.Fatalf("unexpected warnings: %v",got)}
	if got:=frontendDNSWarnings(true,true,true,true);len(got)!=0{t.Fatalf("unexpected warnings: %v",got)}
	if got:=frontendDNSWarnings(true,false,false,true);len(got)!=1||!strings.Contains(got[0],"IPv4"){t.Fatalf("unexpected warnings: %v",got)}
}

func TestFrontendProbeDoesNotSkipTLSVerification(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter,*http.Request){t.Error("diagnostic must not send HTTP requests")}))
	defer server.Close()
	_,port,err:=net.SplitHostPort(server.Listener.Addr().String())
	if err!=nil{t.Fatal(err)}
	p,err:=strconv.Atoi(port);if err!=nil{t.Fatal(err)}
	got:=probeFrontendListener(context.Background(),"untrusted.example",p,"IPv4","tcp4","127.0.0.1",true)
	if got.State!="tls_error"{t.Fatalf("expected TLS rejection: %+v",got)}
}
