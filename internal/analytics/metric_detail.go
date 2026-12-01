package analytics

import (
 "context"
 "fmt"
 "time"

 "github.com/fonu/fonu/internal/settings"
)

type MetricDetailRow struct{
 At string `json:"at"`
 ClientIP string `json:"client_ip"`
 Geo string `json:"geo"`
 Service string `json:"service"`
 Path string `json:"path"`
 Status int `json:"status"`
 Kind string `json:"kind"`
 Requests int `json:"requests"`
}
type MetricDetail struct{
 From string `json:"from"`
 To string `json:"to"`
 Total int `json:"total"`
 Rows []MetricDetailRow `json:"rows"`
}

// Detail uses the timestamp of the displayed overview, not the browser clock.
// Read count and page in one transaction so pagination reflects the same query.
func(s *Service)Detail(ctx context.Context,key,metric string,at time.Time,offset,limit int)(MetricDetail,error){
 if at.IsZero()||at.After(time.Now().Add(time.Minute))||offset<0||offset>1000000||limit<1||limit>100{return MetricDetail{},fmt.Errorf("无效统计范围或分页")}
 loc,_:=s.location(ctx)
 p,_,ok:=rollingPeriod(key,at,loc,s.retentionDays(ctx));if !ok{return MetricDetail{},fmt.Errorf("无效统计范围")}
 out:=MetricDetail{From:p.Start.UTC().Format(time.RFC3339),To:p.End.UTC().Format(time.RFC3339),Rows:[]MetricDetailRow{}}
 filter:="";if s.settings!=nil{if exclude,_:=s.settings.GetBool(ctx,settings.KeyAnalyticsExcludePrivateIPs);exclude{filter=privateIPSQL}}
 count:="COUNT(*)";group:="";fields:="ts,client_ip,geo_label,service,path,status,kind,1";order:="ts DESC,id DESC"
 switch metric{
 case "requests":
 case "ips":count="COUNT(DISTINCT client_ip)";fields="MAX(ts),client_ip,MAX(geo_label),'','',0,'',COUNT(*)";group=" GROUP BY client_ip";order="COUNT(*) DESC,client_ip ASC"
 case "blocked":filter+=" AND (kind IN ('blocked','rate_limited','auth_failed') OR status IN (401,403,429))"
 case "scan":filter+=" AND kind='scan_suspected'"
 default:return MetricDetail{},fmt.Errorf("无效统计指标")
 }
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return out,err};defer tx.Rollback()
 where:=" FROM access_facts WHERE ts>=? AND ts<=?"+filter
 if err=tx.QueryRowContext(ctx,"SELECT "+count+where,out.From,out.To).Scan(&out.Total);err!=nil{return out,err}
 rows,err:=tx.QueryContext(ctx,"SELECT "+fields+where+group+" ORDER BY "+order+" LIMIT ? OFFSET ?",out.From,out.To,limit,offset);if err!=nil{return out,err}
 defer rows.Close()
 for rows.Next(){var r MetricDetailRow;if err=rows.Scan(&r.At,&r.ClientIP,&r.Geo,&r.Service,&r.Path,&r.Status,&r.Kind,&r.Requests);err!=nil{return out,err};out.Rows=append(out.Rows,r)}
 if err=rows.Err();err!=nil{return out,err}
 if err=rows.Close();err!=nil{return out,err};return out,tx.Commit()
}
