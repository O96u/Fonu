package notify

import (
 "context"
 "encoding/json"
 "fmt"
 "regexp"
 "sort"
 "strings"
 "time"
)

const ddnsReminder = 30*time.Minute

type ddnsFaultState struct{
 Count int
 LastAlert int64
 LastProbe int64
}
type ddnsHealthState struct{
 Faults map[string]ddnsFaultState
 HadAlert bool
}

var ddnsFaultLabels=map[string]string{
 "probe_A":"A / IPv4 公网地址探测失败，未修改对应 DNS 记录",
 "probe_AAAA":"AAAA / IPv6 公网地址探测失败，未修改对应 DNS 记录",
 "credentials":"读取或验证 DNS 凭据失败",
 "zone":"DNS 服务商域名区域查询失败",
 "read_A":"A / IPv4 DNS 记录查询失败",
 "read_AAAA":"AAAA / IPv6 DNS 记录查询失败",
 "write_A":"A / IPv4 DNS 记录更新失败",
 "write_AAAA":"AAAA / IPv6 DNS 记录更新失败",
 "storage":"本地同步状态保存失败，请核对 DNS 实际状态",
 "provider":"DNS 服务商同步失败",
}
var ddnsDomainPattern=regexp.MustCompile(`^[A-Za-z0-9_.-]{1,253}$`)
func ddnsTaskLabel(id int64,domain,provider string)string{
 if !ddnsDomainPattern.MatchString(domain){domain="（查看任务）"}
 switch provider{
 case "cloudflare","dnspod","alidns","tencentcloud","edgeone","esa","volcengine","huaweicloud","baiducloud","dnshe":
 default:provider="未知"
 }
 return fmt.Sprintf("任务 #%d · 域名：%s · 服务商：%s",id,domain,provider)
}

// Only trusted fault codes and validated task metadata enter the outbox.
// No raw provider response, URL query, token or credential is sent.
func nextDDNSHealth(old ddnsHealthState,faults []string,probeAt,now time.Time)(ddnsHealthState,[]string,bool){
 next:=ddnsHealthState{Faults:map[string]ddnsFaultState{},HadAlert:old.HadAlert}
 var messages []string
 for _,code:=range faults{
  label,ok:=ddnsFaultLabels[code];if !ok{continue}
  if _,seen:=next.Faults[code];seen{continue}
  prior:=old.Faults[code]
  probe:=strings.HasPrefix(code,"probe_")
  at:=probeAt.UnixNano()
  if probeAt.IsZero(){at=now.UnixNano()}
  if !probe||prior.LastProbe!=at{
   if prior.Count<1000000{prior.Count++}
   if probe{prior.LastProbe=at}
  }
  threshold:=1;if probe{threshold=3}
  if prior.Count>=threshold&&(prior.LastAlert==0||now.Unix()-prior.LastAlert>=int64(ddnsReminder/time.Second)){
   messages=append(messages,fmt.Sprintf("%s（连续失败 %d 次）",label,prior.Count))
   prior.LastAlert=now.Unix()
   next.HadAlert=true
  }
  next.Faults[code]=prior
 }
 sort.Strings(messages)
 recovered:=len(next.Faults)==0&&old.HadAlert
 if len(next.Faults)==0{next.HadAlert=false}
 return next,messages,recovered
}

// State and queued delivery are committed together. The DDNS policy never
// touches WAF, CC, scan, ban or account-security event cooldowns.
func(s *Service)RecordDDNSHealth(ctx context.Context,id int64,domain,provider string,faults []string,probeAt time.Time)error{
 if s==nil||s.historyDB==nil||s.store==nil{return nil}
 c,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancel()
 view,err:=s.store.Load(c);if err!=nil{return err};cfg:=view.Runtime("","","")
 tx,err:=s.historyDB.BeginTx(c,nil);if err!=nil{return err};defer tx.Rollback()
 // Acquire the write lock before reading state to avoid a stale read-upgrade.
 if _,err=tx.ExecContext(c,"INSERT INTO ddns_alert_state(task_id) VALUES(?) ON CONFLICT(task_id) DO NOTHING",id);err!=nil{return err}
 var raw string
 if err=tx.QueryRowContext(c,"SELECT state FROM ddns_alert_state WHERE task_id=?",id).Scan(&raw);err!=nil{return err}
 var old ddnsHealthState
 if err=json.Unmarshal([]byte(raw),&old);err!=nil{return err}
 if !cfg.OnDDNSFailure {
  _,err=tx.ExecContext(c,"DELETE FROM ddns_alert_state WHERE task_id=?",id)
  if err!=nil{return err};return tx.Commit()
 }
 next,messages,recovered:=nextDDNSHealth(old,faults,probeAt,time.Now())
 if len(next.Faults)==0{
  if _,err=tx.ExecContext(c,"DELETE FROM ddns_alert_state WHERE task_id=?",id);err!=nil{return err}
 }else{
  b,e:=json.Marshal(next);if e!=nil{return e}
  if _,err=tx.ExecContext(c,"UPDATE ddns_alert_state SET state=? WHERE task_id=?",string(b),id);err!=nil{return err}
 }
 resource:=fmt.Sprint(id);label:=ddnsTaskLabel(id,domain,provider)
 if len(messages)>0{
  // Bypass the legacy generic sanitizer only for this constructed safe text.
  n:=withNoticeTarget(noticeFor(EventDDNSFailure,"DDNS 更新失败",""),resource,"")
  n.Detail=noticeText(label+"；"+strings.Join(messages,"；"),1500)
  if err=insertEvent(c,tx,n,cfg);err!=nil{return err}
 }
 if recovered{
  n:=withNoticeTarget(noticeFor(EventDDNSRecovery,"DDNS 同步已恢复",label+"；所有已启用记录同步检查成功。"),resource,"")
  if err=insertEvent(c,tx,n,cfg);err!=nil{return err}
 }
 return tx.Commit()
}
