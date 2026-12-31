package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
 "encoding/json"
 "log/slog"
 "errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/secret"
)

const pendingDirName = "restore-pending"
var ErrBusy=errors.New("备份或恢复任务正在执行，请稍后重试")

type Service struct {
	mu sync.Mutex
	dataDir    string
	explicitKey string
	effectiveKey string
	onRestored func()
}

func New(dataDir string, explicitKey ...string) *Service {
	s:=&Service{dataDir:dataDir}
	if len(explicitKey)>0{s.explicitKey=explicitKey[0]}
	if len(explicitKey)>1{s.effectiveKey=explicitKey[1]}
	return s
}

func (s *Service) SetOnRestored(fn func()) {
	s.onRestored = fn
}

func (s *Service) NotifyRestored() {
	if s.onRestored != nil {
		go s.onRestored()
	}
}

// EncryptionKey returns the actual runtime key, not an obsolete FPK key file.
func(s *Service) EncryptionKey()(string,error){
 if s.effectiveKey!=""{return s.effectiveKey,nil}
 if s.explicitKey!=""&&s.explicitKey!=secret.LegacyDefaultKey{return s.explicitKey,nil}
 raw,err:=os.ReadFile(filepath.Join(s.dataDir,secret.KeyFileName))
 if err==nil{return strings.TrimSpace(string(raw)),nil}
 if !os.IsNotExist(err){return "",err}
 if path:=os.Getenv("FONU_LEGACY_FPK_KEY_FILE");path!=""{
  raw,err=os.ReadFile(path);if err==nil{return strings.TrimSpace(string(raw)),nil}
  if !os.IsNotExist(err){return "",err}
 }
 return "",nil
}

func (s *Service) Export(ctx context.Context) (string, error) {
 path,_,err:=s.ExportWithReport(ctx)
 return path,err
}

func(s *Service) ExportWithReport(ctx context.Context)(string,[]string,error){
 if !s.mu.TryLock(){return "",nil,ErrBusy}
 defer s.mu.Unlock()
 return s.exportLocked(ctx)
}

func(s *Service) CredentialStatus(ctx context.Context)(secret.CredentialReport,error){
 key,err:=s.EncryptionKey();if err!=nil{return secret.CredentialReport{},err}
 box,err:=secret.NewBox(key);if err!=nil{return secret.CredentialReport{},err}
 conn,err:=credentialDB(s.dataDir,false);if err!=nil{return secret.CredentialReport{},err};defer conn.Close()
 return secret.Inspect(ctx,conn,box)
}

func(s *Service) exportLocked(ctx context.Context)(string,[]string,error){
 tmpDir := filepath.Join(s.dataDir, "backups")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {return "",nil,creationStage("directory",err)}
 info,err:=os.Lstat(tmpDir);if err!=nil{return "",nil,creationStage("directory",err)};if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return "",nil,creationStage("directory",fmt.Errorf("备份目录无效"))}
 if err:=os.Chmod(tmpDir,0700);err!=nil{return "",nil,creationStage("directory",err)}
	name := fmt.Sprintf("fonu-backup-%s-*.tar.gz", time.Now().Format("20060102-150405"))
	file, err := os.CreateTemp(tmpDir, name)
	if err != nil {
		return "",nil, creationStage("archive",err)
	}
	outPath := file.Name()
	success := false
	defer func() { file.Close(); if !success { os.Remove(outPath) } }()

	gw := gzip.NewWriter(file)
	tw := tar.NewWriter(gw)
 warnings:=[]string{}

	entries := []string{
		"fonu.db",
		"certs",
		"gateway",
	}
	for _, entry := range entries {
		var err error
		if entry == "fonu.db" {
			key,e:=s.EncryptionKey();if e!=nil{return "",nil,creationStage("key",e)}
			warnings,err = addDatabaseSnapshot(ctx, tw, s.dataDir,key)
		} else {
			err = addToArchive(ctx, tw, s.dataDir, entry)
			if err!=nil{err=creationStage(entry,err)}
		}
		if err != nil {
			_ = tw.Close()
			_ = gw.Close()
			_ = os.Remove(outPath)
			return "",nil, err
		}
	}

 if len(warnings)>0{
  manifest,err:=json.Marshal(backupManifest{Version:1,CredentialWarnings:warnings})
  if err!=nil{return "",nil,creationStage("archive",err)}
  if err=tw.WriteHeader(&tar.Header{Name:"backup-report.json",Mode:0600,Size:int64(len(manifest)),Typeflag:tar.TypeReg});err!=nil{return "",nil,creationStage("archive",err)}
  if _,err=tw.Write(manifest);err!=nil{return "",nil,creationStage("archive",err)}
 }
	if err := tw.Close(); err != nil {
		return "",nil, creationStage("archive",err)
	}
	if err := gw.Close(); err != nil {
		return "",nil, creationStage("archive",err)
	}
	if err:=file.Sync();err!=nil{return "",nil,creationStage("archive",err)}
 if err := file.Close(); err != nil { return "",nil, creationStage("archive",err) }
	success = true
	if len(warnings)>0{slog.Warn("backup created with unreadable credentials","module","BACKUP","credential_warnings",warnings)}
 return outPath,warnings,nil
}

// RestoreUpload reserves the operation lock before consuming any upload.
func(s *Service) RestoreUpload(ctx context.Context,receive func(io.Writer)(string,error))([]string,error){
 if !s.mu.TryLock(){return nil,ErrBusy}
 defer s.mu.Unlock()
 if _,err:=os.Lstat(filepath.Join(s.dataDir,pendingDirName));err==nil{return nil,fmt.Errorf("已有待恢复备份，请等待重启")}else if !os.IsNotExist(err){return nil,err}
 if err:=checkRestoreSpace(s.dataDir,0);err!=nil{return nil,err}
 f,err:=os.CreateTemp(s.dataDir,".restore-upload-*");if err!=nil{return nil,err}
 defer os.Remove(f.Name())
 key,err:=receive(restoreUploadWriter{Writer:f,dir:s.dataDir,ctx:ctx})
 closeErr:=f.Close()
 if err!=nil{return nil,err};if closeErr!=nil{return nil,closeErr}
 var ignored []string
 err=s.restoreLocked(ctx,f.Name(),strings.TrimSpace(key),&ignored)
 return ignored,err
}
type restoreUploadWriter struct{io.Writer;dir string;ctx context.Context}
func(w restoreUploadWriter)Write(p []byte)(int,error){
 if err:=w.ctx.Err();err!=nil{return 0,err}
 if err:=checkRestoreSpace(w.dir,int64(len(p)));err!=nil{return 0,err}
 return w.Writer.Write(p)
}

func (s *Service) Restore(ctx context.Context, archivePath string, originalKey ...string) error {
 _,err:=s.RestoreWithReport(ctx,archivePath,originalKey...)
 return err
}

func (s *Service) RestoreWithReport(ctx context.Context, archivePath string, originalKey ...string) ([]string,error) {
 if !s.mu.TryLock(){return nil,ErrBusy}
 defer s.mu.Unlock()
 key:="";if len(originalKey)>0{key=strings.TrimSpace(originalKey[0])}
 var ignored []string
 err:=s.restoreLocked(ctx,archivePath,key,&ignored)
 return ignored,err
}

func(s *Service) restoreLocked(ctx context.Context,archivePath,originalKey string,ignored *[]string)error{
 file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()

	pending := filepath.Join(s.dataDir, pendingDirName)
	if _, err := os.Lstat(pending); err == nil { return fmt.Errorf("已有待恢复备份，请等待重启") } else if !os.IsNotExist(err) { return err }
	stage, err := os.MkdirTemp(s.dataDir, ".restore-stage-*")
	if err != nil { return err }
	defer os.RemoveAll(stage)

	gr, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("无效的备份文件")
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	wroteDB := false
	var total int64
	count := 0
	seen := make(map[string]bool)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		count++
		if count > 100000 || header.Size < 0 || header.Size > (2<<30)-total {
			return fmt.Errorf("备份解压大小或文件数量超出限制")
		}
		total += header.Size
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeDir {
			continue
		}
		if !allowedEntry(header.Name) {
			continue
		}
		target, err := safeJoin(stage, header.Name)
		if err != nil {
			return err
		}
		if seen[target] { return fmt.Errorf("备份包含重复条目") }
		seen[target] = true
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
   if err:=checkRestoreSpace(stage,header.Size);err!=nil{return err}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, contextReader{ctx:ctx,r:tr}); err != nil {
				out.Close()
				return err
			}
			if err := out.Sync(); err != nil { out.Close(); return err }
			if err := out.Close(); err != nil {
				return err
			}
			if filepath.ToSlash(header.Name) == "fonu.db" {
				wroteDB = true
			}
		}
	}
	// Consume the gzip footer to verify its checksum, even after tar EOF.
	if n, err := io.Copy(io.Discard, io.LimitReader(gr, (1<<20)+1)); err != nil { return err } else if n > 1<<20 { return fmt.Errorf("备份包含过多尾部数据") }
	if !wroteDB {
		return fmt.Errorf("备份里没有数据库")
	}
	if key, err := os.ReadFile(filepath.Join(stage, secret.KeyFileName)); err == nil {
		if err := secret.ValidateStoredKey(strings.TrimSpace(string(key))); err != nil && originalKey=="" && (s.explicitKey==""||s.explicitKey!=string(key)) {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	// 进程还占着正在使用的库。先放到旁边校验，下次启动、打开数据库之前再换上去。
	if err := db.PrepareRestore(filepath.Join(stage, "fonu.db")); err != nil {
		return fmt.Errorf("备份里的数据库不可用")
	}
 if err:=prepareDeploymentRestore(ctx,stage);err!=nil{return err}
 report,err:=processCredentials(ctx,stage,s.dataDir,s.explicitKey,originalKey,true);if err!=nil{return err}
 if err:=validateRestoreCredentials(ctx,stage,s.dataDir,s.explicitKey,originalKey);err!=nil{return err}
 // An arbitrary external key is valid only with that same deployment setting;
 // never install it as a generated data-directory key.
 if raw,e:=os.ReadFile(filepath.Join(stage,secret.KeyFileName));e==nil&&secret.ValidateStoredKey(strings.TrimSpace(string(raw)))!=nil{
  if s.explicitKey==""||s.explicitKey!=string(raw){return fmt.Errorf("备份使用自定义环境变量密钥，请在部署配置中使用相同密钥")}
  if e=os.Remove(filepath.Join(stage,secret.KeyFileName));e!=nil{return e}
 }
	// Publish only a complete, verified archive; interrupted extraction is never applied.
	if err:=os.Rename(stage,pending);err!=nil{return err}
 *ignored=report
 return nil
}

func allowedEntry(name string) bool {
	name = strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(name)), "./")
	switch {
	case name == "fonu.db" || name == secret.KeyFileName:
		return true
	case name == "certs" || strings.HasPrefix(name, "certs/"):
		return true
	case name == "gateway" || strings.HasPrefix(name, "gateway/"):
		return true
	case name == "nginx" || strings.HasPrefix(name, "nginx/"):
		return true
	default:
		return false
	}
}

func safeJoin(root, name string) (string, error) {
	normalized := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(name), "./"), "/")
	cleaned := filepath.Clean(filepath.FromSlash(normalized))
	if filepath.ToSlash(cleaned) != normalized { return "", fmt.Errorf("备份条目路径非规范") }
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) || filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("备份条目非法")
	}
	target := filepath.Join(root, cleaned)
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("备份条目非法")
	}
	return target, nil
}

func ApplyPending(dataDir string, explicitKey ...string) error {
	if err := recoverRestore(dataDir); err != nil { return err }
	pending := filepath.Join(dataDir, pendingDirName)
	staged := filepath.Join(pending, "fonu.db")
	if _, err := os.Stat(staged); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if secret.HasPendingRotation(dataDir) { return fmt.Errorf("cannot restore while encryption key rotation is pending") }
	if err := db.PrepareRestore(staged); err != nil {
		_ = os.RemoveAll(pending)
		return fmt.Errorf("待恢复的数据库不可用")
	}

	key:="";if len(explicitKey)>0{key=explicitKey[0]}
	ctx,cancel:=context.WithTimeout(context.Background(),time.Minute);defer cancel()
	if err:=prepareDeploymentRestore(ctx,pending);err!=nil{return err}
	if err:=validateRestoreCredentials(ctx,pending,dataDir,key);err!=nil{return err}
	return swapRestoreFiles(dataDir, pending, os.Rename)
}

func addDatabaseSnapshot(ctx context.Context, tw *tar.Writer, dataDir,key string) ([]string,error) {
	if err := ctx.Err(); err != nil {
		return nil,err
	}
	src := filepath.Join(dataDir, "fonu.db")
	if _, err := os.Stat(src); err != nil {return nil,creationStage("snapshot",err)}
	// Keep the private SQLite snapshot on the application data volume. NAS
	// system /tmp may be a small tmpfs even when the data disk has free space.
	tmp, err := os.MkdirTemp(filepath.Join(dataDir,"backups"), ".snapshot-*")
	if err != nil { return nil,creationStage("snapshot",err) }
	defer os.RemoveAll(tmp)
	tmpPath := filepath.Join(tmp,"fonu.db")
	if err := db.SnapshotContext(ctx,src, tmpPath); err != nil {
		return nil,creationStage("snapshot",err)
	}
 // Check the snapshot against the actual running key, never alter the live or
 // archived ciphertext. A partial failure is a warning, not a failed backup.
 // If every configured credential fails, keep rejecting a likely wrong key.
 warnings:=[]string{}
 conn,err:=credentialDB(tmp,false);if err!=nil{return nil,creationStage("credentials",err)}
 var box *secret.Box
 if key!=""{box,err=secret.NewBox(key);if err!=nil{conn.Close();return nil,creationStage("key",err)}}
 report,err:=secret.Inspect(ctx,conn,box)
 closeErr:=conn.Close()
 if err!=nil{return nil,creationStage("credentials",err)}
 if closeErr!=nil{return nil,creationStage("credentials",closeErr)}
 if report.Invalid>0&&report.Valid==0{return nil,creationStage("credentials",fmt.Errorf("当前密钥无法解密任何已保存凭据"))}
 warnings=report.InvalidLabels()
 if key!=""{
  if err:=tw.WriteHeader(&tar.Header{Name:secret.KeyFileName,Mode:0600,Size:int64(len(key)),Typeflag:tar.TypeReg});err!=nil{return nil,creationStage("archive",err)}
  if _,err:=io.WriteString(tw,key);err!=nil{return nil,creationStage("archive",err)}
 }
	info, err := os.Stat(tmpPath)
	if err != nil {
		return nil,creationStage("snapshot",err)
	}
	if err:=addNamedFile(ctx, tw, "fonu.db", tmpPath, info);err!=nil{return nil,creationStage("archive",err)}
	return warnings,nil
}

func addToArchive(ctx context.Context, tw *tar.Writer, baseDir, rel string) error {
	path := filepath.Join(baseDir, rel)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() && !info.Mode().IsRegular(){return fmt.Errorf("备份源不是普通文件：%s",rel)}
	if info.IsDir() {
		return addDir(ctx, tw, baseDir, rel)
	}
	return addFile(ctx, tw, baseDir, rel, info)
}

func addDir(ctx context.Context, tw *tar.Writer, baseDir, rel string) error {
	root := filepath.Join(baseDir, rel)
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil { return err }
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if strings.Contains(path, string(os.PathSeparator)+"backups"+string(os.PathSeparator)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		relPath, err := filepath.Rel(baseDir, path)
		if err != nil {
			return err
		}
		return addFile(ctx, tw, baseDir, relPath, info)
	})
}

func addFile(ctx context.Context,tw *tar.Writer, baseDir, rel string, info os.FileInfo) error {
	return addNamedFile(ctx,tw, filepath.ToSlash(rel), filepath.Join(baseDir, rel), info)
}

func addNamedFile(ctx context.Context,tw *tar.Writer, name, path string, info os.FileInfo) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = name
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.Copy(tw, contextReader{ctx:ctx,r:file})
	return err
}

type contextReader struct{ctx context.Context;r io.Reader}
func (r contextReader) Read(p []byte)(int,error){
 if err:=r.ctx.Err();err!=nil{return 0,err}
 return r.r.Read(p)
}
