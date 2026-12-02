package service

import (
 "context"
 "database/sql"
 "errors"
 "fmt"
 "time"
)

func(s *ProxyService) CustomFavicon(ctx context.Context,id int64)([]byte,error){
 var data []byte
 err:=s.db.QueryRowContext(ctx,"SELECT png FROM proxy_custom_icons WHERE rule_id=?",id).Scan(&data)
 if errors.Is(err,sql.ErrNoRows){return nil,nil}
 return data,err
}
// Updates metadata only; no gateway rebuild is needed. The database backup
// includes icons and the foreign key removes them with their owning rule.
func(s *ProxyService) SaveCustomFavicon(ctx context.Context,id int64,data []byte)(string,error){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return "",err};defer tx.Rollback()
 stamp:=time.Now().UTC().Format(time.RFC3339Nano)
 res,err:=tx.ExecContext(ctx,"UPDATE proxy_rules SET updated_at=? WHERE id=?",stamp,id);if err!=nil{return "",err}
 n,err:=res.RowsAffected();if err!=nil{return "",err};if n!=1{return "",sql.ErrNoRows}
 if len(data)==0{
  _,err=tx.ExecContext(ctx,"DELETE FROM proxy_custom_icons WHERE rule_id=?",id)
 }else{
  if len(data)>256*1024{return "",fmt.Errorf("图标文件超过 256 KiB")}
  res,err=tx.ExecContext(ctx,`INSERT INTO proxy_custom_icons(rule_id,png)
   SELECT ?,? WHERE EXISTS(SELECT 1 FROM proxy_custom_icons WHERE rule_id=?) OR (SELECT COUNT(*) FROM proxy_custom_icons)<512
   ON CONFLICT(rule_id) DO UPDATE SET png=excluded.png`,id,data,id)
  if err==nil{n,err=res.RowsAffected();if err==nil&&n!=1{err=fmt.Errorf("自定义图标数量达到上限")}}
 }
 if err!=nil{return "",err}
 if err=tx.Commit();err!=nil{return "",err};return stamp,nil
}
