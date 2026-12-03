package notify

import (
 "context"
 "database/sql"
 "fmt"
 "net/netip"
 "strings"
 "time"
 "unicode"

 "github.com/fonu/fonu/internal/publicip"
)
const inboxLimit=1000
type Notice struct{
 ID int64 `json:"id"`
 At string `json:"at"`
 Event string `json:"event"`
 Title string `json:"title"`
 Detail string `json:"detail"`
 Route string `json:"route"`
 ReadAt string `json:"read_at"`
}
type Inbox struct{
 Rows []Notice `json:"rows"`
 Unread int `json:"unread"`
 NextBefore int64 `json:"next_before,omitempty"`
}
func noticeText(v string,limit int)string{
 v=strings.Map(func(r rune)rune{if r=='\n'||r=='\t'{return ' '};if unicode.IsControl(r){return -1};return r},v)
 runes:=[]rune(v);if len(runes)>limit{v=string(runes[:limit])};return v
}
// Never store raw provider errors, requests, credentials or matched payloads.
func noticeFor(event,title,detail string)Notice{
 route:="logs"
 switch event{
 case EventPublicIPChange,EventDDNSIPChange:route="ddns"
 case EventDDNSFailure:route="ddns";detail="DDNS 同步或本地状态保存异常，请查看任务与系统日志。"
 case EventCertExpiry,EventCertRenewSuccess:route="certificates"
 case EventCertRenewFailure:route="certificates";detail="证书续签失败，请查看证书任务详情。"
 case EventGatewayPublicationFailure:route="proxies";detail="原生网关配置未能应用，请查看运行诊断。"
 case EventWAFBan:route="security"
 case EventMaintenanceFailure:route="logs"
 }
 return Notice{At:time.Now().UTC().Format(time.RFC3339Nano),Event:event,Title:noticeText(title,120),Detail:noticeText(detail,1500),Route:route}
}
func insertNotice(ctx context.Context,tx *sql.Tx,n Notice)error{
 if _,err:=tx.ExecContext(ctx,"INSERT INTO notification_inbox(at,event,title,detail,route) VALUES(?,?,?,?,?)",n.At,n.Event,n.Title,n.Detail,n.Route);err!=nil{return err}
 _,err:=tx.ExecContext(ctx,"DELETE FROM notification_inbox WHERE id <= (SELECT id FROM notification_inbox ORDER BY id DESC LIMIT 1 OFFSET ?)",inboxLimit);return err
}
func(s *Service)Inbox(ctx context.Context)(Inbox,error){return s.InboxPage(ctx,0)}
func(s *Service)InboxPage(ctx context.Context,before int64)(Inbox,error){
 result:=Inbox{Rows:[]Notice{}}
 if s.historyDB==nil{return result,nil}
 tx,err:=s.historyDB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true});if err!=nil{return result,err};defer tx.Rollback()
 if err=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM notification_inbox WHERE read_at=''").Scan(&result.Unread);err!=nil{return result,err}
 rows,err:=tx.QueryContext(ctx,"SELECT id,at,event,title,detail,route,read_at FROM notification_inbox WHERE (?=0 OR id<?) ORDER BY id DESC LIMIT 101",before,before);if err!=nil{return result,err}
 for rows.Next(){var n Notice;if err=rows.Scan(&n.ID,&n.At,&n.Event,&n.Title,&n.Detail,&n.Route,&n.ReadAt);err!=nil{rows.Close();return result,err};result.Rows=append(result.Rows,n)}
 err=rows.Err();rows.Close();if err!=nil{return result,err};if len(result.Rows)>100{result.Rows=result.Rows[:100];result.NextBefore=result.Rows[99].ID};return result,tx.Commit()
}
// Acknowledge exactly the displayed rows, not unseen older notifications.
func(s *Service)ReadInboxIDs(ctx context.Context,ids []int64)(int,error){
 if s.historyDB==nil{return 0,nil}
 if len(ids)==0||len(ids)>100{return 0,fmt.Errorf("invalid notification IDs")}
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
 at:=time.Now().UTC().Format(time.RFC3339Nano)
 for _,id:=range ids{if id<=0{return 0,fmt.Errorf("invalid notification ID")};if _,err=tx.ExecContext(ctx,"UPDATE notification_inbox SET read_at=? WHERE id=? AND read_at=''",at,id);err!=nil{return 0,err}}
 var unread int;if err=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM notification_inbox WHERE read_at=''").Scan(&unread);err!=nil{return 0,err};return unread,tx.Commit()
}
// Baseline and local notification commit together; failed probes preserve
// baseline, first observation is silent, unchanged addresses do not alert.
func(s *Service)ObservePublicIPs(ctx context.Context,v4,v6 string)error{
 if s==nil||s.historyDB==nil{return nil}
 cfg,err:=s.store.Load(ctx);if err!=nil{return err}
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var changes []string
 for _,v:=range []struct{family int;address string;valid bool}{{4,v4,publicip.IsPublicIPv4(v4)},{6,v6,publicip.IsPublicIPv6(v6)}}{
  if !v.valid{continue}
  addr,parseErr:=netip.ParseAddr(v.address);if parseErr!=nil{continue};v.address=addr.String()
  var old string;err=tx.QueryRowContext(ctx,"SELECT address FROM notification_public_ip WHERE family=?",v.family).Scan(&old)
  if err!=nil&&err!=sql.ErrNoRows{return err}
  if old==v.address{continue}
  if _,err=tx.ExecContext(ctx,"INSERT INTO notification_public_ip(family,address) VALUES(?,?) ON CONFLICT(family) DO UPDATE SET address=excluded.address",v.family,v.address);err!=nil{return err}
  if old!=""{changes=append(changes,fmt.Sprintf("IPv%d: %s → %s",v.family,old,v.address))}
 }
 detail:=strings.Join(changes,"\n")
 if len(changes)>0&&cfg.OnPublicIPChange{if err=insertEvent(ctx,tx,noticeFor(EventPublicIPChange,"公网 IP 已变化",detail),cfg.Runtime("","",""));err!=nil{return err}}
 if err=tx.Commit();err!=nil{return err}
 return nil
}


// Credential warnings are local only, independent of third-party notification
// configuration. Deduplicate identical findings over 24 hours.
func(s *Service)CredentialWarning(ctx context.Context,labels []string)error{
 if s==nil||s.historyDB==nil||len(labels)==0{return nil}
 n:=noticeFor("credential_health","加密凭据需要重新配置","以下已保存凭据无法解密："+strings.Join(labels,"、")+"。请在对应功能页面重新填写。备份中会保留原始密文。")
 n.Route="settings"
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var count int
 if err=tx.QueryRowContext(ctx,"SELECT count(*) FROM notification_inbox WHERE event=? AND detail=? AND at>=?",n.Event,n.Detail,time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339Nano)).Scan(&count);err!=nil{return err}
 if count==0{if err=insertNotice(ctx,tx,n);err!=nil{return err}}
 return tx.Commit()
}
