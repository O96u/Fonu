//go:build !fnstore

package certexport

import(
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"

 "github.com/google/uuid"
)

type pairOps struct{
 stat func(string)(os.FileInfo,error)
 rename func(string,string)error
 remove func(string)error
 write func(string,[]byte)error
 list func(string)([]string,error)
 read func(string)([]byte,error)
}
type pairJournal struct{
 ID string `json:"id"`
 Existing [2]bool `json:"existing"`
}
var pemNames=[2]string{certFileName,keyFileName}
const journalPrefix=".fonu-pair-"
func journalName(id string)string{return journalPrefix+id+".json"}
func commitName(id string)string{return ".fonu-commit-"+id}
func stageName(id,name string)string{return ".fonu-stage-"+id+"-"+name}
func backupName(id,name string)string{return ".fonu-backup-"+id+"-"+name}
func existsRegular(ops pairOps,p string)(bool,error){
 info,err:=ops.stat(p);if os.IsNotExist(err){return false,nil};if err!=nil{return false,err};if !info.Mode().IsRegular(){return false,fmt.Errorf("证书目标或恢复文件不是普通文件")};return true,nil
}
func removeRegular(ops pairOps,p string)error{exists,err:=existsRegular(ops,p);if err!=nil{return err};if !exists{return nil};return ops.remove(p)}
// Recover only a transaction identified by a valid journal. Older or ambiguous
// recovery files are deliberately retained for explicit operator inspection.
func recoverPair(dir string,join func(...string)string,ops pairOps)error{
 names,err:=ops.list(dir);if err!=nil{return err}
 journals:=[]string{};for _,n:=range names{if strings.HasPrefix(n,journalPrefix){journals=append(journals,n)}}
 if len(journals)>1{return fmt.Errorf("发现多个证书恢复事务，请先人工检查")}
 if len(journals)==0{
  for _,n:=range names{if strings.HasPrefix(n,".fonu-backup-")||strings.HasPrefix(n,".fonu-stage-")||strings.HasPrefix(n,".fonu-commit-"){return fmt.Errorf("存在无法识别的旧证书恢复文件，已保留，请先人工检查")}}
  return nil
 }
 n:=journals[0];id:=strings.TrimSuffix(strings.TrimPrefix(n,journalPrefix),".json")
 parsed,e:=uuid.Parse(id);if e!=nil||parsed.String()!=id||n!=journalName(id){return fmt.Errorf("证书恢复记录无效")}
 allowed:=map[string]bool{n:true,commitName(id):true}
 for _,name:=range pemNames{allowed[stageName(id,name)]=true;allowed[backupName(id,name)]=true}
 for _,name:=range names{if (strings.HasPrefix(name,".fonu-stage-")||strings.HasPrefix(name,".fonu-backup-")||strings.HasPrefix(name,".fonu-commit-"))&&!allowed[name]{return fmt.Errorf("存在其他证书恢复文件，已保留，请先人工检查")}}
 p:=join(dir,n);info,err:=ops.stat(p);if err!=nil||!info.Mode().IsRegular()||info.Size()>4096{return fmt.Errorf("证书恢复记录不可读取")}
 raw,err:=ops.read(p);if err!=nil{return err};var j pairJournal
 if len(raw)>4096||json.Unmarshal(raw,&j)!=nil||j.ID!=id{return fmt.Errorf("证书恢复记录损坏")}
 return finishPair(dir,join,ops,j)
}
// A commit marker is created only after both destinations are published. If
// missing, restore the original generation; after a disconnect, the next
// attempt can resume rollback. Assumes the deployment directory has one writer.
func finishPair(dir string,join func(...string)string,ops pairOps,j pairJournal)error{
 marker:=join(dir,commitName(j.ID));committed,err:=existsRegular(ops,marker);if err!=nil{return err}
 for i:=len(pemNames)-1;i>=0;i--{
  name:=pemNames[i];dst:=join(dir,name);stage:=join(dir,stageName(j.ID,name));backup:=join(dir,backupName(j.ID,name))
  hasDst,e:=existsRegular(ops,dst);if e!=nil{return e}
  hasBackup,e:=existsRegular(ops,backup);if e!=nil{return e}
  hasStage,e:=existsRegular(ops,stage);if e!=nil{return e}
  if committed{
   if !hasDst||hasStage{return fmt.Errorf("已提交证书事务状态异常，恢复文件已保留")}
   continue
  }
  if j.Existing[i]{
   if hasBackup{if err=removeRegular(ops,dst);err!=nil{return err};if err=ops.rename(backup,dst);err!=nil{return err}}else if !hasDst{return fmt.Errorf("旧证书缺失，恢复文件已保留")}
  }else{
   if hasBackup{return fmt.Errorf("证书恢复状态冲突")}
   if hasStage&&hasDst{return fmt.Errorf("证书目录存在并发修改，恢复文件已保留")}
   if !hasStage&&hasDst{if err=removeRegular(ops,dst);err!=nil{return err}}
  }
 }
 // Once rolled back or committed, clean stage/backup files. A committed
 // journal is removed before the marker; a lone marker is retained safely.
 for _,name:=range pemNames{
  if err=removeRegular(ops,join(dir,stageName(j.ID,name)));err!=nil{return err}
  if err=removeRegular(ops,join(dir,backupName(j.ID,name)));err!=nil{return err}
 }
 if err=removeRegular(ops,join(dir,journalName(j.ID)));err!=nil{return err}
 return removeRegular(ops,marker)
}
func publishPEMPair(srcDir,dstDir string,join func(...string)string,ops pairOps)(err error){
 // Read both source files before making any destination changes.
 var data [2][]byte
 for i,name:=range pemNames{
  p:=filepath.Join(srcDir,name);info,e:=os.Lstat(p);if e!=nil{return e};if !info.Mode().IsRegular()||info.Size()>1<<20{return fmt.Errorf("证书源文件无效")}
  data[i],e=os.ReadFile(p);if e!=nil{return e};if len(data[i])>1<<20{return fmt.Errorf("证书源文件过大")}
 }
 if err=recoverPair(dstDir,join,ops);err!=nil{return err}
 j:=pairJournal{ID:uuid.NewString()}
 for i,name:=range pemNames{j.Existing[i],err=existsRegular(ops,join(dstDir,name));if err!=nil{return err}}
 raw,err:=json.Marshal(j);if err!=nil{return err}
 if err=ops.write(join(dstDir,journalName(j.ID)),raw);err!=nil{return err}
 defer func(){if e:=finishPair(dstDir,join,ops,j);e!=nil{err=errors.Join(err,fmt.Errorf("证书事务恢复未完成，已保留恢复文件：%w",e))}}()
 for i,name:=range pemNames{if err=ops.write(join(dstDir,stageName(j.ID,name)),data[i]);err!=nil{return err}}
 for i,name:=range pemNames{
  dst:=join(dstDir,name);if j.Existing[i]{if err=ops.rename(dst,join(dstDir,backupName(j.ID,name)));err!=nil{return err}}
  if err=ops.rename(join(dstDir,stageName(j.ID,name)),dst);err!=nil{return err}
 }
 return ops.write(join(dstDir,commitName(j.ID)),[]byte("committed"))
}
