package nativegateway

import (
 "context"
 "fmt"
 "net"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 "github.com/fonu/fonu/internal/waflog"
)

type Status struct{
 ProductionEngine string `json:"production_engine"`
 State string `json:"state"`
 Address string `json:"address,omitempty"`
 Mode Mode `json:"mode"`
 Coraza string `json:"coraza_version"`
 CRS string `json:"crs_version"`
 Error string `json:"error,omitempty"`
 Requests uint64 `json:"requests"`
 Matches uint64 `json:"matches"`
 Blocks uint64 `json:"blocks"`
 Partial uint64 `json:"partial"`
 Dropped uint64 `json:"dropped_events"`
 BodyLimit int `json:"body_limit"`
}
type Preview struct{
 mu sync.Mutex
 state Status
 server *http.Server
 engines Engines
 logs *waflog.Store
 requests,matches,blocks,partial atomic.Uint64
}
func NewPreview(logs *waflog.Store)*Preview{
 return &Preview{logs:logs,state:Status{ProductionEngine:"go",State:"disabled",Mode:Off,Coraza:CorazaVersion,CRS:CRSVersion,BodyLimit:BodyLimit}}
}
func(p *Preview)Status()Status{
 p.mu.Lock();s:=p.state;p.mu.Unlock()
 s.Requests=p.requests.Load();s.Matches=p.matches.Load();s.Blocks=p.blocks.Load();s.Partial=p.partial.Load()
 if p.logs!=nil{s.Dropped=p.logs.Dropped()}
 return s
}
func(p *Preview)StartFromEnv(ctx context.Context)error{
 addr:=strings.TrimSpace(os.Getenv("FONU_NATIVE_PREVIEW_ADDR"))
 if addr==""{return nil}
 p.mu.Lock()
 defer p.mu.Unlock()
 fail:=func(err error)error{p.state.State="error";p.state.Error="原生网关测试监听启动失败，请检查系统日志";return err}
 if p.server!=nil{return fmt.Errorf("preview already running")}
 mode:=Mode(os.Getenv("FONU_NATIVE_PREVIEW_WAF"));if mode==""{mode=Off}
 p.state.Mode=mode
 target,err:=validatePreview(addr,os.Getenv("FONU_NATIVE_PREVIEW_UPSTREAM"),os.Getenv("FONU_NATIVE_PREVIEW_TOKEN"))
 if err!=nil{return fail(err)}
 engine,err:=p.engines.Get(mode);if err!=nil{return fail(err)}
 ln,err:=net.Listen("tcp",addr);if err!=nil{return fail(err)}
 handler:=NewProxy(target,engine,func(r *http.Request,d Decision){
  p.requests.Add(1)
  if d.Partial{p.partial.Add(1)}
  if d.Status!=0{p.blocks.Add(1)}
  if len(d.RuleIDs)==0&&!(d.Partial&&d.WouldBlock!=nil&&*d.WouldBlock){return}
  if len(d.RuleIDs)==0{d.Category="protocol"}
  p.matches.Add(1)
  if p.logs==nil{return}
  ip,_,_:=net.SplitHostPort(r.RemoteAddr)
  action:="detect";if d.Status!=0{action="block"}
  p.logs.RecordPreview(waflog.Event{ClientIP:ip,Method:r.Method,RuleIDs:d.RuleIDs,Category:d.Category,Action:action,Score:d.Score,Threshold:d.Threshold,ThresholdReached:d.ThresholdReached,WouldBlock:d.WouldBlock,EffectiveMode:string(d.Mode),CRSVersion:CRSVersion,CorazaVersion:CorazaVersion,ProfileID:d.ProfileID,ProfileName:d.ProfileName,PolicyRevision:d.PolicyRevision,Reason:d.Reason,InterruptRuleID:d.InterruptRuleID,ResponseState:d.ResponseState,OutboundScore:d.OutboundScore,OutboundThreshold:d.OutboundThreshold,Matches:d.Matches,Path:diagnosticPath(r),Paranoia:d.Paranoia,DetectionParanoia:d.DetectionParanoia,DetectionScore:d.DetectionScore,LevelScores:d.LevelScores,DurationMS:d.DurationMS,Partial:d.Partial})
 },nil)
 srv:=&http.Server{Handler:protectedPreview(handler,addr,os.Getenv("FONU_NATIVE_PREVIEW_TOKEN")),ReadHeaderTimeout:5*time.Second,ReadTimeout:20*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:64*1024,BaseContext:withBaseContext(ctx)}
 p.server=srv;p.state.State="running";p.state.Address=addr;p.state.Error=""
 go func(){err:=srv.Serve(ln);p.mu.Lock();defer p.mu.Unlock();if err!=nil&&err!=http.ErrServerClosed{p.state.State="error";p.state.Error="测试监听异常退出"}else{p.state.State="disabled"}}()
 return nil
}
func(p *Preview)Close()error{
 p.mu.Lock();srv:=p.server;p.mu.Unlock()
 if srv==nil{return nil}
 return srv.Close()
}

type TestResult struct {
 Normal int `json:"normal_status"`
 Detect int `json:"detect_status"`
 Block int `json:"block_status"`
 Rules []int `json:"rule_ids"`
 DetectRules []int `json:"detect_rule_ids"`
 Passed bool `json:"passed"`
}
// SelfTest uses only a fixed local in-memory transport, not the network,
// user services or the real event log. It proves the engine and proxy link.
func(p *Preview)SelfTest()(TestResult,error){
 detect,err:=p.engines.Get(Detect);if err!=nil{return TestResult{},err}
 block,err:=p.engines.Get(Block);if err!=nil{return TestResult{},err}
 target:=&url.URL{Scheme:"http",Host:"preview.invalid"}
 var result TestResult
 run:=func(e *Engine,path string,record *[]int)int{
  r:=httptest.NewRequest("GET","http://example.test"+path,nil)
  r.Header.Set("User-Agent","Fonu-native-self-test")
  r.Header.Set("Accept","*/*")
  w:=httptest.NewRecorder()
  NewProxy(target,e,func(_ *http.Request,d Decision){if record!=nil{*record=d.RuleIDs}},memoryTransport{}).ServeHTTP(w,r)
  return w.Code
 }
 result.Normal=run(block,"/?q=hello",nil)
 result.Detect=run(detect,"/?q=1%27%20OR%201%3D1--",&result.DetectRules)
 result.Block=run(block,"/?q=1%27%20OR%201%3D1--",&result.Rules)
 result.Passed=result.Normal==200&&result.Detect==200&&result.Block==403&&len(result.Rules)>0&&len(result.DetectRules)>0
 return result,nil
}
