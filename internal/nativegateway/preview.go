package nativegateway

import (
 "net/http"
 "net/http/httptest"
 "net/url"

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
// Preview retains the legacy diagnostics API name, but no longer opens a
// secondary listener. Self-test uses only an isolated in-memory transport.
type Preview struct { engines Engines; logs *waflog.Store }
func NewPreview(logs *waflog.Store)*Preview{return &Preview{logs:logs}}
func(p *Preview)Status()Status{
 s:=Status{ProductionEngine:"go",State:"disabled",Mode:Off,Coraza:CorazaVersion,CRS:CRSVersion,BodyLimit:BodyLimit}
 if p.logs!=nil{s.Dropped=p.logs.Dropped()}
 return s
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
