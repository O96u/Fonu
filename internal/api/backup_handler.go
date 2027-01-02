package api

import (
	"io"
 "errors"
 "context"
 "time"
 "strings"
 "log/slog"
 "strconv"
	"net/http"
	"os"
	"path/filepath"

	"github.com/fonu/fonu/internal/backup"
)

func backupBusy(w http.ResponseWriter,r *http.Request,err error)bool{
 if !errors.Is(err,backup.ErrBusy){return false};writeError(r,w,http.StatusConflict,"备份或恢复任务正在执行，请稍后重试");return true
}

func reportBackupCreationFailure(w http.ResponseWriter,r *http.Request,err error){
 if backupBusy(w,r,err){return}
 stage,reason,message:=backup.CreationFailure(err)
 slog.WarnContext(r.Context(),"backup creation failed","module","BACKUP","stage",stage,"reason",reason,"message",message)
 status:=http.StatusInternalServerError
 if errors.Is(err,backup.ErrManualLimit){status=http.StatusConflict}
 if errors.Is(err,context.DeadlineExceeded){status=http.StatusGatewayTimeout}
 writeError(r,w,status,message)
}

type BackupHandler struct {
	svc *backup.Service
}

func NewBackupHandler(svc *backup.Service) *BackupHandler {
	return &BackupHandler{svc: svc}
}

// Key is intentionally separate from routine settings responses. It is
// available only through the authenticated, explicitly requested backup action.
func(h *BackupHandler) Key(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store, private")
 w.Header().Set("Pragma","no-cache")
 key,err:=h.svc.EncryptionKey()
 if err!=nil||key==""{writeError(r,w,http.StatusInternalServerError,"读取当前加密密钥失败");return}
 writeJSON(w,http.StatusOK,map[string]string{"key":key})
}

func (h *BackupHandler) Export(w http.ResponseWriter, r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
	ctx,cancel:=context.WithTimeout(r.Context(),10*time.Minute);defer cancel()
 path, warnings, err := h.svc.ExportWithReport(ctx)
	if err != nil {
  reportBackupCreationFailure(w,r,err)
		return
	}
	defer os.Remove(path)

	file, err := os.Open(path)
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取备份失败")
		return
	}
	defer file.Close()

	w.Header().Set("X-Fonu-Credential-Warnings",strconv.Itoa(len(warnings)))
 w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", "attachment; filename="+filepath.Base(path))
	_, _ = io.Copy(w, file)
}

func (h *BackupHandler) Restore(w http.ResponseWriter, r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
 ctx,cancel:=context.WithTimeout(r.Context(),10*time.Minute);defer cancel()
 r.Body=http.MaxBytesReader(w,r.Body,512<<20)
 controller:=http.NewResponseController(w)
 if controller.SetReadDeadline(time.Now().Add(10*time.Minute))==nil{defer controller.SetReadDeadline(time.Time{})}
 ignored,err:=h.svc.RestoreUpload(ctx,func(dst io.Writer)(string,error){return receiveRestoreMultipart(r,dst)})
 if err!=nil{if backupBusy(w,r,err){return};writeError(r,w,http.StatusBadRequest,err.Error());return}
 h.restored(w,r,ignored)
}

// Stream one archive directly to the restore service; no multipart spool file.
func receiveRestoreMultipart(r *http.Request,dst io.Writer)(string,error){
 reader,err:=r.MultipartReader();if err!=nil{return "",errors.New("上传文件无效")}
 var key string
 seenFile,seenKey:=false,false
 for{
  part,err:=reader.NextPart()
  if err==io.EOF{break}
  if err!=nil{return "",errors.New("上传文件无效")}
  switch part.FormName(){
  case "file":
   if seenFile{return "",errors.New("只能上传一个备份文件")};seenFile=true
   if _,err:=io.Copy(dst,part);err!=nil{return "",err}
  case "original_key":
   if seenKey{return "",errors.New("原始密钥重复")};seenKey=true
   raw,err:=io.ReadAll(io.LimitReader(part,4097));if err!=nil||len(raw)>4096{return "",errors.New("原始密钥过长或无效")}
   key=strings.TrimSpace(string(raw))
  default:return "",errors.New("未知的备份上传字段")
  }
  if err:=part.Close();err!=nil{return "",err}
 }
 if !seenFile{return "",errors.New("请选择备份文件")}
 return key,nil
}

func(h *BackupHandler)restored(w http.ResponseWriter,r *http.Request,ignored []string){
 clearSessionCookie(w, r)
 if ignored==nil{ignored=[]string{}}
 writeJSON(w,http.StatusOK,map[string]any{"message":"备份已校验，重启后恢复，请重新登录。","ignored":ignored})
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	h.svc.NotifyRestored()
}

func(h *BackupHandler)CredentialStatus(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store, private")
 ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
 report,err:=h.svc.CredentialStatus(ctx)
 if err!=nil{writeError(r,w,500,"无法检查加密凭据，请稍后重试");return}
 writeJSON(w,200,report)
}
func(h *BackupHandler)ListLocal(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 rows,err:=h.svc.ListLocal();if err!=nil{if backupBusy(w,r,err){return};writeError(r,w,500,"读取本地备份失败");return};writeJSON(w,200,rows)
}
func(h *BackupHandler)CreateLocal(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 ctx,cancel:=context.WithTimeout(r.Context(),10*time.Minute);defer cancel()
 row,err:=h.svc.CreateLocal(ctx);if err!=nil{reportBackupCreationFailure(w,r,err);return};writeJSON(w,201,row)
}
func(h *BackupHandler)DownloadLocal(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 f,err:=h.svc.OpenLocal(r.PathValue("name"));if err!=nil{if backupBusy(w,r,err){return};writeError(r,w,404,"备份不存在");return};defer f.Close()
 info,err:=f.Stat();if err!=nil{writeError(r,w,500,"读取失败");return}
 w.Header().Set("Content-Type","application/gzip")
 w.Header().Set("Content-Disposition","attachment; filename="+info.Name())
 http.ServeContent(w,r,info.Name(),info.ModTime(),f)
}
func(h *BackupHandler)DeleteLocal(w http.ResponseWriter,r *http.Request){
 if err:=h.svc.DeleteLocal(r.PathValue("name"));err!=nil{if backupBusy(w,r,err){return};writeError(r,w,400,"删除备份失败");return};writeJSON(w,200,map[string]string{"message":"已删除"})
}
func(h *BackupHandler)RestoreLocal(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 ctx,cancel:=context.WithTimeout(r.Context(),10*time.Minute);defer cancel()
 ignored,err:=h.svc.RestoreLocalWithReport(ctx,r.PathValue("name"));if err!=nil{if backupBusy(w,r,err){return};writeError(r,w,400,err.Error());return};h.restored(w,r,ignored)
}
