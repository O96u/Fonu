//go:build !fnstore

package certificate

import (
 "context"
 "database/sql"
 "encoding/json"
 "encoding/base64"
 "fmt"
 "strings"
 "time"
)

type SSHHost struct{
 ID int64 `json:"id"`
 Name string `json:"name"`
 SSH SSHExportConfig `json:"ssh"`
 References []string `json:"references"`
 CredentialError bool `json:"credential_error"`
 TestedAt string `json:"tested_at"`
 TestOK bool `json:"test_ok"`
}
func hostConnection(cfg SSHExportConfig)SSHExportConfig{
 cfg.HostID=0;cfg.Enabled=true;cfg.RemoteDir="";cfg.OnUploadShell="";cfg.LastSyncAt="";cfg.LastError=""
 return cfg
}
func deploymentReference(cfg SSHExportConfig,id int64)SSHExportConfig{
 return SSHExportConfig{HostID:id,Enabled:cfg.Enabled,RemoteDir:cfg.RemoteDir,OnUploadShell:cfg.OnUploadShell,LastSyncAt:cfg.LastSyncAt,LastError:cfg.LastError}
}
// Migrate each legacy configuration separately, including disabled references
// and ciphertext that cannot currently be decrypted. Never guess equivalence.
func(s *Store) MigrateSSHHosts(ctx context.Context)error{
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 rows,err:=tx.QueryContext(ctx,"SELECT id,domain,export_json FROM certificates WHERE export_json IS NOT NULL AND export_json!=''");if err!=nil{return err}
 type legacy struct{id int64;domain,raw string};var pending []legacy
 for rows.Next(){var v legacy;if err=rows.Scan(&v.id,&v.domain,&v.raw);err!=nil{rows.Close();return err};pending=append(pending,v)}
 err=rows.Err();rows.Close();if err!=nil{return err}
 for _,v:=range pending{
  var env exportEnvelope;if err=json.Unmarshal([]byte(v.raw),&env);err!=nil{return err}
  cfg:=env.SSH
  if cfg.HostID>0||cfg.Host==""&&!cfg.Enabled&&env.Encrypted==""&&extractDeploymentSecrets(env.ExportConfig)==(deploymentSecrets{}){continue}
  hostRaw,err:=json.Marshal(exportEnvelope{ExportConfig:ExportConfig{SSH:hostConnection(cfg)},Encrypted:env.Encrypted});if err!=nil{return err}
  result,err:=tx.ExecContext(ctx,"INSERT INTO cert_ssh_hosts(name,config_json) VALUES(?,?)",v.domain+"（历史配置）",string(hostRaw));if err!=nil{return err}
  id,err:=result.LastInsertId();if err!=nil{return err}
  env.ExportConfig.SSH=deploymentReference(cfg,id);env.Encrypted=""
  raw,err:=json.Marshal(env);if err!=nil{return err}
  if _,err=tx.ExecContext(ctx,"UPDATE certificates SET export_json=? WHERE id=?",string(raw),v.id);err!=nil{return err}
 }
 return tx.Commit()
}
func(s *Store) readSSHHost(ctx context.Context,id int64)(SSHHost,string,error){
 var h SSHHost;var raw string
 err:=s.db.QueryRowContext(ctx,"SELECT id,name,config_json,tested_at,test_ok FROM cert_ssh_hosts WHERE id=?",id).Scan(&h.ID,&h.Name,&raw,&h.TestedAt,&h.TestOK)
 if err==sql.ErrNoRows{return h,"",fmt.Errorf("SSH 主机不存在")};if err!=nil{return h,"",err}
 cfg,err:=s.decodeExportConfig(raw)
 if err!=nil{var env exportEnvelope;if json.Unmarshal([]byte(raw),&env)!=nil{return h,"",err};cfg=env.ExportConfig.RedactSecrets();h.CredentialError=true}
 h.SSH=cfg.SSH
 return h,raw,nil
}
func(s *Store) ListSSHHosts(ctx context.Context)([]SSHHost,error){
 rows,err:=s.db.QueryContext(ctx,"SELECT id FROM cert_ssh_hosts ORDER BY id");if err!=nil{return nil,err}
 var ids []int64;for rows.Next(){var id int64;if err=rows.Scan(&id);err!=nil{rows.Close();return nil,err};ids=append(ids,id)}
 err=rows.Err();rows.Close();if err!=nil{return nil,err}
 out:=[]SSHHost{}
 for _,id:=range ids{
  h,_,err:=s.readSSHHost(ctx,id);if err!=nil{return nil,err}
  refs,err:=s.db.QueryContext(ctx,"SELECT domain FROM certificates WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=? ORDER BY domain",id);if err!=nil{return nil,err}
  h.References=[]string{};for refs.Next(){var d string;if err=refs.Scan(&d);err!=nil{refs.Close();return nil,err};h.References=append(h.References,d)}
  err=refs.Err();refs.Close();if err!=nil{return nil,err}
  h.SSH=ExportConfig{SSH:h.SSH}.RedactSecrets().SSH;out=append(out,h)
 }
 return out,nil
}
func(s *Store) ResolveSSH(ctx context.Context,cfg SSHExportConfig)(SSHExportConfig,error){
 if cfg.HostID<=0{return cfg,nil}
 h,_,err:=s.readSSHHost(ctx,cfg.HostID);if err!=nil{return cfg,err}
 if h.CredentialError{return cfg,fmt.Errorf("SSH 主机凭据无法解密，请在主机管理中重新填写")}
 conn:=h.SSH;conn.Enabled=cfg.Enabled;conn.RemoteDir=cfg.RemoteDir;conn.OnUploadShell=cfg.OnUploadShell;conn.LastSyncAt=cfg.LastSyncAt;conn.LastError=cfg.LastError
 return conn,nil
}
func(s *Store) ValidateDeployment(ctx context.Context,cfg ExportConfig,certsDir string)(ExportConfig,error){
 if cfg.SSH.HostID<=0&&cfg.SSH.Enabled{return cfg,fmt.Errorf("请先在 SSH 主机管理中保存并选择主机")}
 if cfg.SSH.HostID<=0{cfg.SSH=deploymentReference(cfg.SSH,0)}
 if cfg.SSH.HostID>0{
  // Validate the reference even if temporarily disabled.
  if _,_,err:=s.readSSHHost(ctx,cfg.SSH.HostID);err!=nil{return cfg,err}
  cfg.SSH=deploymentReference(cfg.SSH,cfg.SSH.HostID)
  if cfg.SSH.Enabled{resolved,err:=s.ResolveSSH(ctx,cfg.SSH);if err!=nil{return cfg,err};if err=resolved.Normalize().Validate();err!=nil{return cfg,err}}
 }
 return cfg.Normalize(certsDir)
}
func(s *Store) PrepareSSHHost(ctx context.Context,h SSHHost)(SSHExportConfig,error){
 h.Name=strings.TrimSpace(h.Name);if h.Name==""||len(h.Name)>200{return SSHExportConfig{},fmt.Errorf("请输入有效主机名称")}
 cfg:=hostConnection(h.SSH).Normalize()
 if h.ID>0{
  old,_,err:=s.readSSHHost(ctx,h.ID);if err!=nil{return SSHExportConfig{},err}
  if old.CredentialError{if cfg.Password==""&&cfg.PrivateKey==""&&cfg.PrivateKeyPath==""{return SSHExportConfig{},fmt.Errorf("请重新填写无法解密的凭据")}}else{cfg=mergeSSHSecrets(cfg,old.SSH)}
 }
 if cfg.AuthType==SSHAuthPassword{cfg.PrivateKey="";cfg.PrivateKeyPath="";cfg.PrivateKeyPassphrase=""}else if cfg.AuthType==SSHAuthPrivateKey{cfg.Password=""}
 if !cfg.ProxyEnabled{cfg.ProxyPassword=""}
 cfg.HasPassword=cfg.Password!="";cfg.HasPrivateKey=cfg.PrivateKey!="";cfg.HasPassphrase=cfg.PrivateKeyPassphrase!="";cfg.HasProxyPassword=cfg.ProxyPassword!=""
 cfg.RemoteDir="/";if err:=cfg.Validate();err!=nil{return SSHExportConfig{},err};cfg.RemoteDir=""
 fingerprint,fpErr:=base64.RawStdEncoding.DecodeString(strings.TrimPrefix(cfg.HostKeyFingerprint,"SHA256:"))
 if !strings.HasPrefix(cfg.HostKeyFingerprint,"SHA256:")||fpErr!=nil||len(fingerprint)!=32{return SSHExportConfig{},fmt.Errorf("请填写已核实的 SHA256 主机指纹")}
 if cfg.Port>65535||cfg.ProxyPort>65535{return SSHExportConfig{},fmt.Errorf("端口超出范围")}
 return cfg,nil
}
func(s *Store) SaveSSHHost(ctx context.Context,h SSHHost)(int64,error){
 return s.SaveSSHHostVerified(ctx,h,nil)
}
func(s *Store) SaveSSHHostVerified(ctx context.Context,h SSHHost,verify func(SSHExportConfig)error)(int64,error){
 cfg,err:=s.PrepareSSHHost(ctx,h);if err!=nil{return 0,err}
 testedAt:="";testedOK:=false
 if verify!=nil{if err=verify(cfg);err!=nil{return 0,err};testedAt=time.Now().UTC().Format(time.RFC3339);testedOK=true}
 h.Name=strings.TrimSpace(h.Name)
 raw,err:=s.encodeExportConfig(ExportConfig{SSH:cfg});if err!=nil{return 0,err}
 if h.ID>0{
  tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
  if _,err=tx.ExecContext(ctx,"UPDATE cert_ssh_hosts SET name=?,config_json=?,tested_at=?,test_ok=? WHERE id=?",h.Name,raw,testedAt,boolInt(testedOK),h.ID);err!=nil{return 0,err}
  if _,err=tx.ExecContext(ctx,"UPDATE certificates SET export_json=json_set(export_json,'$.ssh.last_sync_at','','$.ssh.last_error','主机配置已修改，请重新验证并部署') WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=?",h.ID);err!=nil{return 0,err}
  if _,err=tx.ExecContext(ctx,"DELETE FROM cert_deployment_targets WHERE channel IN ('ssh','ssh-hook') AND domain IN (SELECT domain FROM certificates WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=?)",h.ID);err!=nil{return 0,err}
  return h.ID,tx.Commit()
 }
 res,err:=s.db.ExecContext(ctx,"INSERT INTO cert_ssh_hosts(name,config_json,tested_at,test_ok) VALUES(?,?,?,?)",h.Name,raw,testedAt,boolInt(testedOK));if err!=nil{return 0,err};return res.LastInsertId()
}
func(s *Store) DeleteSSHHost(ctx context.Context,id int64)error{
 var count int
 if err:=s.db.QueryRowContext(ctx,"SELECT count(*) FROM certificates WHERE CAST(json_extract(CASE WHEN json_valid(export_json) THEN export_json ELSE '{}' END,'$.ssh.host_id') AS INTEGER)=?",id).Scan(&count);err!=nil{return err}
 if count>0{return fmt.Errorf("SSH 主机仍被证书引用，请先解除关联")}
 res,err:=s.db.ExecContext(ctx,"DELETE FROM cert_ssh_hosts WHERE id=?",id);if err!=nil{return err};n,err:=res.RowsAffected();if err!=nil{return err};if n==0{return fmt.Errorf("SSH 主机不存在")};return nil
}
func(s *Store) SSHHostForTest(ctx context.Context,id int64)(SSHExportConfig,string,error){
 h,raw,err:=s.readSSHHost(ctx,id);if err!=nil{return h.SSH,"",err};if h.CredentialError{return h.SSH,"",fmt.Errorf("SSH 主机凭据无法解密")};return h.SSH,raw,nil
}
func(s *Store) SaveSSHHostTest(ctx context.Context,id int64,raw string,ok bool)error{
 _,err:=s.db.ExecContext(ctx,"UPDATE cert_ssh_hosts SET tested_at=?,test_ok=? WHERE id=? AND config_json=?",time.Now().UTC().Format(time.RFC3339),boolInt(ok),id,raw);return err
}
