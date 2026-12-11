package api

import(
 "context"
 "net/http"
 "time"
)

// ClearSource is restricted to fixed log families and protected by the normal
// admin authentication middleware. Never accepts a user-provided file path.
func(h *LogsHandler) ClearSource(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 source:=r.PathValue("source")
 raw:=r.URL.Query().Get("clear_stats")
 if (raw!=""&&raw!="0"&&raw!="1")||(raw=="1"&&source!="access"){writeError(r,w,http.StatusBadRequest,"无效清理选项");return}
 clearStats:=raw=="1"
 ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second);defer cancel()
 if !h.maintenanceMu.TryLock(){writeError(r,w,http.StatusConflict,"日志正在清理，请稍后重试");return};defer h.maintenanceMu.Unlock()
 var deleted int64
 var err error
 switch source{
 case "system":
  if h.appWriter==nil{writeError(r,w,http.StatusServiceUnavailable,"系统日志写入器未初始化");return}
  err=h.appWriter.Maintain(ctx,time.Time{},true)
 case "access":
  if h.ingest==nil{writeError(r,w,http.StatusServiceUnavailable,"访问日志存储未初始化");return}
  if h.ingest.BackfillActive(){writeError(r,w,http.StatusConflict,"历史访问日志正在迁移，请稍后重试");return}
  deleted,err=h.ingest.ClearAccess(ctx,clearStats)
  if clearStats&&h.analytics!=nil{h.analytics.InvalidateAccessOverview()}
 case "frp":
  if h.frp==nil{writeError(r,w,http.StatusServiceUnavailable,"FRP 服务未初始化");return}
  err=h.frp.MaintainLogs(ctx,time.Time{},true)
 default:writeError(r,w,http.StatusBadRequest,"未知日志类型");return
 }
 // Even a partial file failure changes the actual count.
 h.invalidateLogSummary()
 if err!=nil{writeError(r,w,http.StatusConflict,"清空日志未完成："+err.Error());return}
 result:=map[string]any{"cleared":true,"statistics_cleared":clearStats}
 if source=="access"{result["deleted"]=deleted} // SQLite rows only; legacy files are also cleared.
 writeJSON(w,http.StatusOK,result)
}
