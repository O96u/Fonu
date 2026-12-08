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
 Resource string `json:"resource,omitempty"`
 IP string `json:"ip,omitempty"`
 Count int `json:"count"`
}
type Inbox struct{
 Rows []Notice `json:"rows"`
 Unread int `json:"unread"`
 NextBefore int64 `json:"next_before,omitempty"`
 Total int `json:"total"`
}
func noticeText(v string,limit int)string{
 v=strings.Map(func(r rune)rune{if r=='\n'||r=='\t'{return ' '};if unicode.IsControl(r){return -1};return r},v)
 runes:=[]rune(v);if len(runes)>limit{v=string(runes[:limit])};return v
}
// Never store raw provider errors, requests, credentials or matched payloads.
func noticeFor(event,title,detail string)Notice{
 route:="logs"
 switch event{
 case EventPublicIPChange,EventDDNSIPChange,EventDDNSRecovery:route="ddns"
 case EventDDNSFailure:route="ddns";detail="DDNS 同步或本地状态保存异常，请查看任务与系统日志。"
 case EventCertExpiry,EventCertRenewSuccess:route="certificates"
 case EventCertRenewFailure:route="certificates";detail="证书续签失败，请查看证书任务详情。"
 case EventGatewayPublicationFailure:route="proxies";detail="原生网关配置未能应用，请查看运行诊断。"
 case EventWAFBan:route="security"
 case EventMaintenanceFailure:route="logs"
 }
 return Notice{At:time.Now().UTC().Format(time.RFC3339Nano),Event:event,Title:noticeText(title,120),Detail:noticeText(detail,1500),Route:route}
}
func withNoticeTarget(n Notice, resource, ip string) Notice {
 n.Resource=noticeText(resource,253)
 if addr,err:=netip.ParseAddr(ip);err==nil{n.IP=addr.Unmap().String()}
 return n
}
func insertNotice(ctx context.Context,tx *sql.Tx,n Notice)error{
 // Coalesce repeated identical unread task failures locally; external delivery
 // remains governed by its existing event/dedup policy.
 if n.Resource!="" && n.Event==EventDDNSFailure {
  res,err:=tx.ExecContext(ctx,`UPDATE notification_inbox SET count=count+1 WHERE id=(SELECT id FROM notification_inbox WHERE event=? AND resource=? AND title=? AND detail=? AND read_at='' AND julianday(at)>=julianday(?) ORDER BY id DESC LIMIT 1)`,n.Event,n.Resource,n.Title,n.Detail,time.Now().UTC().Add(-5*time.Minute).Format(time.RFC3339Nano))
  if err!=nil{return err};affected,err:=res.RowsAffected();if err!=nil{return err};if affected>0{return nil}
 }
 if _,err:=tx.ExecContext(ctx,"INSERT INTO notification_inbox(at,event,title,detail,route,resource,ip) VALUES(?,?,?,?,?,?,?)",n.At,n.Event,n.Title,n.Detail,n.Route,n.Resource,n.IP);err!=nil{return err}
 // Prefer retaining unread notices; enforce the hard bound even if all are unread.
 _,err:=tx.ExecContext(ctx,`DELETE FROM notification_inbox WHERE id IN (SELECT id FROM notification_inbox ORDER BY (read_at='') DESC,id DESC LIMIT -1 OFFSET ?)`,inboxLimit);return err
}
func(s *Service)Inbox(ctx context.Context)(Inbox,error){return s.InboxPage(ctx,0)}
func(s *Service)InboxPage(ctx context.Context,before int64)(Inbox,error){return s.ListInbox(ctx,before,100,false)}
func(s *Service)ListInbox(ctx context.Context,before int64,limit int,unreadOnly bool)(Inbox,error){return s.ListInboxFiltered(ctx,before,limit,unreadOnly,"")}
func(s *Service)ListInboxFiltered(ctx context.Context,before int64,limit int,unreadOnly bool,category string)(Inbox,error){return s.ListInboxOffset(ctx,before,limit,unreadOnly,category,0)}
func(s *Service)ListInboxOffset(ctx context.Context,before int64,limit int,unreadOnly bool,category string,offset int)(Inbox,error){
 result:=Inbox{Rows:[]Notice{}}
 if before<0||limit<1||limit>100||offset<0||offset>inboxLimit||before>0&&offset>0{return result,fmt.Errorf("invalid notification page")}
 if s.historyDB==nil{return result,nil}
 tx,err:=s.historyDB.BeginTx(ctx,&sql.TxOptions{ReadOnly:true});if err!=nil{return result,err};defer tx.Rollback()
 if err=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM notification_inbox WHERE read_at=''").Scan(&result.Unread);err!=nil{return result,err}
 const categoryExpr = `CASE WHEN event IN ('public_ip_change','ddns_ip_change','ddns_failure','ddns_recovery') THEN 'network' WHEN event IN ('cert_expiry','cert_renew_success','cert_renew_failure') THEN 'certificate' WHEN event IN ('waf_block','waf_ban') THEN 'waf' WHEN event IN ('ip_frequent_access','suspected_scan','suspected_cc','login_failure') THEN 'security' ELSE 'system' END`
 const filterExpr = " (?=0 OR read_at='') AND (?='' OR "+categoryExpr+"=?)"
 if err=tx.QueryRowContext(ctx,"SELECT COUNT(*) FROM notification_inbox WHERE"+filterExpr,unreadOnly,category,category).Scan(&result.Total);err!=nil{return result,err}
 rows,err:=tx.QueryContext(ctx,"SELECT id,at,event,title,detail,route,read_at,resource,ip,count FROM notification_inbox WHERE (?=0 OR id<?) AND"+filterExpr+" ORDER BY id DESC LIMIT ? OFFSET ?",before,before,unreadOnly,category,category,limit+1,offset);if err!=nil{return result,err}
 for rows.Next(){var n Notice;if err=rows.Scan(&n.ID,&n.At,&n.Event,&n.Title,&n.Detail,&n.Route,&n.ReadAt,&n.Resource,&n.IP,&n.Count);err!=nil{rows.Close();return result,err};result.Rows=append(result.Rows,n)}
 err=rows.Err();rows.Close();if err!=nil{return result,err};if len(result.Rows)>limit{result.Rows=result.Rows[:limit];result.NextBefore=result.Rows[limit-1].ID};return result,tx.Commit()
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
// ReadAllInbox and ClearReadInbox affect only the station inbox.
func(s *Service)ReadAllInbox(ctx context.Context)(int,error){
 return s.changeInbox(ctx,"UPDATE notification_inbox SET read_at=? WHERE read_at=''",time.Now().UTC().Format(time.RFC3339Nano))
}
func(s *Service)ClearReadInbox(ctx context.Context)(int,error){
 return s.changeInbox(ctx,"DELETE FROM notification_inbox WHERE read_at<>''")
}
func(s *Service)CleanupInbox(ctx context.Context)error{
 _,err:=s.changeInbox(ctx,"DELETE FROM notification_inbox WHERE read_at<>'' AND julianday(read_at)<julianday(?)",time.Now().UTC().AddDate(0,0,-30).Format(time.RFC3339Nano));return err
}
func(s *Service)changeInbox(ctx context.Context,query string,args ...any)(int,error){
 if s.historyDB==nil{return 0,nil}
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return 0,err};defer tx.Rollback()
 if _,err=tx.ExecContext(ctx,query,args...);err!=nil{return 0,err}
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
 // Only infer module from trusted scanner labels, not provider error text.
 module:="";for _,label:=range labels{kind:="";switch{case strings.HasPrefix(label,"FRP "):kind="frp";case strings.HasPrefix(label,"DNSHE "),strings.HasPrefix(label,"DDNS "):kind="ddns";case strings.HasPrefix(label,"SSH "),strings.HasPrefix(label,"证书"):kind="certificates";case strings.HasPrefix(label,"SMTP "),strings.HasPrefix(label,"Webhook "),strings.HasPrefix(label,"Telegram "):kind="notify"};if kind==""||(module!=""&&module!=kind){module="";break};module=kind};n.Resource=module
 tx,err:=s.historyDB.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 var count int
 if err=tx.QueryRowContext(ctx,"SELECT count(*) FROM notification_inbox WHERE event=? AND detail=? AND at>=?",n.Event,n.Detail,time.Now().UTC().Add(-24*time.Hour).Format(time.RFC3339Nano)).Scan(&count);err!=nil{return err}
 if count==0{if err=insertNotice(ctx,tx,n);err!=nil{return err}}
 return tx.Commit()
}
