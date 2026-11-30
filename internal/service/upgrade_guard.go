package service

import (
 "fmt"
 "os"
 "path/filepath"
 "strings"
)

// Only v2 upgrade inspection uses this path. The native gateway never
// generates, restores, parses or executes historical HTTP configuration.
func hasUnconvertedGlobalConfig(dir string)(bool,error){
 path:=filepath.Join(dir,"custom","global.conf")
 info,err:=os.Lstat(path)
 if os.IsNotExist(err){return false,nil}
 if err!=nil{return false,err}
 if !info.Mode().IsRegular()||info.Size()>16<<20{return false,fmt.Errorf("历史全局配置文件无效，请先在 v2 完成迁移")}
 data,err:=os.ReadFile(path);if err!=nil{return false,err}
 raw:=strings.TrimSpace(string(data))
 // Historical auto-generated default; any other content requires review.
 const historicalDefault=`# 全局 http 块片段（自动生成）
# 上传大小限制（全局默认 50M，单条规则可在 server 块覆盖）
client_max_body_size 50m;
`
 return raw!=""&&raw!=strings.TrimSpace(historicalDefault),nil
}
