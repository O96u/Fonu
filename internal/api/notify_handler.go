package api

import (
	"encoding/json"
	"net/http"
 "strconv"

	"github.com/fonu/fonu/internal/notify"
)

type NotifyHandler struct {
	notify *notify.Service
}

func NewNotifyHandler(notifySvc *notify.Service) *NotifyHandler {
	return &NotifyHandler{notify: notifySvc}
}

func (h *NotifyHandler) Test(w http.ResponseWriter, r *http.Request) {
	if h.notify == nil {
		writeError(r, w, http.StatusInternalServerError, "通知服务未初始化")
		return
	}
	r.Body=http.MaxBytesReader(w,r.Body,1<<20)
 var req notify.TestInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := h.notify.SendTest(r.Context(), req); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error(), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "测试消息已获通知通道确认"})
}

func(h *NotifyHandler) History(w http.ResponseWriter,r *http.Request){
 if h.notify==nil{writeError(r,w,http.StatusServiceUnavailable,"通知服务未初始化");return}
 w.Header().Set("Cache-Control","no-store")
 rows,err:=h.notify.HistoryContext(r.Context())
 if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取通知历史失败",err);return}
 writeJSON(w,http.StatusOK,rows)
}

func(h *NotifyHandler) Inbox(w http.ResponseWriter,r *http.Request){
 if h.notify==nil{writeError(r,w,http.StatusServiceUnavailable,"通知服务未初始化");return}
 w.Header().Set("Cache-Control","no-store");var before int64
 if raw:=r.URL.Query().Get("before");raw!=""{var err error;before,err=strconv.ParseInt(raw,10,64);if err!=nil||before<0{writeError(r,w,http.StatusBadRequest,"无效分页");return}}
 filter:=r.URL.Query().Get("filter");if filter!=""&&filter!="all"&&filter!="unread"{writeError(r,w,http.StatusBadRequest,"无效消息筛选");return}
 category:=r.URL.Query().Get("category");switch category{case "","network","certificate","waf","security","system":default:writeError(r,w,http.StatusBadRequest,"无效消息类型");return}
 limit:=20;if raw:=r.URL.Query().Get("limit");raw!=""{var err error;limit,err=strconv.Atoi(raw);if err!=nil||limit<1||limit>100{writeError(r,w,http.StatusBadRequest,"无效分页大小");return}}
 offset:=0;if raw:=r.URL.Query().Get("offset");raw!=""{var err error;offset,err=strconv.Atoi(raw);if err!=nil||offset<0||offset>1000||before>0&&offset>0{writeError(r,w,http.StatusBadRequest,"无效分页偏移");return}}
 rows,err:=h.notify.ListInboxOffset(r.Context(),before,limit,filter=="unread",category,offset);if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取站内通知失败");return};writeJSON(w,http.StatusOK,rows)
}
func(h *NotifyHandler) ReadInbox(w http.ResponseWriter,r *http.Request){
 if h.notify==nil{writeError(r,w,http.StatusServiceUnavailable,"通知服务未初始化");return}
 var req struct{IDs []int64 `json:"ids"`}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&req);err!=nil||len(req.IDs)==0||len(req.IDs)>100{writeError(r,w,http.StatusBadRequest,"无效通知编号");return}
 for _,id:=range req.IDs{if id<=0{writeError(r,w,http.StatusBadRequest,"无效通知编号");return}}
 unread,err:=h.notify.ReadInboxIDs(r.Context(),req.IDs);if err!=nil{writeError(r,w,http.StatusInternalServerError,"更新通知已读状态失败");return}
 writeJSON(w,http.StatusOK,map[string]int{"unread":unread})
}

func(h *NotifyHandler) ReadAllInbox(w http.ResponseWriter,r *http.Request){
 if h.notify==nil{writeError(r,w,http.StatusServiceUnavailable,"通知服务未初始化");return}
 unread,err:=h.notify.ReadAllInbox(r.Context());if err!=nil{writeError(r,w,http.StatusInternalServerError,"更新通知已读状态失败");return}
 writeJSON(w,http.StatusOK,map[string]int{"unread":unread})
}
func(h *NotifyHandler) ClearReadInbox(w http.ResponseWriter,r *http.Request){
 if h.notify==nil{writeError(r,w,http.StatusServiceUnavailable,"通知服务未初始化");return}
 unread,err:=h.notify.ClearReadInbox(r.Context());if err!=nil{writeError(r,w,http.StatusInternalServerError,"清理已读通知失败");return}
 writeJSON(w,http.StatusOK,map[string]int{"unread":unread})
}
