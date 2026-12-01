package nativegateway

import (
 "context"
 "net/http"
 "net/netip"
)

// Private geography exemptions are deliberately absent. A service entry
// takes precedence over the global list only when that entry matches.
type whitelistPolicy struct{
 global,local,trusted prefixes
 globalMode,localMode string
}
func(p whitelistPolicy)mode(ip netip.Addr)string{
 if p.local.contains(ip){return p.localMode}
 if p.global.contains(ip){return p.globalMode}
 return ""
}
func(p whitelistPolicy)exemptsBan(ip netip.Addr)bool{return !p.trusted.contains(ip)&&p.mode(ip)!=""}
type whitelistModeKey struct{}
func withWhitelistMode(ctx context.Context,mode string)context.Context{
 return context.WithValue(ctx,whitelistModeKey{},mode)
}
func requestWhitelistMode(r *http.Request)string{mode,_:=r.Context().Value(whitelistModeKey{}).(string);return mode}

// The decision never comes from a request header. The ordinary proxy
// retains all independent access and request-size checks in policy().
func chooseWhitelistProxy(normal,detect,skip http.Handler,canDetect bool)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  switch requestWhitelistMode(r){
  case "off":
   if m:=metricsFor(r);m!=nil{m.wafWhitelistSkip.Add(1)}
   skip.ServeHTTP(w,r)
  case "detect":
   if !canDetect{normal.ServeHTTP(w,r);return}
   if m:=metricsFor(r);m!=nil{m.wafWhitelistDetect.Add(1)}
   detect.ServeHTTP(w,r)
  default:normal.ServeHTTP(w,r)
  }
 })
}
