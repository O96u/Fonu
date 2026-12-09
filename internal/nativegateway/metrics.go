package nativegateway

import (
 "context"
 "errors"
 "net/http"
 "sync/atomic"
)

type gatewayMetrics struct{
 requests,completed,forbidden,rateLimited,badGateway,unavailable,gatewayTimeout,upstream5xx atomic.Uint64
 wafRequests,wafBlocked,wafPartial,wafOverload,wafMicros atomic.Uint64
 whitelistRequests,wafWhitelistDetect,wafWhitelistSkip atomic.Uint64
 wafQueued,wafQueueAdmitted,wafQueueFull,wafQueueTimeout,wafQueueCanceled,wafQueueMicros,wafInspectionErrors atomic.Uint64
 wafCapacityService,wafCapacityEngine,wafCapacityGlobal,wafCapacityResponse,wafCapacityMemory atomic.Uint64
 active,wafWaiting atomic.Int64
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
 WAFQueued uint64 `json:"waf_queued"`
 WAFQueueAdmitted uint64 `json:"waf_queue_admitted"`
 WAFQueueFull uint64 `json:"waf_queue_full"`
 WAFQueueTimeout uint64 `json:"waf_queue_timeout"`
 WAFQueueCanceled uint64 `json:"waf_queue_canceled"`
 WAFQueueMicros uint64 `json:"waf_queue_micros"`
 WAFInspectionErrors uint64 `json:"waf_inspection_errors"`
 WAFCapacityService uint64 `json:"waf_capacity_service"`
 WAFCapacityEngine uint64 `json:"waf_capacity_engine"`
 WAFCapacityGlobal uint64 `json:"waf_capacity_global"`
 WAFCapacityResponse uint64 `json:"waf_capacity_response"`
 WAFCapacityMemory uint64 `json:"waf_capacity_memory"`
 WAFWaiting int64 `json:"waf_waiting"`
 WAFTransactionsActive int `json:"waf_transactions_active"`
 WAFResponseActive int `json:"waf_response_active"`
 WhitelistRequests uint64 `json:"whitelist_requests"`
 WAFWhitelistDetect uint64 `json:"waf_whitelist_detect"`
 WAFWhitelistSkip uint64 `json:"waf_whitelist_skip"`
}
func(m *gatewayMetrics)status()MetricsStatus{return MetricsStatus{Requests:m.requests.Load(),Active:m.active.Load(),Completed:m.completed.Load(),Forbidden:m.forbidden.Load(),RateLimited:m.rateLimited.Load(),BadGateway:m.badGateway.Load(),Unavailable:m.unavailable.Load(),GatewayTimeout:m.gatewayTimeout.Load(),Upstream5xx:m.upstream5xx.Load(),WAFRequests:m.wafRequests.Load(),WAFBlocked:m.wafBlocked.Load(),WAFPartial:m.wafPartial.Load(),WAFOverload:m.wafOverload.Load(),WAFMicros:m.wafMicros.Load(),WAFQueued:m.wafQueued.Load(),WAFQueueAdmitted:m.wafQueueAdmitted.Load(),WAFQueueFull:m.wafQueueFull.Load(),WAFQueueTimeout:m.wafQueueTimeout.Load(),WAFQueueCanceled:m.wafQueueCanceled.Load(),WAFQueueMicros:m.wafQueueMicros.Load(),WAFInspectionErrors:m.wafInspectionErrors.Load(),WAFCapacityService:m.wafCapacityService.Load(),WAFCapacityEngine:m.wafCapacityEngine.Load(),WAFCapacityGlobal:m.wafCapacityGlobal.Load(),WAFCapacityResponse:m.wafCapacityResponse.Load(),WAFCapacityMemory:m.wafCapacityMemory.Load(),WAFWaiting:m.wafWaiting.Load(),WAFTransactionsActive:len(wafSlots),WAFResponseActive:len(wafResponseSlots),WhitelistRequests:m.whitelistRequests.Load(),WAFWhitelistDetect:m.wafWhitelistDetect.Load(),WAFWhitelistSkip:m.wafWhitelistSkip.Load()}}
type metricsKey struct{}
func metricsFor(r *http.Request)*gatewayMetrics{if r==nil{return nil};m,_:=r.Context().Value(metricsKey{}).(*gatewayMetrics);return m}
func(m *gatewayMetrics)wrap(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 m.requests.Add(1);m.active.Add(1)
 defer func(){m.active.Add(-1);m.completed.Add(1)}()
 next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),metricsKey{},m)))
})}

func(m *gatewayMetrics)recordWAFCapacity(err error){
 m.wafOverload.Add(1)
 var capacity *wafCapacityError
 if !errors.As(err,&capacity){return}
 switch capacity.kind{case "queue_full":m.wafQueueFull.Add(1);case "queue_timeout":m.wafQueueTimeout.Add(1)}
 switch capacity.resource{
 case "service":m.wafCapacityService.Add(1)
 case "engine":m.wafCapacityEngine.Add(1)
 case "global":m.wafCapacityGlobal.Add(1)
 case "response":m.wafCapacityResponse.Add(1)
 case "memory","response_memory":m.wafCapacityMemory.Add(1)
 }
}
