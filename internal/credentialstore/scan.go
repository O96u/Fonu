// Package credentialstore defines the persisted encrypted fields, shared by
// backup, restore, key rotation and diagnostics. It never decrypts data.
package credentialstore

import (
 "context"
 "database/sql"
 "encoding/json"
 "fmt"
)

type Querier interface {
 QueryContext(context.Context,string,...any)(*sql.Rows,error)
 QueryRowContext(context.Context,string,...any)*sql.Row
}

type Entry struct {
 Label, Value string
 Replace func(context.Context,*sql.Tx,string)error
}

func Scan(ctx context.Context,conn Querier)([]Entry,error){
 var items []Entry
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
   items=append(items,Entry{"DDNS #"+id,raw,func(ctx context.Context,tx *sql.Tx,value string)error{
    query:="UPDATE ddns_configs SET api_token_enc=? WHERE id=?"
    if value==""&&hasEnabled{query="UPDATE ddns_configs SET api_token_enc=?,enabled=0 WHERE id=?"}
    _,err:=tx.ExecContext(ctx,query,value,id);return err
   }});return nil
  });err!=nil{return nil,err}
 }
 if ok,err:=hasColumn("settings","value");err!=nil{return nil,err}else if ok{
  labels:=map[string]string{"frp_auth_token":"FRP 认证 Token","notify_smtp_password":"SMTP 密码","notify_webhook_secret":"Webhook 密钥","notify_telegram_token":"Telegram Token","dnshe_api_key":"DNSHE API Key","dnshe_api_secret":"DNSHE API Secret"}
  if err:=read("SELECT key,value FROM settings WHERE key IN ('frp_auth_token','notify_smtp_password','notify_webhook_secret','notify_telegram_token','dnshe_api_key','dnshe_api_secret') AND value != '' ORDER BY key",func(k,raw string)error{
   items=append(items,Entry{labels[k],raw,func(ctx context.Context,tx *sql.Tx,value string)error{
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
     items=append(items,Entry{fmt.Sprintf("DNSHE 账户 #%d %s",i+1,field),enc,func(ctx context.Context,tx *sql.Tx,value string)error{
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
    items=append(items,Entry{"证书部署 #"+id,enc,func(ctx context.Context,tx *sql.Tx,value string)error{
     if value==""{
      _,err:=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(json_remove(export_json,'$.ssh_secrets_encrypted'),'$.enabled',json('false'),'$.ssh.enabled',json('false')) WHERE id=?",id);return err
     }
     _,err:=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(export_json,'$.ssh_secrets_encrypted',?) WHERE id=?",value,id);return err
    }})
   }};return nil
  });err!=nil{return nil,err}
 }
 if ok,err:=hasColumn("cert_ssh_hosts","config_json");err!=nil{return nil,err}else if ok{
  if err:=read("SELECT CAST(id AS TEXT),config_json FROM cert_ssh_hosts ORDER BY id",func(id,raw string)error{
   var config map[string]json.RawMessage;if err:=json.Unmarshal([]byte(raw),&config);err!=nil{return err}
   var enc string;if v,ok:=config["ssh_secrets_encrypted"];ok{if err:=json.Unmarshal(v,&enc);err!=nil{return err}}
   if enc!=""{items=append(items,Entry{"SSH 主机 #"+id,enc,func(ctx context.Context,tx *sql.Tx,value string)error{
    if value==""{
     if _,err:=tx.ExecContext(ctx,"UPDATE cert_ssh_hosts SET config_json=json_remove(config_json,'$.ssh_secrets_encrypted','$.ssh.has_password','$.ssh.has_private_key','$.ssh.has_passphrase','$.ssh.has_proxy_password'),tested_at='',test_ok=0 WHERE id=?",id);err!=nil{return err}
     _,err:=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(export_json,'$.ssh.enabled',json('false')) WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=CAST(? AS INTEGER)",id);return err
    }
    _,err:=tx.ExecContext(ctx,"UPDATE cert_ssh_hosts SET config_json=json_set(config_json,'$.ssh_secrets_encrypted',?) WHERE id=?",value,id);return err
   }})}
   return nil
  });err!=nil{return nil,err}
 }
 return items,nil
}

