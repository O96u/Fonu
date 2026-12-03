package backup

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
 "regexp"
 "sort"
 "strings"
 "time"
)

const maxManualBackups=30
var localName=regexp.MustCompile(`^fonu-(manual|auto)-[0-9]{8}-[0-9]{6}-[a-zA-Z0-9]+[.]tar[.]gz$`)

type LocalBackup struct {
 Name string `json:"name"`
 Kind string `json:"kind"`
 Size int64 `json:"size"`
 CreatedAt time.Time `json:"created_at"`
 CredentialWarnings []string `json:"credential_warnings,omitempty"`
}
func(s *Service)localDir()(string,error){
 base:=filepath.Join(s.dataDir,"backups")
 dir:=filepath.Join(base,"local")
 for _,p:=range []string{base,dir}{
  if err:=os.Mkdir(p,0700);err!=nil&&!os.IsExist(err){return "",err}
  info,err:=os.Lstat(p);if err!=nil{return "",err};if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return "",fmt.Errorf("备份目录无效")}
 }
 if err:=os.Chmod(dir,0700);err!=nil{return "",err}
 return dir,nil
}
func(s *Service)listLocked()([]LocalBackup,error){
 dir,err:=s.localDir();if err!=nil{return nil,err}
 entries,err:=os.ReadDir(dir);if err!=nil{return nil,err}
 out:=[]LocalBackup{}
 for _,e:=range entries{
  if !localName.MatchString(e.Name())||!e.Type().IsRegular(){continue}
  info,err:=e.Info();if err!=nil{return nil,err}
  if !info.Mode().IsRegular()||info.Size()==0{continue}
  kind:="manual";if strings.HasPrefix(e.Name(),"fonu-auto-"){kind="auto"}
  out=append(out,LocalBackup{Name:e.Name(),Kind:kind,Size:info.Size(),CreatedAt:info.ModTime().UTC(),CredentialWarnings:readBackupWarnings(filepath.Join(dir,e.Name()))})
 }
 sort.Slice(out,func(i,j int)bool{if out[i].CreatedAt.Equal(out[j].CreatedAt){return out[i].Name>out[j].Name};return out[i].CreatedAt.After(out[j].CreatedAt)})
 return out,nil
}
func(s *Service) ListLocal()([]LocalBackup,error){if !s.mu.TryLock(){return nil,ErrBusy};defer s.mu.Unlock();return s.listLocked()}
func(s *Service)localPath(name string)(string,error){
 if !localName.MatchString(name){return "",os.ErrNotExist}
 dir,err:=s.localDir();if err!=nil{return "",err}
 path:=filepath.Join(dir,name)
 info,err:=os.Lstat(path);if err!=nil{return "",err}
 if !info.Mode().IsRegular(){return "",os.ErrNotExist}
 return path,nil
}
func(s *Service)CreateLocal(ctx context.Context)(LocalBackup,error){
 if !s.mu.TryLock(){return LocalBackup{},ErrBusy};defer s.mu.Unlock()
 rows,err:=s.listLocked();if err!=nil{return LocalBackup{},creationStage("directory",err)}
 n:=0;for _,row:=range rows{if row.Kind=="manual"{n++}}
 if n>=maxManualBackups{return LocalBackup{},ErrManualLimit}
 return s.createLocked(ctx,"manual")
}
func(s *Service)createLocked(ctx context.Context,kind string)(LocalBackup,error){
 dir,err:=s.localDir();if err!=nil{return LocalBackup{},creationStage("directory",err)}
 path,warnings,err:=s.exportLocked(ctx);if err!=nil{return LocalBackup{},err}
 defer os.Remove(path)
 if err:=ctx.Err();err!=nil{return LocalBackup{},err}
 name:=strings.Replace(filepath.Base(path),"fonu-backup-","fonu-"+kind+"-",1)
 if !localName.MatchString(name){return LocalBackup{},creationStage("publish",fmt.Errorf("备份名称无效"))}
 dest:=filepath.Join(dir,name)
 if _,err:=os.Lstat(dest);err==nil{return LocalBackup{},creationStage("publish",fmt.Errorf("备份名称冲突"))}else if !os.IsNotExist(err){return LocalBackup{},creationStage("publish",err)}
 if len(warnings)>0{if err:=writeBackupWarnings(dest,warnings);err!=nil{return LocalBackup{},creationStage("publish",err)}}
 if err:=os.Rename(path,dest);err!=nil{_ = os.Remove(dest+".report.json");return LocalBackup{},creationStage("publish",err)}
 info,err:=os.Stat(dest);if err!=nil{return LocalBackup{},creationStage("publish",err)}
 return LocalBackup{Name:name,Kind:kind,Size:info.Size(),CreatedAt:info.ModTime().UTC(),CredentialWarnings:warnings},nil
}
// AutoBackup runs at most once every 24 hours across restarts. Only automatic
// archives are pruned, and only after a valid replacement has been written.
func(s *Service)AutoBackup(ctx context.Context,keep int)error{
 if keep<1||keep>30{return fmt.Errorf("自动备份保留数量无效")}
 if !s.mu.TryLock(){return nil};defer s.mu.Unlock()
 rows,err:=s.listLocked();if err!=nil{return err}
 for _,row:=range rows{if row.Kind=="auto"&&time.Since(row.CreatedAt)<24*time.Hour{return nil}}
 created,err:=s.createLocked(ctx,"auto");if err!=nil{return err}
 rows,err=s.listLocked();if err!=nil{return err}
 count:=0
 for _,row:=range rows{
  if row.Kind!="auto"{continue}
  // A degraded backup must not evict a previously healthy/unknown archive.
  // Bound degraded archives independently until a healthy backup succeeds.
  if len(created.CredentialWarnings)>0&&len(row.CredentialWarnings)==0{continue}
  count++;if count<=keep{continue}
  if err:=ctx.Err();err!=nil{return err}
  path,err:=s.localPath(row.Name);if err!=nil{return err};if err:=removeBackupFiles(path);err!=nil{return err}
 }
 return nil
}
func(s *Service) OpenLocal(name string)(*os.File,error){
 if !s.mu.TryLock(){return nil,ErrBusy};defer s.mu.Unlock()
 path,err:=s.localPath(name);if err!=nil{return nil,err}
 f,err:=os.Open(path);if err!=nil{return nil,err}
 info,err:=f.Stat();if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,os.ErrNotExist}
 return f,nil
}
func(s *Service) DeleteLocal(name string)error{if !s.mu.TryLock(){return ErrBusy};defer s.mu.Unlock();path,err:=s.localPath(name);if err!=nil{return err};return removeBackupFiles(path)}
func(s *Service) RestoreLocal(ctx context.Context,name string)error{_,err:=s.RestoreLocalWithReport(ctx,name);return err}
func(s *Service) RestoreLocalWithReport(ctx context.Context,name string)([]string,error){if !s.mu.TryLock(){return nil,ErrBusy};defer s.mu.Unlock();path,err:=s.localPath(name);if err!=nil{return nil,err};var ignored []string;err=s.restoreLocked(ctx,path,"",&ignored);return ignored,err}
