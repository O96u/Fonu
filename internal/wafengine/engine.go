// Package wafengine embeds Coraza and the OWASP Core Rule Set for inbound HTTP inspection.
package wafengine

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
	crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/jcchavezs/mergefs"
	"github.com/fonu/fonu/internal/waflog"
)

const CorazaVersion = "3.8.1"
const CRSVersion = "4.30.0"

type engine struct { detect, block coraza.WAF }

func newEngine() (*engine,error) {
	build := func(mode string) (coraza.WAF,error) {
		return coraza.NewWAF(coraza.NewWAFConfig().
			WithRootFS(mergefs.Merge(crs.FS,corazaconf.FS)).
			WithDirectives("Include @coraza.conf-recommended\nSecRuleEngine "+mode+"\nSecAuditEngine Off\nSecDebugLogLevel 0\nSecResponseBodyAccess Off\nInclude @crs-setup.conf.example\nInclude @owasp_crs/*.conf\n").
			WithErrorCallback(func(types.MatchedRule){}))
	}
	d,err:=build("DetectionOnly"); if err!=nil{return nil,err}
	b,err:=build("On"); if err!=nil{return nil,err}
	return &engine{detect:d,block:b},nil
}

type replayBody struct { io.Reader; io.Closer }

// inspect follows the Coraza transaction lifecycle; the caller closes the
// transaction only after the request body has been forwarded or discarded.
func inspect(tx types.Transaction,r *http.Request,ip string,port int)(*types.Interruption,error){
	tx.ProcessConnection(ip,0,"",port)
	tx.ProcessURI(r.URL.RequestURI(),r.Method,r.Proto)
	tx.SetServerName(r.Host)
	if r.Host!=""{tx.AddRequestHeader("Host",r.Host)}
	for k,values:=range r.Header{for _,v:=range values{tx.AddRequestHeader(k,v)}}
	if r.ContentLength>=0 && r.Header.Get("Content-Length")=="" && r.Body!=nil && r.Body!=http.NoBody {
		tx.AddRequestHeader("Content-Length",strconv.FormatInt(r.ContentLength,10))
	}
	for _,v:=range r.TransferEncoding{tx.AddRequestHeader("Transfer-Encoding",v)}
	if it:=tx.ProcessRequestHeaders();it!=nil{return it,nil}
	if tx.IsRequestBodyAccessible() && r.Body!=nil && r.Body!=http.NoBody {
		it,_,err:=tx.ReadRequestBodyFrom(r.Body)
		if err!=nil||it!=nil{return it,err}
		prefix,err:=tx.RequestBodyReader();if err!=nil{return nil,err}
		r.Body=&replayBody{Reader:io.MultiReader(prefix,r.Body),Closer:r.Body}
	}
	return tx.ProcessRequestBody()
}

func eventFrom(tx types.Transaction,it *types.Interruption,elapsed time.Duration) waflog.Event {
	e:=waflog.Event{Action:"detect",Category:"other",Paranoia:1,DurationMS:float64(elapsed)/float64(time.Millisecond)}
	if it!=nil{e.Action="block"}
	seen:=map[int]bool{}
	for _,m:=range tx.MatchedRules(){
		id:=m.Rule().ID()
		// Exclude CRS initialization and bookkeeping rules. Keep actual attack,
		// protocol and blocking-evaluation rule IDs, never matched payload data.
		if !((id>=910000&&id<950000)||(id>=200002&&id<=200005)||id==200009){continue}
		// CRS control/skip rules use nolog and have no message. They are
		// included in MatchedRules even for benign requests.
		if strings.TrimSpace(m.Message())==""{continue}
		if !seen[id]{seen[id]=true;e.RuleIDs=append(e.RuleIDs,id)}
		if id==949110 || id==949111 {
			// The CRS threshold rule reports its evaluated score. Do not
			// approximate the score by counting matches or store its message.
			const marker="Total Score: "
			if _,tail,ok:=strings.Cut(m.Message(),marker);ok{
				var n int
				if _,err:=fmt.Sscanf(tail,"%d",&n);err==nil && n>e.Score{e.Score=n}
			}
		}
		for _,tag:=range m.Rule().Tags(){
			switch tag {
			case "attack-sqli": e.Category="sql_injection"
			case "attack-xss": if e.Category=="other"{e.Category="xss"}
			case "attack-lfi","attack-rfi": if e.Category=="other"{e.Category="path_traversal"}
			case "attack-rce": if e.Category=="other"{e.Category="rce"}
			case "attack-protocol","attack-protocol-enforcement": if e.Category=="other"{e.Category="protocol"}
			case "attack-reputation","attack-scanner": if e.Category=="other"{e.Category="scanner"}
			}
		}
	}
	if it!=nil && it.RuleID>0 && !seen[it.RuleID]{e.RuleIDs=append(e.RuleIDs,it.RuleID)}
	return e
}

func publicHost(host string) string {
	if h,_,err:=net.SplitHostPort(host);err==nil{return h}
	return strings.Trim(host,"[]")
}
