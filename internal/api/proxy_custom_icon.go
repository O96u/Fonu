package api

import (
 "bytes"
 "database/sql"
 "errors"
 "fmt"
 "image"
 _ "image/gif"
 _ "image/jpeg"
 "image/png"
 "io"
 "net/http"
)

var customIconSlots=make(chan struct{},4)
func normalizeCustomIcon(raw []byte)([]byte,error){
 if len(raw)==0||len(raw)>faviconMax{return nil,fmt.Errorf("图标需小于 256 KiB")}
 cfg,format,err:=image.DecodeConfig(bytes.NewReader(raw))
 if err!=nil||(format!="png"&&format!="jpeg"&&format!="gif")||cfg.Width<1||cfg.Height<1||cfg.Width>512||cfg.Height>512{return nil,fmt.Errorf("仅支持 PNG/JPEG/GIF，最大 512×512 像素")}
 img,_,err:=image.Decode(bytes.NewReader(raw));if err!=nil{return nil,fmt.Errorf("无法解析图标")}
 var out bytes.Buffer
 if err=png.Encode(&out,img);err!=nil{return nil,err}
 if out.Len()>faviconMax{return nil,fmt.Errorf("转换后的 PNG 超过 256 KiB，请缩小图标")}
 return out.Bytes(),nil
}
func(h *ProxyHandler) SetFavicon(w http.ResponseWriter,r *http.Request){
 id,err:=parseID(r.PathValue("id"));if err!=nil{http.NotFound(w,r);return}
 select{case customIconSlots<-struct{}{}:defer func(){<-customIconSlots}();default:writeError(r,w,http.StatusServiceUnavailable,"图标处理繁忙");return}
 raw,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,faviconMax));if err!=nil{writeError(r,w,http.StatusRequestEntityTooLarge,"图标超过大小限制或读取失败");return}
 data,err:=normalizeCustomIcon(raw);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
 h.saveFavicon(w,r,id,data)
}
func(h *ProxyHandler) ResetFavicon(w http.ResponseWriter,r *http.Request){
 id,err:=parseID(r.PathValue("id"));if err!=nil{http.NotFound(w,r);return}
 h.saveFavicon(w,r,id,nil)
}
func(h *ProxyHandler) saveFavicon(w http.ResponseWriter,r *http.Request,id int64,data []byte){
 stamp,err:=h.svc.SaveCustomFavicon(r.Context(),id,data)
 if errors.Is(err,sql.ErrNoRows){http.NotFound(w,r);return}
 if err!=nil{writeError(r,w,http.StatusBadRequest,"保存图标失败，请检查容量及系统日志");return}
 writeJSON(w,http.StatusOK,map[string]string{"updated_at":stamp})
}
