package wafengine

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/corazawaf/coraza/v3/types"
	"github.com/fonu/fonu/internal/validate"
	"github.com/fonu/fonu/internal/waflog"
	"github.com/fonu/fonu/internal/wafroute"
)

type Gateway struct {
	key string
	engine *engine
	server *http.Server
	listener net.Listener
	verified,insecure *http.Transport
	record func(waflog.Event)bool
	logger *slog.Logger
	slots chan struct{}
}

func transport(verify bool)*http.Transport{
	return &http.Transport{
		DialContext: (&net.Dialer{Timeout:30*time.Second,KeepAlive:30*time.Second}).DialContext,
		TLSClientConfig:&tls.Config{InsecureSkipVerify:!verify,MinVersion:tls.VersionTLS12},
		TLSHandshakeTimeout:10*time.Second,IdleConnTimeout:90*time.Second,
		MaxIdleConns:64,MaxIdleConnsPerHost:8,DisableCompression:true,
	}
}

// Start opens a private local Unix socket; no public HTTP endpoint or client-
// supplied upstream is accepted. Root Debian/Docker nginx uses www-data (33).
// fnOS runs nginx and Fonu as the same non-root package user.
func Start(dir,key string,record func(waflog.Event)bool,logger *slog.Logger)(*Gateway,error){
	if runtime.GOOS!="linux"{return nil,fmt.Errorf("WAF gateway requires Linux")}
	if key==""{return nil,fmt.Errorf("WAF route key unavailable")}
	path,err:=filepath.Abs(wafroute.SocketPath(dir));if err!=nil{return nil,err}
	if err=wafroute.ValidateSocketPath(path);err!=nil{return nil,err}
	if info,err:=os.Lstat(path);err==nil{
		if info.Mode()&os.ModeSocket==0{return nil,fmt.Errorf("WAF socket path is not a socket")}
		conn,dialErr:=net.DialTimeout("unix",path,time.Second)
		if dialErr==nil{conn.Close();return nil,fmt.Errorf("WAF socket already in use")}
		if err=os.Remove(path);err!=nil{return nil,err}
	}else if !os.IsNotExist(err){return nil,err}
	e,err:=newEngine();if err!=nil{return nil,fmt.Errorf("load Coraza CRS: %w",err)}
	l,err:=net.Listen("unix",path);if err!=nil{return nil,err}
	if os.Geteuid()==0{
		if err=os.Chown(path,0,33);err!=nil{l.Close();return nil,err}
	}
	if err=os.Chmod(path,0660);err!=nil{l.Close();return nil,err}
	g:=&Gateway{key:key,engine:e,listener:l,verified:transport(true),insecure:transport(false),record:record,logger:logger,slots:make(chan struct{},32)}
	g.server=&http.Server{Handler:g,ReadHeaderTimeout:10*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:1<<20}
	go func(){if err:=g.server.Serve(l);err!=nil&&!errors.Is(err,http.ErrServerClosed){if logger!=nil{logger.Error("WAF gateway stopped","error",err.Error())}}}()
	return g,nil
}

func(g *Gateway) Close()error{
	err:=g.server.Close()
	g.verified.CloseIdleConnections();g.insecure.CloseIdleConnections()
	return err
}

func(g *Gateway) ServeHTTP(w http.ResponseWriter,r *http.Request){
	route,err:=wafroute.Open(g.key,r.Header.Get(wafroute.Header))
	r.Header.Del(wafroute.Header)
	if err!=nil{http.Error(w,"Forbidden",http.StatusForbidden);return}
	upstream,err:=validate.Upstream(route.Upstream)
	if err!=nil{http.Error(w,"Bad gateway",http.StatusBadGateway);return}
	target,err:=url.Parse(upstream)
	ip,ipErr:=netip.ParseAddr(r.Header.Get("X-Real-IP"))
	port,portErr:=strconv.Atoi(r.Header.Get("X-Forwarded-Port"))
	if err!=nil||ipErr!=nil||portErr!=nil||port<1||port>65535{http.Error(w,"Invalid gateway metadata",http.StatusBadRequest);return}
	select{case g.slots<-struct{}{}:default:http.Error(w,"WAF busy",http.StatusServiceUnavailable);return}
	var txEngine= g.engine.detect
	if route.Mode=="block"{txEngine=g.engine.block}
	tx:=txEngine.NewTransaction()
	// Keep the Coraza replay body alive until the proxy has consumed it.
	defer tx.Close()
	start:=time.Now()
	it,err:=func()(*types.Interruption,error){defer func(){<-g.slots}();return inspect(tx,r,ip.Unmap().String(),port)}()
	if err!=nil{if g.logger!=nil{g.logger.Warn("WAF request inspection failed","service_id",route.ID)};http.Error(w,"WAF inspection unavailable",http.StatusServiceUnavailable);return}
	e:=eventFrom(tx,it,time.Since(start))
	e.ServiceID=route.ID;e.Service=route.Name;e.Domain=publicHost(r.Host);e.ClientIP=ip.Unmap().String();e.Port=port;e.Method=r.Method
	if g.record!=nil && len(e.RuleIDs)>0{g.record(e)}
	if it!=nil{
		status:=it.Status
		if status<400||status>599{status=http.StatusForbidden}
		http.Error(w,http.StatusText(status),status);return
	}
	t:=g.verified;if !route.VerifyTLS{t=g.insecure}
	p:=&httputil.ReverseProxy{
		Transport:t,
		FlushInterval:-1,
		Rewrite:func(pr *httputil.ProxyRequest){
			pr.SetURL(target)
			if !route.UpstreamHost{pr.Out.Host=pr.In.Host}
			// Only the authenticated Nginx socket supplies these overwritten
			// forwarding headers. Preserve them across Go's rewrite step.
			for _,key:=range []string{"X-Real-IP","X-Forwarded-For","X-Forwarded-Proto","X-Forwarded-Host","X-Forwarded-Port","X-Real-Proto"}{
				pr.Out.Header.Del(key)
				for _,value:=range pr.In.Header.Values(key){pr.Out.Header.Add(key,value)}
			}
			pr.Out.Header.Del(wafroute.Header)
		},
		ErrorHandler:func(w http.ResponseWriter,_ *http.Request,_ error){http.Error(w,"Bad gateway",http.StatusBadGateway)},
	}
	p.ServeHTTP(w,r)
}
