package backup

import (
 "context"
 "database/sql"
 "encoding/json"
 "fmt"
 "net/url"
 "os"
 "path/filepath"
 "strings"

 "github.com/fonu/fonu/internal/secret"
)

// Verify that the staged database and effective encryption key agree.
func validateRestoreCredentials(ctx context.Context,stage,live,explicit string, supplied ...string)error{
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(stage,"fonu.db")),RawQuery:"mode=ro"}
 conn,err:=sql.Open("sqlite",u.String());if err!=nil{return err};defer conn.Close()
 conn.SetMaxOpenConns(1)
 type credential struct{label,value string}
 var ciphertexts []credential
 hasColumn:=func(table,column string)(bool,error){
  var n int
  err:=conn.QueryRowContext(ctx,"SELECT count(*) FROM pragma_table_info(?) WHERE name = ?",table,column).Scan(&n)
  return n>0,err
 }
 read:=func(query string,consume func(string,string)error)error{
  rows,err:=conn.QueryContext(ctx,query);if err!=nil{return err};defer rows.Close()
  for rows.Next(){var label,raw string;if err:=rows.Scan(&label,&raw);err!=nil{return err};if err:=consume(label,raw);err!=nil{return err}}
  return rows.Err()
 }
 add:=func(label,raw string)error{if raw!=""{ciphertexts=append(ciphertexts,credential{label,raw})};return nil}
 if ok,err:=hasColumn("ddns_configs","api_token_enc");err!=nil{return err}else if ok{
  if err:=read("SELECT 'DDNS #' || id, api_token_enc FROM ddns_configs WHERE api_token_enc IS NOT NULL AND api_token_enc != ''",add);err!=nil{return err}
 }
 if ok,err:=hasColumn("settings","value");err!=nil{return err}else if ok{
  if err:=read("SELECT key,value FROM settings WHERE key IN ('frp_auth_token','notify_smtp_password','notify_webhook_secret','notify_telegram_token','dnshe_api_key','dnshe_api_secret') AND value != ''",add);err!=nil{return err}
  if err:=read("SELECT key,value FROM settings WHERE key = 'dnshe_accounts' AND value != ''",func(_ string,raw string)error{
   var accounts []map[string]json.RawMessage
   if err:=json.Unmarshal([]byte(raw),&accounts);err!=nil{return fmt.Errorf("备份 DNSHE 凭证格式无效")}
   for i,account:=range accounts{for _,field:=range []string{"api_key_enc","api_secret_enc"}{if value,ok:=account[field];ok{var enc string;if err:=json.Unmarshal(value,&enc);err!=nil{return err};_ = add(fmt.Sprintf("DNSHE #%d %s",i+1,field),enc)}}};return nil
  });err!=nil{return err}
 }
 if ok,err:=hasColumn("certificates","export_json");err!=nil{return err}else if ok{
  if err:=read("SELECT '证书部署 #' || id,export_json FROM certificates WHERE export_json IS NOT NULL AND export_json != ''",func(label,raw string)error{
   var config map[string]json.RawMessage
   if err:=json.Unmarshal([]byte(raw),&config);err!=nil{return fmt.Errorf("备份证书部署配置格式无效")}
   if value,ok:=config["ssh_secrets_encrypted"];ok{var enc string;if err:=json.Unmarshal(value,&enc);err!=nil{return err};return add(label,enc)}
   return nil
  });err!=nil{return err}
 }
 // Diagnose the best available candidate without returning any key, value,
 // plaintext or user-controlled identifier. This does not weaken validation.
 bestCount:=-1
 var bestFailed []string
 matches:=func(key string)bool{
  box,err:=secret.NewBox(key);if err!=nil{return false}
  count:=0
  var failed []string
  for _,entry:=range ciphertexts{if _,err:=box.Decrypt(entry.value);err==nil{count++}else if len(failed)<8{failed=append(failed,entry.label)}}
  if count>bestCount{bestCount=count;bestFailed=failed}
  return count==len(ciphertexts)
 }
 mismatch:=func()error{
  if bestCount<0{return fmt.Errorf("未找到可用备份密钥；当前数据未修改")}
  return fmt.Errorf("备份凭据校验失败：%d/%d 项可解密，失败 %d 项（%s）；请核对原始密钥，当前数据未修改",bestCount,len(ciphertexts),len(ciphertexts)-bestCount,strings.Join(bestFailed,"、"))
 }
 manual:="";if len(supplied)>0{manual=strings.TrimSpace(supplied[0])}
 if manual!=""{
  if explicit!=""&&explicit!=secret.LegacyDefaultKey&&manual!=explicit{return fmt.Errorf("当前服务使用环境变量指定的加密密钥；请先对齐原备份密钥，当前数据未修改")}
  if !matches(manual){return mismatch()}
  if explicit!=""&&explicit!=secret.LegacyDefaultKey{return nil}
  if err:=secret.ValidateStoredKey(manual);err!=nil{return fmt.Errorf("原始密钥不是可保存的 FPK 密钥格式；自定义环境变量密钥需在部署配置中保持一致")}
  return secret.SaveStoredKey(stage,manual)
 }
 if len(ciphertexts)==0{return nil}
 if explicit!=""&&explicit!=secret.LegacyDefaultKey{
  if !matches(explicit){return mismatch()};return nil
 }
 raw,err:=os.ReadFile(filepath.Join(stage,secret.KeyFileName))
 if err==nil{
  if !matches(strings.TrimSpace(string(raw))){return mismatch()};return nil
 }
 if !os.IsNotExist(err){return err}
 raw,err=os.ReadFile(filepath.Join(live,secret.KeyFileName))
 if err==nil&&matches(strings.TrimSpace(string(raw))){return secret.SaveStoredKey(stage,strings.TrimSpace(string(raw)))}
 if err!=nil&&!os.IsNotExist(err){return err}
 // A new installation already has a key. Still try the historical FPK key
 // for keyless backups, and persist it in staging only after verification.
 if legacyFile:=os.Getenv("FONU_LEGACY_FPK_KEY_FILE");legacyFile!=""{
  if raw,e:=os.ReadFile(legacyFile);e==nil{
   key:=strings.TrimSpace(string(raw))
   if matches(key){return secret.SaveStoredKey(stage,key)}
  }
 }
 // Old exports without a key can be accepted only after successful decryption.
 if matches(secret.LegacyDefaultKey){return secret.SaveStoredKey(stage,secret.LegacyDefaultKey)}
 return mismatch()
}
