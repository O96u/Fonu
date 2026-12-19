package api

import (
 "context"
 "encoding/json"
 "net/http"
 "time"
)
func(h *LogsHandler) WAFReviewGroups(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if h.waf==nil{writeError(r,w,http.StatusServiceUnavailable,"WAF 日志存储未初始化");return}
 ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
 if !h.acquireHistory(ctx){writeError(r,w,http.StatusServiceUnavailable,"日志查询繁忙，请重试");return}
 defer func(){<-h.historyGate}()
 query:=h.waf.ReviewGroups24h
 if r.URL.Query().Get("totals")=="1"{query=h.waf.ReviewTotals24h}
 result,err:=query(ctx);if err!=nil{writeError(r,w,http.StatusServiceUnavailable,"读取命中分析失败，请重试");return}
 writeJSON(w,http.StatusOK,result)
}
func(h *LogsHandler) ReviewWAFBatch(w http.ResponseWriter,r *http.Request){
 if h.waf==nil{writeError(r,w,http.StatusServiceUnavailable,"WAF 日志存储未初始化");return}
 var req struct{IDs []int64 `json:"ids"`;Review string `json:"review"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192)).Decode(&req);err!=nil||len(req.IDs)<1||len(req.IDs)>100||(req.Review!="false_positive"&&req.Review!="confirmed_attack"&&req.Review!=""){writeError(r,w,http.StatusBadRequest,"无效批量审核");return}
 seen:=map[int64]bool{}
 for _,id:=range req.IDs{if id<1||seen[id]{writeError(r,w,http.StatusBadRequest,"无效事件 ID");return};seen[id]=true}
 ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
 n,err:=h.waf.SetReviews(ctx,req.IDs,req.Review);if err!=nil{writeError(r,w,http.StatusConflict,"批量审核未保存，请刷新并重试");return}
 writeJSON(w,http.StatusOK,map[string]int{"updated":n})
}
