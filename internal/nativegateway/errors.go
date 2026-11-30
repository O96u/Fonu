package nativegateway

import (
 "fmt"
 "net/http"
 "strings"
)

// Only gateway-generated errors are rendered here. Never reflect request
// fields, upstream addresses, or raw errors. Upstream responses pass through.
func writeGatewayError(w http.ResponseWriter,r *http.Request,status int,message string){
 if m:=metricsFor(r);m!=nil{switch status{case 403:m.forbidden.Add(1);case 429:m.rateLimited.Add(1);case 502:m.badGateway.Add(1);case 503:m.unavailable.Add(1);case 504:m.gatewayTimeout.Add(1)}}
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Add("Vary","Accept")
 w.Header().Del("Content-Length")
 if !strings.Contains(strings.ToLower(r.Header.Get("Accept")),"text/html"){
  if r.Method==http.MethodHead{w.Header().Set("Content-Type","text/plain; charset=utf-8");w.WriteHeader(status);return}
  http.Error(w,message,status);return
 }
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
 w.WriteHeader(status)
 if r.Method==http.MethodHead{return}
 // StatusText is a fixed standard-library string. message is not rendered.
 _,_=fmt.Fprintf(w,`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%d %s</title><style>body{margin:0;padding:12vh 8vw;font:16px system-ui,sans-serif;color:#334155;background:#f8fafc}main{max-width:640px;margin:auto}h1{font-size:56px;margin:0;color:#0f172a}h2{font-size:24px;margin:12px 0}footer{margin-top:40px;color:#64748b}</style><main><h1>%d</h1><h2>%s</h2><p>The gateway could not complete this request.</p><footer>Fonu Gateway</footer></main></html>`,status,http.StatusText(status),status,http.StatusText(status))
}
