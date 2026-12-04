package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/fonu/fonu/internal/analytics"
)

type AnalyticsHandler struct {
	svc *analytics.Service
}

func NewAnalyticsHandler(svc *analytics.Service) *AnalyticsHandler {
	return &AnalyticsHandler{svc: svc}
}

func (h *AnalyticsHandler) Overview(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeJSON(w, http.StatusOK, analytics.Overview{})
		return
	}
	rangeKey := r.URL.Query().Get("range")
	out, err := h.svc.OverviewFor(r.Context(),rangeKey,r.URL.Query().Get("scope")=="summary")
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取访问统计失败", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func(h *AnalyticsHandler) Detail(w http.ResponseWriter,r *http.Request){
 q:=r.URL.Query()
 at,err:=time.Parse(time.RFC3339,q.Get("at"));if err!=nil{writeError(r,w,http.StatusBadRequest,"无效统计时间");return}
 offset:=0
 if raw:=q.Get("offset");raw!=""{offset,err=strconv.Atoi(raw);if err!=nil||offset<0{writeError(r,w,http.StatusBadRequest,"无效分页");return}}
 limit:=50
 if raw:=q.Get("limit");raw!=""{limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>100{writeError(r,w,http.StatusBadRequest,"无效每页条数");return}}
 key,metric:=q.Get("range"),q.Get("metric")
 if (key!="1h"&&key!="24h"&&key!="7d")||(metric!="requests"&&metric!="ips"&&metric!="blocked"&&metric!="scan"){writeError(r,w,http.StatusBadRequest,"无效统计范围或指标");return}
 out,err:=h.svc.Detail(r.Context(),key,metric,at,offset,limit)
 if err!=nil{writeError(r,w,http.StatusBadRequest,"读取统计明细失败",err);return}
 writeJSON(w,http.StatusOK,out)
}
