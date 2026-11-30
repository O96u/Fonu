package legacyconfig

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fonu/fonu/internal/config"
)

type PublicationFiles struct{
	Main []byte `json:"main"`
	Global []byte `json:"global"`
	Rules map[string][]byte `json:"rules"`
	Auth map[string][]byte `json:"auth"`
}

func readOptionalRegular(path string)([]byte,error){
	info,err:=os.Lstat(path)
	if os.IsNotExist(err){return nil,nil}
	if err!=nil{return nil,err}
	if !info.Mode().IsRegular()||info.Size()>16<<20{return nil,fmt.Errorf("invalid managed config file: %s",path)}
	data,err:=os.ReadFile(path)
	if data==nil&&err==nil{data=[]byte{}}
	return data,err
}

func restoreOptional(path string,data []byte)error{
	if data!=nil{return WriteAtomic(path,string(data))}
	err:=os.Remove(path)
	if os.IsNotExist(err){return nil}
	return err
}

func RestorePublicationFiles(cfg config.Config,files PublicationFiles)error{
	if files.Rules==nil||files.Auth==nil{return fmt.Errorf("incomplete publication snapshot")}
	for name:=range files.Rules{if !managedHtpasswd(name){return fmt.Errorf("invalid rule snapshot name")}}
	for name:=range files.Auth{if !managedHtpasswd(name){return fmt.Errorf("invalid auth snapshot name")}}
	if err:=restoreOptional(cfg.LegacyGlobalCustomPath(),files.Global);err!=nil{return err}
	entries,err:=os.ReadDir(cfg.LegacyRulesDir())
	if err!=nil&&!os.IsNotExist(err){return err}
	for _,entry:=range entries{
		name:=entry.Name()
		if !managedHtpasswd(name){continue}
		if _,ok:=files.Rules[name];!ok{
			if err:=restoreOptional(filepath.Join(cfg.LegacyRulesDir(),name),nil);err!=nil{return err}
		}
	}
	for name,data:=range files.Rules{
		if err:=restoreOptional(filepath.Join(cfg.LegacyRulesDir(),name),data);err!=nil{return err}
	}
	if err:=restoreHtpasswd(cfg,files.Auth);err!=nil{return err}
	return restoreOptional(cfg.LegacyMainConfigPath(),files.Main)
}

func managedHtpasswd(name string)bool{
 var id int64
 _,err:=fmt.Sscanf(name,"rule_%d.conf",&id)
 return err==nil&&id>0&&name==fmt.Sprintf("rule_%d.conf",id)
}
func restoreHtpasswd(cfg config.Config,snapshot map[string][]byte)error{
 dir:=filepath.Join(cfg.LegacyConfigDir(),"htpasswd")
 entries,err:=os.ReadDir(dir);if err!=nil&&!os.IsNotExist(err){return err}
 for _,entry:=range entries{if managedHtpasswd(entry.Name()){if _,ok:=snapshot[entry.Name()];!ok{if err:=restoreOptional(filepath.Join(dir,entry.Name()),nil);err!=nil{return err}}}}
 for name,data:=range snapshot{if err:=restoreOptional(filepath.Join(dir,name),data);err!=nil{return err}}
 return nil
}
func ReadGlobalCustom(cfg config.Config) (string, error) {
	data, err := os.ReadFile(cfg.LegacyGlobalCustomPath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(data), nil
}

func DefaultGlobalHTTPSnippet() string {
	return `# 全局 http 块片段（自动生成）
# 上传大小限制（全局默认 50M，单条规则可在 server 块覆盖）
client_max_body_size 50m;
`
}

func WriteAtomic(path,content string)error{
	if err:=os.MkdirAll(filepath.Dir(path),0755);err!=nil{return err}
	f,err:=os.CreateTemp(filepath.Dir(path),".custom-*")
	if err!=nil{return err}
	defer os.Remove(f.Name())
	if err=f.Chmod(0600);err==nil{_,err=f.WriteString(content)}
	if err==nil{err=f.Sync()}
	closeErr:=f.Close()
	if err==nil{err=closeErr}
	if err!=nil{return err}
	return os.Rename(f.Name(),path)
}
