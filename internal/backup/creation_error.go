package backup

import (
 "context"
 "errors"
 "os"
 "syscall"
)

var ErrManualLimit=errors.New("手动备份已达 30 份，请删除旧备份后再创建")

type createError struct{ stage string; cause error }
func(e *createError)Error()string{return e.stage+": "+e.cause.Error()}
func(e *createError)Unwrap()error{return e.cause}
func creationStage(stage string,err error)error{return &createError{stage,err}}

// CreationFailure reports only fixed, non-sensitive diagnostic messages. Never
// expose raw SQLite errors, paths, credential material or configuration values.
func CreationFailure(err error)(stage,reason,message string){
 stage="create"
 var e *createError
 if errors.As(err,&e){stage=e.stage}
 label:=map[string]string{"directory":"准备备份目录","key":"读取加密密钥","snapshot":"创建数据库快照","credentials":"校验加密凭据","certs":"读取证书文件","gateway":"读取网关配置","archive":"写入备份文件","publish":"保存本地备份"}[stage]
 if label==""{label="创建备份"}
 if errors.Is(err,ErrManualLimit){return "limit","manual_limit",ErrManualLimit.Error()}
 if errors.Is(err,context.DeadlineExceeded){return stage,"timeout",label+"超时，请检查系统负载后重试"}
 if errors.Is(err,context.Canceled){return stage,"canceled",label+"已取消"}
 if errors.Is(err,syscall.ENOSPC){return stage,"disk_full",label+"失败：磁盘剩余空间不足"}
 if errors.Is(err,os.ErrPermission)||errors.Is(err,syscall.EROFS){return stage,"permission",label+"失败：目录或文件权限不足，或数据卷为只读"}
 var sqlite interface{Code()int}
 if errors.As(err,&sqlite){
  switch sqlite.Code()&255{
  case 5,6:return stage,"sqlite_busy",label+"失败：数据库正在忙，请稍后重试"
  case 13:return stage,"disk_full",label+"失败：数据库所在磁盘空间不足"
  case 8,14:return stage,"sqlite_open",label+"失败：无法打开或写入数据库，请检查数据目录权限及磁盘空间"
  case 11,26:return stage,"sqlite_invalid",label+"失败：数据库完整性异常，请检查系统日志"
  }
 }
 if stage=="credentials"{return stage,"credential_check",label+"失败：当前加密凭据无法通过校验，请检查 DDNS、FRP、通知或证书部署凭据，勿删除原有数据"}
 if stage=="key"{return stage,"key_read",label+"失败：无法读取当前加密密钥"}
 if errors.Is(err,os.ErrNotExist){return stage,"missing_file",label+"失败：所需文件不存在"}
 return stage,"failed",label+"失败，请查看系统日志（BACKUP）"
}
