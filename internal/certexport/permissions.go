//go:build !fnstore

package certexport
import("fmt";"os";"path/filepath")
func(s *Service) TestLocalDirectory(target string)error{
 if err:=ValidateTargetPath(target,s.cfg.CertsDir());err!=nil{return err}
 info,err:=os.Stat(target);if os.IsNotExist(err){return fmt.Errorf("目标目录尚不存在；实际部署时会尝试创建")};if err!=nil{return err};if !info.IsDir(){return fmt.Errorf("目标不是目录")}
 dir,err:=os.MkdirTemp(target,".fonu-permission-");if err!=nil{return fmt.Errorf("无法创建临时目录：%w",err)}
 a,b:=filepath.Join(dir,"probe"),filepath.Join(dir,"renamed")
 defer func(){_ = os.Remove(a);_ = os.Remove(b);_ = os.Remove(dir)}()
 if err=writeLocalStage(a,[]byte("fonu permission test"));err!=nil{return err}
 if _,err=os.ReadFile(a);err!=nil{return err}
 if err=os.Rename(a,b);err!=nil{return err}
 if err=os.Remove(b);err!=nil{return err}
 return os.Remove(dir)
}
