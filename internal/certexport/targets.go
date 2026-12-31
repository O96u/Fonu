//go:build !fnstore

package certexport

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "io"
 "os"
 "path"
 "path/filepath"
 "strings"
 "time"
 certstore "github.com/fonu/fonu/internal/certificate"
)
func digestParts(parts ...string)string{h:=sha256.New();for _,p:=range parts{fmt.Fprintf(h,"%d:",len(p));io.WriteString(h,p)};return hex.EncodeToString(h.Sum(nil))}
func pairDigest(dir string)(string,error){
 h:=sha256.New()
 for _,name:=range []string{certFileName,keyFileName}{
  p:=filepath.Join(dir,name);info,err:=os.Lstat(p);if err!=nil{return "",err};if !info.Mode().IsRegular()||info.Size()>1<<20{return "",fmt.Errorf("证书源文件无效")}
  f,err:=os.Open(p);if err!=nil{return "",err}
  fmt.Fprintf(h,"%s:%d:",name,info.Size());_,err=io.Copy(h,io.LimitReader(f,1<<20+1));f.Close();if err!=nil{return "",err}
 }
 return hex.EncodeToString(h.Sum(nil)),nil
}
func(s *Service) target(ctx context.Context,domain,channel,target,generation string,verify func()bool,work func()error)error{
 done,err:=s.certs.DeploymentDone(ctx,domain,channel,target,generation);if err!=nil{return err}
 if done&&(verify==nil||verify()){return nil}
 if err=ctx.Err();err!=nil{return err}
 err=work()
 detail:="";if err!=nil{detail="部署失败，请检查目录权限、连接与重载命令"}
 saveCtx,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel()
 if saveErr:=s.certs.SaveDeploymentTarget(saveCtx,domain,channel,target,generation,err==nil,detail);saveErr!=nil{return fmt.Errorf("记录部署状态失败：%w",saveErr)}
 return err
}
func(s *Service) syncLocalTargets(ctx context.Context,rec certstore.Record,names []string,display string)error{
 if len(names)==0{return fmt.Errorf("证书存储目录缺失")}
 root:=s.cfg.CertsDir()
 var generationParts []string
 var firstErr error
 for _,name:=range names{
  src:=filepath.Join(root,name)
  digest,err:=pairDigest(src);if err!=nil{return err}
  for _,target:=range rec.Export.Targets{
   dst:=filepath.Join(target,name)
   generationParts=append(generationParts,dst,digest)
   err=s.target(ctx,rec.Domain,"local",dst,digest,func()bool{
    if ValidateTargetPath(target,root)!=nil||rejectSymlinkPath(dst)!=nil{return false}
    entries,e:=listLocalNames(dst);if e!=nil{return false};for _,entry:=range entries{if strings.HasPrefix(entry,".fonu-pair-")||strings.HasPrefix(entry,".fonu-stage-")||strings.HasPrefix(entry,".fonu-backup-")||strings.HasPrefix(entry,".fonu-commit-"){return false}}
    got,e:=pairDigest(dst);return e==nil&&got==digest
   },func()error{
    if err:=ValidateTargetPath(target,root);err!=nil{return err}
    if err:=rejectSymlinkPath(dst);err!=nil{return err}
    return copyPEMPair(src,dst)
   })
   if err!=nil&&firstErr==nil{firstErr=err}
  }
 }
 if firstErr!=nil{return firstErr}
 hook:=rec.Export.OnChangeShell
 if strings.TrimSpace(hook)==""{return nil}
 generation:=digestParts(append(generationParts,hook,display)...)
 meta:=metaForStorage(root,names[0],display,false)
 meta.TargetDir=filepath.Join(rec.Export.Targets[0],names[0])
 meta.TargetCertFile=filepath.Join(meta.TargetDir,certFileName);meta.TargetKeyFile=filepath.Join(meta.TargetDir,keyFileName)
 return s.target(ctx,rec.Domain,"local-hook","重载命令",generation,nil,func()error{return runOnChangeShell(ctx,hook,meta,s.logger)})
}
func(s *Service) syncSSHTargets(ctx context.Context,rec certstore.Record,cfg certstore.SSHExportConfig,names []string,display string)error{
 if len(names)==0{return fmt.Errorf("证书存储目录缺失")}
 var firstErr error
 identity:=fmt.Sprintf("%d:%s@%s:%d:%s",rec.Export.SSH.HostID,cfg.Username,cfg.Host,cfg.Port,cfg.HostKeyFingerprint)
 var parts []string
 upload:=cfg;upload.OnUploadShell=""
 for _,name:=range names{
  digest,err:=pairDigest(filepath.Join(s.cfg.CertsDir(),name));if err!=nil{return err}
  remote:=identity+":"+path.Join(cfg.RemoteDir,name)
  generation:=digestParts(remote,digest)
  parts=append(parts,generation)
  err=s.target(ctx,rec.Domain,"ssh",remote,generation,nil,func()error{return syncSSHUpload(ctx,upload,s.cfg.CertsDir(),[]string{name},display,false)})
  if err!=nil&&firstErr==nil{firstErr=err}
 }
 if firstErr!=nil{return firstErr}
 if strings.TrimSpace(cfg.OnUploadShell)==""{return nil}
 return s.target(ctx,rec.Domain,"ssh-hook",identity+":"+cfg.RemoteDir,digestParts(append(parts,cfg.OnUploadShell,display)...),nil,func()error{return runSSHHook(ctx,cfg,sshMetaForStorage(cfg.RemoteDir,names[0],display))})
}
