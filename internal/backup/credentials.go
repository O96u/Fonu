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

type backupCredential struct {
 label, value string
 replace func(context.Context,*sql.Tx,string)error
}

func credentialDB(stage string, writable bool)(*sql.DB,error){
 mode:="ro";if writable{mode="rw"}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(stage,"fonu.db")),RawQuery:"mode="+mode}
 conn,err:=sql.Open("sqlite",u.String());if err!=nil{return nil,err}
 conn.SetMaxOpenConns(1)
 return conn,nil
}

func scanCredentials(ctx context.Context,conn *sql.DB)([]backupCredential,error){
 var items []backupCredential
 hasColumn:=func(table,column string)(bool,error){
  var n int
  err:=conn.QueryRowContext(ctx,"SELECT count(*) FROM pragma_table_info(?) WHERE name=?",table,column).Scan(&n)
  return n>0,err
 }
 read:=func(query string,consume func(string,string)error)error{
  rows,err:=conn.QueryContext(ctx,query);if err!=nil{return err};defer rows.Close()
  for rows.Next(){var id,raw string;if err:=rows.Scan(&id,&raw);err!=nil{return err};if err:=consume(id,raw);err!=nil{return err}}
  return rows.Err()
 }
 set:=func(ctx context.Context,tx *sql.Tx,key,value string)error{
  _,err:=tx.ExecContext(ctx,"INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",key,value);return err
 }
 if ok,err:=hasColumn("ddns_configs","api_token_enc");err!=nil{return nil,err}else if ok{
  hasEnabled,err:=hasColumn("ddns_configs","enabled");if err!=nil{return nil,err}
  if err:=read("SELECT CAST(id AS TEXT),api_token_enc FROM ddns_configs WHERE api_token_enc IS NOT NULL AND api_token_enc != '' ORDER BY id",func(id,raw string)error{
   items=append(items,backupCredential{"DDNS #"+id,raw,func(ctx context.Context,tx *sql.Tx,value string)error{
    query:="UPDATE ddns_configs SET api_token_enc=? WHERE id=?"
    if value==""&&hasEnabled{query="UPDATE ddns_configs SET api_token_enc=?,enabled=0 WHERE id=?"}
    _,err:=tx.ExecContext(ctx,query,value,id);return err
   }});return nil
  });err!=nil{return nil,err}
 }
 if ok,err:=hasColumn("settings","value");err!=nil{return nil,err}else if ok{
  labels:=map[string]string{"frp_auth_token":"FRP 认证 Token","notify_smtp_password":"SMTP 密码","notify_webhook_secret":"Webhook 密钥","notify_telegram_token":"Telegram Token","dnshe_api_key":"DNSHE API Key","dnshe_api_secret":"DNSHE API Secret"}
  if err:=read("SELECT key,value FROM settings WHERE key IN ('frp_auth_token','notify_smtp_password','notify_webhook_secret','notify_telegram_token','dnshe_api_key','dnshe_api_secret') AND value != '' ORDER BY key",func(k,raw string)error{
   items=append(items,backupCredential{labels[k],raw,func(ctx context.Context,tx *sql.Tx,value string)error{
    if err:=set(ctx,tx,k,value);err!=nil{return err};if value!=""{return nil}
    switch k{
    case "frp_auth_token":
     if err:=set(ctx,tx,"frp_enabled","false");err!=nil{return err};return set(ctx,tx,"frp_started_at","")
    case "notify_smtp_password","notify_webhook_secret","notify_telegram_token":
     kind:=map[string]string{"notify_smtp_password":"email","notify_webhook_secret":"webhook","notify_telegram_token":"telegram"}[k]
     _,err:=tx.ExecContext(ctx,"UPDATE settings SET value='' WHERE key='notify_type' AND value=?",kind);return err
    case "dnshe_api_key","dnshe_api_secret":
     return set(ctx,tx,"dnshe_auto_renew_enabled","false")
    }
    return nil
   }});return nil
  });err!=nil{return nil,err}
  if err:=read("SELECT key,value FROM settings WHERE key='dnshe_accounts' AND value != ''",func(_ string,raw string)error{
   var accounts []map[string]json.RawMessage
   if err:=json.Unmarshal([]byte(raw),&accounts);err!=nil{return fmt.Errorf("备份 DNSHE 凭证格式无效")}
   for i,account:=range accounts{for _,field:=range []string{"api_key_enc","api_secret_enc"}{
    if raw,ok:=account[field];ok{var enc string;if err:=json.Unmarshal(raw,&enc);err!=nil{return err};if enc==""{continue}
     path:=fmt.Sprintf("$[%d].%s",i,field)
     items=append(items,backupCredential{fmt.Sprintf("DNSHE 账户 #%d %s",i+1,field),enc,func(ctx context.Context,tx *sql.Tx,value string)error{
      if _,err:=tx.ExecContext(ctx,"UPDATE settings SET value=json_set(value,?,?) WHERE key='dnshe_accounts'",path,value);err!=nil{return err}
      if value==""{return set(ctx,tx,"dnshe_auto_renew_enabled","false")};return nil
     }})
    }
   }};return nil
  });err!=nil{return nil,err}
 }
 if ok,err:=hasColumn("certificates","export_json");err!=nil{return nil,err}else if ok{
  if err:=read("SELECT CAST(id AS TEXT),export_json FROM certificates WHERE export_json IS NOT NULL AND export_json != '' ORDER BY id",func(id,raw string)error{
   var config map[string]json.RawMessage
   if err:=json.Unmarshal([]byte(raw),&config);err!=nil{return fmt.Errorf("备份证书部署配置格式无效")}
   if v,ok:=config["ssh_secrets_encrypted"];ok{var enc string;if err:=json.Unmarshal(v,&enc);err!=nil{return err};if enc!=""{
    items=append(items,backupCredential{"证书部署 #"+id,enc,func(ctx context.Context,tx *sql.Tx,value string)error{
     if value==""{
      _,err:=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(json_remove(export_json,'$.ssh_secrets_encrypted'),'$.enabled',json('false'),'$.ssh.enabled',json('false')) WHERE id=?",id);return err
     }
     _,err:=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(export_json,'$.ssh_secrets_encrypted',?) WHERE id=?",value,id);return err
    }})
   }};return nil
  });err!=nil{return nil,err}
 }
 return items,nil
}

// The strict path is used for startup and export. Only restore staging may
// repair or ignore individually unreadable credentials.
func validateRestoreCredentials(ctx context.Context,stage,live,explicit string,supplied ...string)error{
 manual:="";if len(supplied)>0{manual=supplied[0]}
 _,err:=processCredentials(ctx,stage,live,explicit,manual,false)
 return err
}

func processCredentials(ctx context.Context,stage,live,explicit,manual string,repair bool)([]string,error){
 conn,err:=credentialDB(stage,repair);if err!=nil{return nil,err};defer conn.Close()
 items,err:=scanCredentials(ctx,conn);if err!=nil{return nil,err}
 manual=strings.TrimSpace(manual)
 external:=explicit!=""&&explicit!=secret.LegacyDefaultKey
 if external&&manual!=""&&manual!=explicit{return nil,fmt.Errorf("当前服务使用环境变量指定的加密密钥；请先对齐原备份密钥，当前数据未修改")}
 if manual!=""&&!external{if err:=secret.ValidateStoredKey(manual);err!=nil{return nil,fmt.Errorf("原始密钥格式无效")}}
 type candidate struct{key string;box *secret.Box;score int}
 var candidates []candidate
 add:=func(key string){
  if key==""{return}
  for _,c:=range candidates{if c.key==key{return}}
  box,e:=secret.NewBox(key);if e!=nil{return}
  n:=0;for _,item:=range items{if _,e:=box.Decrypt(item.value);e==nil{n++}}
  candidates=append(candidates,candidate{key,box,n})
 }
 stored:=func(path string)(string,error){
  if path==""{return "",nil}
  raw,e:=os.ReadFile(path);if os.IsNotExist(e){return "",nil};if e!=nil{return "",e}
  key:=strings.TrimSpace(string(raw));if secret.ValidateStoredKey(key)!=nil{return "",nil};return key,nil
 }
 if external{add(explicit)}else if manual!=""{add(manual)}else{
  key,e:=stored(filepath.Join(stage,secret.KeyFileName));if e!=nil{return nil,e};add(key)
  // On a strict restart an embedded key is authoritative.
  if repair||key==""{
   key,e=stored(filepath.Join(live,secret.KeyFileName));if e!=nil{return nil,e};add(key)
   key,e=stored(os.Getenv("FONU_LEGACY_FPK_KEY_FILE"));if e!=nil{return nil,e};add(key)
   add(secret.LegacyDefaultKey)
  }
 }
 if len(items)==0{
  if manual!=""&&!external{return nil,secret.SaveStoredKey(stage,manual)}
  return nil,nil
 }
 if len(candidates)==0{return nil,fmt.Errorf("未找到可用备份密钥；当前数据未修改")}
 best:=candidates[0]
 for _,c:=range candidates[1:]{if c.score>best.score{best=c}}
 if best.score==0{return nil,fmt.Errorf("备份加密凭据全部无法解密，请提供原始密钥；当前数据未修改")}
 if !repair&&best.score!=len(items){
  failed:=[]string{};for _,item:=range items{if _,e:=best.box.Decrypt(item.value);e!=nil&&len(failed)<8{failed=append(failed,item.label)}}
  return nil,fmt.Errorf("备份凭据校验失败：%d/%d 项可解密，失败 %d 项（%s）；当前数据未修改",best.score,len(items),len(items)-best.score,strings.Join(failed,"、"))
 }
 ignored:=[]string{}
 if repair&&best.score!=len(items){
  // At least one existing credential has authenticated the chosen key.
  // Recover with other known keys before clearing only unreadable fields.
  legacy,_:=secret.NewBox(secret.LegacyDefaultKey)
  tx,e:=conn.BeginTx(ctx,nil);if e!=nil{return nil,e};defer tx.Rollback()
  for _,item:=range items{
   if _,e:=best.box.Decrypt(item.value);e==nil{continue}
   plain:="";recovered:=false
   for _,c:=range candidates{if p,e:=c.box.Decrypt(item.value);e==nil{plain=p;recovered=true;break}}
   if !recovered{if p,e:=legacy.Decrypt(item.value);e==nil{plain=p;recovered=true}}
   value:=""
   if recovered&&plain!=""{value,e=best.box.Encrypt(plain);if e!=nil{return nil,e}}else{ignored=append(ignored,item.label)}
   if e=item.replace(ctx,tx,value);e!=nil{return nil,e}
  }
  if e=tx.Commit();e!=nil{return nil,e}
  var busy,frames,done int
  if e=conn.QueryRowContext(ctx,"PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy,&frames,&done);e!=nil{return nil,e}
  if busy!=0{return nil,fmt.Errorf("备份数据库写入检查失败")}
 }
 if !external{if err:=secret.SaveStoredKey(stage,best.key);err!=nil{return nil,err}}
 return ignored,nil
}
