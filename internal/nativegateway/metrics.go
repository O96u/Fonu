package nativegateway

import (
 "context"
 "net/http"
 "sync/atomic"
)

type gatewayMetrics struct{
 requests,completed,forbidden,rateLimited,badGateway,unavailable,gatewayTimeout,upstream5xx atomic.Uint64
 wafRequests,wafBlocked,wafPartial,wafOverload,wafMicros atomic.Uint64
 whitelistRequests,wafWhitelistDetect,wafWhitelistSkip atomic.Uint64
 active atomic.Int64
}
type MetricsStatus struct{
 Requests uint64 `json:"requests"`
 Active int64 `json:"active"`
 Completed uint64 `json:"completed"`
 Forbidden uint64 `json:"forbidden"`
 RateLimited uint64 `json:"rate_limited"`
 BadGateway uint64 `json:"bad_gateway"`
 Unavailable uint64 `json:"unavailable"`
 GatewayTimeout uint64 `json:"gateway_timeout"`
 Upstream5xx uint64 `json:"upstream_5xx"`
 WAFRequests uint64 `json:"waf_requests"`
 WAFBlocked uint64 `json:"waf_blocked"`
 WAFPartial uint64 `json:"waf_partial"`
 WAFOverload uint64 `json:"waf_overload"`
 WAFMicros uint64 `json:"waf_micros"`
 WhitelistRequests uint64 `json:"whitelist_requests"`
 WAFWhitelistDetect uint64 `json:"waf_whitelist_detect"`
 WAFWhitelistSkip uint64 `json:"waf_whitelist_skip"`
}
func(m *gatewayMetrics)status()MetricsStatus{return MetricsStatus{Requests:m.requests.Load(),Active:m.active.Load(),Completed:m.completed.Load(),Forbidden:m.forbidden.Load(),RateLimited:m.rateLimited.Load(),BadGateway:m.badGateway.Load(),Unavailable:m.unavailable.Load(),GatewayTimeout:m.gatewayTimeout.Load(),Upstream5xx:m.upstream5xx.Load(),WAFRequests:m.wafRequests.Load(),WAFBlocked:m.wafBlocked.Load(),WAFPartial:m.wafPartial.Load(),WAFOverload:m.wafOverload.Load(),WAFMicros:m.wafMicros.Load(),WhitelistRequests:m.whitelistRequests.Load(),WAFWhitelistDetect:m.wafWhitelistDetect.Load(),WAFWhitelistSkip:m.wafWhitelistSkip.Load()}}
type metricsKey struct{}
func metricsFor(r *http.Request)*gatewayMetrics{if r==nil{return nil};m,_:=r.Context().Value(metricsKey{}).(*gatewayMetrics);return m}
func(m *gatewayMetrics)wrap(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 m.requests.Add(1);m.active.Add(1)
 defer func(){m.active.Add(-1);m.completed.Add(1)}()
 next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),metricsKey{},m)))
})}
