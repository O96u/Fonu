//go:build !fnstore

package certexport

import (
	"context"
	"time"
	"fmt"
 "errors"
 "crypto/x509"
 "io"
 "github.com/google/uuid"
	"os"
	"path"
	"path/filepath"
	"strings"

	certstore "github.com/fonu/fonu/internal/certificate"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func syncSSHUpload(ctx context.Context, cfg certstore.SSHExportConfig, certsDir string, storageNames []string, displayName string, remove bool) error {
	if len(storageNames) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	client, err := sshClientConn(ctx, cfg)
	if err != nil {
		return err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()

	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("SFTP 连接失败：%w", err)
	}
	defer sftpClient.Close()

	var firstErr error
	for _, storageName := range storageNames {
		remoteDir := path.Join(cfg.RemoteDir, storageName)
  if err:=checkRemotePath(sftpClient,remoteDir);err!=nil{if firstErr==nil{firstErr=err};continue}
		if remove {
			for _, name := range []string{certFileName, keyFileName} {
				if err := sftpClient.Remove(path.Join(remoteDir, name)); err != nil && !os.IsNotExist(err) && firstErr == nil { firstErr = fmt.Errorf("删除远程证书文件：%w", err) }
			}
			continue
		}
		localDir := filepath.Join(certsDir, storageName)
		if err := uploadPEMPairSFTP(sftpClient, localDir, remoteDir); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if !remove && strings.TrimSpace(cfg.OnUploadShell) != "" && firstErr == nil {
		meta := sshMetaForStorage(cfg.RemoteDir, storageNames[0], displayName)
		if err := runSSHCommand(client, cfg.OnUploadShell, meta); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

type sshCertMeta struct {
	Name     string
	CertDir  string
	CertFile string
	KeyFile  string
}

func sshMetaForStorage(remoteRoot, storageName, displayName string) sshCertMeta {
	certDir := path.Join(remoteRoot, storageName)
	return sshCertMeta{
		Name:     displayName,
		CertDir:  certDir,
		CertFile: path.Join(certDir, certFileName),
		KeyFile:  path.Join(certDir, keyFileName),
	}
}

func uploadPEMPairSFTP(client *sftp.Client, localDir, remoteDir string) error {
	if err:=checkRemotePath(client,remoteDir);err!=nil{return err}
 if err := client.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("创建远程目录 %s：%w", remoteDir, err)
	}
	if err:=checkRemotePath(client,remoteDir);err!=nil{return err}
 return publishPEMPair(localDir,remoteDir,path.Join,pairOps{
		stat:client.Lstat,rename:client.Rename,remove:client.Remove,
  list:func(dir string)([]string,error){entries,err:=client.ReadDir(dir);if err!=nil{return nil,err};names:=make([]string,0,len(entries));for _,e:=range entries{names=append(names,e.Name())};return names,nil},
  read:func(name string)([]byte,error){f,err:=client.Open(name);if err!=nil{return nil,err};defer f.Close();return io.ReadAll(io.LimitReader(f,4097))},
		write:func(name string,data []byte)error{
			f,err:=client.OpenFile(name,os.O_WRONLY|os.O_CREATE|os.O_EXCL)
			if err!=nil{return err}
			if err=f.Chmod(0600);err==nil{_,err=f.Write(data)}
			closeErr:=f.Close();if err==nil{err=closeErr}
			if err!=nil{_ = client.Remove(name)}
			return err
		},
	})
}


func sshAuthMethods(cfg certstore.SSHExportConfig) ([]ssh.AuthMethod, error) {
	switch cfg.AuthType {
	case certstore.SSHAuthPassword, "":
		if cfg.Password == "" {
			return nil, fmt.Errorf("SSH 密码未配置")
		}
		return []ssh.AuthMethod{ssh.Password(cfg.Password)}, nil
	case certstore.SSHAuthPrivateKey:
		signer, err := loadSSHSigner(cfg)
		if err != nil {
			return nil, err
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	default:
		return nil, fmt.Errorf("SSH 认证方式无效")
	}
}

func loadSSHSigner(cfg certstore.SSHExportConfig) (ssh.Signer, error) {
	var pemBytes []byte
	if cfg.PrivateKey != "" {
		pemBytes = []byte(cfg.PrivateKey)
	} else if cfg.PrivateKeyPath != "" {
		data, err := certstore.ReadPEMFile(cfg.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("读取私钥文件：%w", err)
		}
		pemBytes = data
	} else {
		return nil, fmt.Errorf("SSH 私钥未配置")
	}
 if len(pemBytes)>1<<20{return nil,fmt.Errorf("SSH 私钥不能超过 1 MiB")}
 if strings.HasPrefix(strings.TrimSpace(string(pemBytes)),"PuTTY-User-Key-File-"){return nil,fmt.Errorf("PuTTY PPK 请先使用 PuTTYgen 导出 OpenSSH 私钥")}
 signer,err:=ssh.ParsePrivateKey(pemBytes)
 if err==nil{return signer,nil}
 var missing *ssh.PassphraseMissingError
 if errors.As(err,&missing){
  if cfg.PrivateKeyPassphrase==""{return nil,fmt.Errorf("此私钥已加密，请填写私钥口令")}
  signer,err=ssh.ParsePrivateKeyWithPassphrase(pemBytes,[]byte(cfg.PrivateKeyPassphrase))
  if err==nil{return signer,nil}
  if errors.Is(err,x509.IncorrectPasswordError)||strings.Contains(strings.ToLower(err.Error()),"passphrase")||strings.Contains(strings.ToLower(err.Error()),"password"){return nil,fmt.Errorf("私钥口令不正确")}
  return nil,fmt.Errorf("无法解密私钥，请检查口令与加密格式")
 }
 return nil,fmt.Errorf("SSH 私钥格式无效或不受支持，请导入 OpenSSH 或 PEM 私钥")
}

func runSSHCommand(client *ssh.Client, script string, meta sshCertMeta) error {
	script = strings.TrimSpace(script)
	if script == "" {
		return nil
	}
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	wrapped := fmt.Sprintf(
		"export certName=%s certDir=%s certFile=%s keyFile=%s; %s",
		shellQuote(meta.Name),
		shellQuote(meta.CertDir),
		shellQuote(meta.CertFile),
		shellQuote(meta.KeyFile),
		script,
	)
	err = session.Run("sh -c " + shellQuote(wrapped))
	if err != nil {
		return fmt.Errorf("远程命令失败：%w", err)
	}
	return nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// testSSH verifies host identity, authentication and read access without writing files.
func testSSH(ctx context.Context, cfg certstore.SSHExportConfig, writeTest ...bool) error {
	ctx,cancel := context.WithTimeout(ctx,30*time.Second); defer cancel()
	client,err := sshClientConn(ctx, cfg); if err != nil { return err }; defer client.Close()
	stop := context.AfterFunc(ctx,func(){ _ = client.Close() }); defer stop()
	sftpClient,err := sftp.NewClient(client); if err != nil { return err }; defer sftpClient.Close()
	if err:=checkRemotePath(sftpClient,cfg.RemoteDir);err!=nil{return err}
 info,err:=sftpClient.Lstat(cfg.RemoteDir)
 if os.IsNotExist(err){return fmt.Errorf("SSH 身份及认证通过，但目标目录尚不存在；实际部署时会尝试创建")}
 if err!=nil{return fmt.Errorf("SSH 身份及认证通过，但无法访问远程目录：%w",err)}
 if !info.IsDir(){return fmt.Errorf("远程路径不是目录")}
 if _,err=sftpClient.ReadDir(cfg.RemoteDir);err!=nil{return fmt.Errorf("SSH 认证通过，但无法读取远程目录：%w",err)}
 if len(writeTest)==0||!writeTest[0]{return nil}
 dir:=path.Join(cfg.RemoteDir,".fonu-permission-"+uuid.NewString())
 if err=sftpClient.Mkdir(dir);err!=nil{return fmt.Errorf("远程目录创建权限测试失败：%w",err)}
 a,b:=path.Join(dir,"probe"),path.Join(dir,"renamed")
 defer func(){_ = sftpClient.Remove(a);_ = sftpClient.Remove(b);_ = sftpClient.RemoveDirectory(dir)}()
 file,err:=sftpClient.OpenFile(a,os.O_CREATE|os.O_EXCL|os.O_WRONLY);if err!=nil{return fmt.Errorf("远程文件创建失败：%w",err)}
 _,err=file.Write([]byte("fonu permission test"));closeErr:=file.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
 if err=sftpClient.Rename(a,b);err!=nil{return fmt.Errorf("远程重命名权限测试失败：%w",err)}
 if err=sftpClient.Remove(b);err!=nil{return fmt.Errorf("远程删除权限测试失败：%w",err)}
 return sftpClient.RemoveDirectory(dir)
}

func checkRemotePath(client *sftp.Client,p string)error{
 if !path.IsAbs(p){return fmt.Errorf("远程目录须为绝对路径")}
 for p=path.Clean(p);;p=path.Dir(p){
  info,err:=client.Lstat(p)
  if err==nil&&(!info.IsDir()||info.Mode()&os.ModeSymlink!=0){return fmt.Errorf("远程路径包含非目录或符号链接")}
  if err!=nil&&!os.IsNotExist(err){return fmt.Errorf("远程目录检查失败：%w",err)}
  if path.Dir(p)==p{return nil}
 }
}

func runSSHHook(ctx context.Context,cfg certstore.SSHExportConfig,meta sshCertMeta)error{
 ctx,cancel:=context.WithTimeout(ctx,60*time.Second);defer cancel()
 client,err:=sshClientConn(ctx,cfg);if err!=nil{return err};defer client.Close()
 stop:=context.AfterFunc(ctx,func(){client.Close()});defer stop()
 return runSSHCommand(client,cfg.OnUploadShell,meta)
}
