package backup

import (
 "github.com/fonu/fonu/internal/edition"
 "context"
 "database/sql"
 "fmt"
 "net/url"
 "os"
 "path/filepath"
 "strings"

 "github.com/fonu/fonu/internal/secret"
 "github.com/fonu/fonu/internal/credentialstore"
)


func credentialDB(stage string, writable bool)(*sql.DB,error){
 mode:="ro";if writable{mode="rw"}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(stage,"fonu.db")),RawQuery:"mode="+mode+"&_pragma=busy_timeout(3000)"}
 conn,err:=sql.Open("sqlite",u.String());if err!=nil{return nil,err}
 conn.SetMaxOpenConns(1)
 return conn,nil
}

// Strict validation remains mandatory before publishing a restored database.
// Export checks the running key separately and preserves every ciphertext.
func validateRestoreCredentials(ctx context.Context,stage,live,explicit string,supplied ...string)error{
 manual:="";if len(supplied)>0{manual=supplied[0]}
 _,err:=processCredentials(ctx,stage,live,explicit,manual,false)
 return err
}

func processCredentials(ctx context.Context,stage,live,explicit,manual string,repair bool)([]string,error){
 conn,err:=credentialDB(stage,repair);if err!=nil{return nil,err};defer conn.Close()
 items,err:=credentialstore.Scan(ctx,conn);if err!=nil{return nil,err}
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
  n:=0;for _,item:=range items{if _,e:=box.Decrypt(item.Value);e==nil{n++}}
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
  failed:=[]string{};for _,item:=range items{if _,e:=best.box.Decrypt(item.Value);e!=nil&&len(failed)<8{failed=append(failed,item.Label)}}
  return nil,fmt.Errorf("备份凭据校验失败：%d/%d 项可解密，失败 %d 项（%s）；当前数据未修改",best.score,len(items),len(items)-best.score,strings.Join(failed,"、"))
 }
 ignored:=[]string{}
 if repair&&best.score!=len(items){
  // At least one existing credential has authenticated the chosen key.
  // Recover with other known keys before clearing only unreadable fields.
  legacy,_:=secret.NewBox(secret.LegacyDefaultKey)
  // A manual or deployment key remains authoritative. Other known keys can
  // recover individual fields, but cannot authorize an otherwise invalid restore.
  recovery:=append([]candidate(nil),candidates...)
  for _,path:=range []string{filepath.Join(stage,secret.KeyFileName),filepath.Join(live,secret.KeyFileName),os.Getenv("FONU_LEGACY_FPK_KEY_FILE")}{
   k,e:=stored(path);if e!=nil{return nil,e};if k==""{continue}
   box,e:=secret.NewBox(k);if e!=nil{return nil,e};recovery=append(recovery,candidate{key:k,box:box})
  }
  tx,e:=conn.BeginTx(ctx,nil);if e!=nil{return nil,e};defer tx.Rollback()
  for _,item:=range items{
   if _,e:=best.box.Decrypt(item.Value);e==nil{continue}
   plain:="";recovered:=false
   for _,c:=range recovery{if p,e:=c.box.Decrypt(item.Value);e==nil{plain=p;recovered=true;break}}
   if !recovered{if p,e:=legacy.Decrypt(item.Value);e==nil{plain=p;recovered=true}}
   value:=""
   if recovered&&plain!=""{value,e=best.box.Encrypt(plain);if e!=nil{return nil,e}}else{ignored=append(ignored,item.Label)}
   if e=item.Replace(ctx,tx,value);e!=nil{return nil,e}
  }
  if e=tx.Commit();e!=nil{return nil,e}
  var busy,frames,done int
  if e=conn.QueryRowContext(ctx,"PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy,&frames,&done);e!=nil{return nil,e}
  if busy!=0{return nil,fmt.Errorf("备份数据库写入检查失败")}
 }
 if !external{if err:=secret.SaveStoredKey(stage,best.key);err!=nil{return nil,err}}
 return ignored,nil
}

// Only modify the extracted copy, never the user's original archive.
func prepareDeploymentRestore(ctx context.Context, stage string) error {
	if !edition.ManualOnly {
		return nil
	}
	conn, err := credentialDB(stage, true)
	if err != nil {
		return err
	}
	defer conn.Close()
	return edition.PrepareDatabase(ctx, conn)
}
