//go:build linux

package nginx

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/wafengine"
	"github.com/fonu/fonu/internal/waflog"
	"github.com/fonu/fonu/internal/wafroute"
)

func TestCorazaNginxEndToEnd(t *testing.T) {
	if _,err:=exec.LookPath("nginx");err!=nil{t.Skip("nginx not installed")}
	dir,err:=os.MkdirTemp("","fonu-waf-");if err!=nil{t.Fatal(err)}
	t.Cleanup(func(){os.RemoveAll(dir)})
	if err=os.Chmod(dir,0755);err!=nil{t.Fatal(err)}
	mime:=filepath.Join(dir,"mime.types")
	if err=os.WriteFile(mime,[]byte("types { text/html html; }\n"),0644);err!=nil{t.Fatal(err)}
	cfg:=config.Config{DataDir:dir,NginxBin:"nginx",NginxPIDFile:filepath.Join(dir,"nginx","nginx.pid"),NginxMimeTypes:mime,SessionSecret:"test-signing-key"}
	logger:=slog.New(slog.NewTextHandler(os.Stdout,nil))
	mgr:=NewManager(cfg,logger)
	if err=mgr.EnsureDirs();err!=nil{t.Fatal(err)}
	events:=make(chan waflog.Event,32)
	gateway,err:=wafengine.Start(cfg.NginxDir(),cfg.SessionSecret,func(e waflog.Event)bool{events<-e;return true},logger)
	if err!=nil{t.Fatal(err)}
	defer gateway.Close()
	defer func(){if err:=mgr.Stop(context.Background());err!=nil{t.Error(err)}}()
	ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()

	var forwarded atomic.Int64
	upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		forwarded.Add(1)
		if r.Header.Get(wafroute.Header)!=""{http.Error(w,"private header leaked",500);return}
		if r.Host!="nas.example.com"||r.Header.Get("X-Real-IP")!="127.0.0.1"{http.Error(w,"metadata changed",500);return}
		b,err:=io.ReadAll(r.Body);if err!=nil{http.Error(w,"body read failed",500);return}
		if len(b)>0{w.Write(b);return}
		fmt.Fprint(w,"ok")
	}))
	defer upstream.Close()
	l,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
	port:=l.Addr().(*net.TCPAddr).Port;l.Close()
	rules:=[]proxy.Rule{{ID:1,Name:"NAS",Upstream:upstream.URL,ListenPort:port,ListenIPv4:true,Hosts:[]proxy.Host{{Hostname:"nas.example.com"}},Enabled:true,Security:proxy.SecurityConfig{WAFMode:"block"}}}
	apply:=func(){t.Helper();if _,err:=mgr.Apply(ctx,rules,nil);err!=nil{t.Fatal(err)}}
	request:=func(method,path,body string,wantStatus int,wantBody string){
		t.Helper()
		req,err:=http.NewRequestWithContext(ctx,method,fmt.Sprintf("http://127.0.0.1:%d%s",port,path),strings.NewReader(body));if err!=nil{t.Fatal(err)}
		req.Host="nas.example.com";req.Header.Set("User-Agent","Mozilla/5.0");req.Header.Set("Accept","*/*")
		req.Header.Set(wafroute.Header,"attacker-controlled")
		req.Header.Set("X-Real-IP","203.0.113.200")
		if body!=""{req.Header.Set("Content-Type","application/json")}
		client:=http.Client{Timeout:10*time.Second,Transport:&http.Transport{DisableKeepAlives:true}}
		res,err:=client.Do(req);if err!=nil{t.Fatal(err)}
		defer res.Body.Close();b,err:=io.ReadAll(res.Body)
		if err!=nil||res.StatusCode!=wantStatus||(wantBody!=""&&string(b)!=wantBody){t.Fatalf("%s %s: status=%d body=%q err=%v",method,path,res.StatusCode,b,err)}
	}
	match:=func(action string){
		t.Helper();select{case e:=<-events:
			if e.Action!=action||e.ServiceID!=1||e.ClientIP!="127.0.0.1"||len(e.RuleIDs)==0{t.Fatalf("invalid WAF event: %+v",e)}
		case <-time.After(5*time.Second):t.Fatal("missing WAF event")}
	}
	apply()
	request("GET","/","",200,"ok")
	request("POST","/api",`{"value":"hello"}`,200,`{"value":"hello"}`)
	attack:="/api?q="+url.QueryEscape("' OR 1=1 --")
	before:=forwarded.Load()
	request("GET",attack,"",403,"")
	if forwarded.Load()!=before{t.Fatal("blocked request reached upstream")}
	match("block")
	rules[0].Security.WAFMode="detect";apply()
	request("GET",attack,"",200,"ok")
	match("detect")
	rules[0].Security.WAFMode="";apply()
	request("GET",attack,"",200,"ok")
}
