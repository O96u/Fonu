package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
 "strings"

)

type proxyJournal struct {
	Token string `json:"token"`
	// Read historical journal metadata only; never restore retired configuration files.
	Files json.RawMessage `json:"files,omitempty"`
	// Only CIDR updates need to snapshot the potentially large IP database.
	CIDR *cidrSnapshot `json:"cidr,omitempty"`
}

func(s *ProxyService) journalPath()string{return filepath.Join(s.cfg.GatewayDir(),"pending-publication.json")}
func(s *ProxyService) legacyJournalPath()string{return filepath.Join(s.cfg.LegacyConfigDir(),"pending-publication.json")}

type cidrSnapshot struct {
	Exists bool `json:"exists"`
	Body []byte `json:"body,omitempty"`
}

func(s *ProxyService) beginProxyJournal()(proxyJournal,error){
	return s.beginProxyJournalWithCIDR(nil)
}

func(s *ProxyService) beginProxyJournalWithCIDR(cidr *cidrSnapshot)(proxyJournal,error){
	var j proxyJournal
	j.CIDR=cidr
	if _,err:=os.Stat(s.journalPath());err==nil{return j,fmt.Errorf("存在未恢复的反代配置发布记录")}else if !os.IsNotExist(err){return j,err}
	token:=make([]byte,16)
	if _,err:=rand.Read(token);err!=nil{return j,err}
	j.Token=hex.EncodeToString(token)
	data,err:=json.Marshal(j)
	if err!=nil{return j,err}
	if err=writePublicationJournal(s.journalPath(),data);err!=nil{return j,err}
	return j,nil
}

func(s *ProxyService) clearProxyJournal()error{
	err:=os.Remove(s.journalPath())
	if os.IsNotExist(err){return nil}
	return err
}

func(s *ProxyService) restoreJournalFiles(j proxyJournal) error {
 return s.restoreJournalFilesAt(j,s.cfg.ChinaCIDRPath())
}
func(s *ProxyService) restoreJournalFilesAt(j proxyJournal,path string) error {
	if j.CIDR!=nil {
		if j.CIDR.Exists {
			tmp,err:=writeCIDRTemp(filepath.Dir(path),j.CIDR.Body)
			if err!=nil{return err}
			defer os.Remove(tmp)
			if err=os.Rename(tmp,path);err!=nil{return err}
		} else if err:=os.Remove(path);err!=nil&&!os.IsNotExist(err){return err}
	}
	return nil
}

func(s *ProxyService) abortProxyJournal(j proxyJournal,cause error)error{
	if err:=s.restoreJournalFiles(j);err!=nil{return errors.Join(cause,fmt.Errorf("恢复发布文件失败：%w",err))}
	return errors.Join(cause,s.clearProxyJournal())
}

// The token is committed in the same transaction as rule/global mode changes.
func(s *ProxyService) recoverPendingLocked(ctx context.Context)error{
 data,err:=os.ReadFile(s.journalPath())
 if err!=nil&&!os.IsNotExist(err){return err}
 legacy,oldErr:=os.ReadFile(s.legacyJournalPath())
 if oldErr!=nil&&!os.IsNotExist(oldErr){return oldErr}
 if err==nil&&oldErr==nil{return fmt.Errorf("同时存在新旧配置恢复记录，请先恢复升级备份")}
 if oldErr==nil{
  if err:=s.recoverPendingAt(ctx,legacy,s.legacyJournalPath(),s.cfg.LegacyChinaCIDRPath());err!=nil{return err}
 }else if err==nil{
  if err:=s.recoverPendingAt(ctx,data,s.journalPath(),s.cfg.ChinaCIDRPath());err!=nil{return err}
 }
 return s.migrateLegacyCIDRLocked()
}
func(s *ProxyService) recoverPendingAt(ctx context.Context,data []byte,journalPath,cidrPath string)error{
 var err error
	var j proxyJournal
	if err=json.Unmarshal(data,&j);err!=nil{return fmt.Errorf("配置恢复记录损坏：%w",err)}
	if len(j.Token)!=32{return fmt.Errorf("无效的配置恢复记录")}
	var committed string
	err=s.db.QueryRowContext(ctx,"SELECT token FROM proxy_publication_commit WHERE id=1").Scan(&committed)
	if err!=nil&&!errors.Is(err,sql.ErrNoRows){return err}
	if committed!=j.Token{
		// An unfinished v2 configuration publication must be recovered by v2.
		// Do not silently discard the snapshot or regenerate retired config files.
		if len(j.Files)>0&&string(j.Files)!="null"{return fmt.Errorf("存在未完成的旧版手动配置发布，请先使用 v2 恢复并正常停止后再升级")}
		if err:=s.restoreJournalFilesAt(j,cidrPath);err!=nil{return err}
	}
 return os.Remove(journalPath)
}

// Legacy source is retained for rollback. The native file always takes
// precedence. New installations never create or depend on the old directory.
func(s *ProxyService) migrateLegacyCIDRLocked()error{
 if _,err:=os.Stat(s.cfg.ChinaCIDRPath());err==nil{return nil}else if !os.IsNotExist(err){return err}
 if _,err:=os.Stat(s.cfg.LegacyChinaCIDRPath());os.IsNotExist(err){return nil}else if err!=nil{return err}
 cidrs,err:=readChinaCIDRs(s.cfg.LegacyChinaCIDRPath(),true);if err!=nil{return err}
 if err=os.MkdirAll(s.cfg.GatewayDir(),0755);err!=nil{return err}
 body:=strings.Join(cidrs,"\n")+"\n"
 tmp,err:=writeCIDRTemp(s.cfg.GatewayDir(),[]byte(body));if err!=nil{return err};defer os.Remove(tmp)
 return os.Rename(tmp,s.cfg.ChinaCIDRPath())
}

func writePublicationJournal(path string,data []byte)error{
 if err:=os.MkdirAll(filepath.Dir(path),0755);err!=nil{return err}
 f,err:=os.CreateTemp(filepath.Dir(path),".publication-*")
 if err!=nil{return err}
 defer os.Remove(f.Name())
 if err=f.Chmod(0600);err==nil{_,err=f.Write(data)}
 if err==nil{err=f.Sync()}
 closeErr:=f.Close();if err==nil{err=closeErr}
 if err!=nil{return err}
 return os.Rename(f.Name(),path)
}
