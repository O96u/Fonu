package analytics

import (
 "context"
 "time"

 "github.com/fonu/fonu/internal/awareness"
)

// Dashboard windows end at the latest included second, with fixed-duration
// buckets. This avoids calendar-midnight resets and DST ambiguity.
func rollingPeriod(key string,now time.Time,loc *time.Location,retention int)(awareness.Period,int,bool){
 var step time.Duration;var count,days int;var kind string
 switch key{
 case awareness.Range1h:step=time.Minute;count=60;days=1;kind="minute"
 case awareness.Range24h:step=time.Hour;count=24;days=1;kind="hour"
 case awareness.Range7d:step=24*time.Hour;count=7;if retention>0&&retention<count{count=retention};days=count;kind="rolling_day"
 default:return awareness.Period{},0,false
 }
 if loc==nil{loc=time.Local}
 end:=now.In(loc).Truncate(time.Second)
 start:=end.Add(time.Second).Add(-time.Duration(count)*step)
 return awareness.Period{Range:key,Start:start,End:end,BucketKind:kind,MaxBuckets:count},days,true
}
func rollingStep(kind string)time.Duration{
 switch kind{case "minute":return time.Minute;case "hour":return time.Hour;case "rolling_day":return 24*time.Hour}
 return 0
}
func(s *Service)queryRollingMinutes(ctx context.Context,p awareness.Period,ipFilter string)(SeriesBlock,int,error){
 out:=SeriesBlock{Granularity:"minute",Labels:make([]string,p.MaxBuckets),Requests:make([]int,p.MaxBuckets),UniqueIPs:make([]int,p.MaxBuckets),Bytes:make([]int64,p.MaxBuckets)}
 for i:=range out.Labels{out.Labels[i]=p.Start.Add(time.Duration(i)*time.Minute).Format("15:04")}
 rows,err:=s.db.QueryContext(ctx,`SELECT CAST((unixepoch(ts)-?)/60 AS INTEGER),COUNT(*),COUNT(DISTINCT client_ip),COALESCE(SUM(bytes_sent),0)
 FROM access_facts WHERE ts>=? AND ts<=?`+ipFilter+` GROUP BY 1`,p.Start.Unix(),p.Start.UTC().Format(time.RFC3339),p.End.UTC().Format(time.RFC3339))
 if err!=nil{return out,-1,err};defer rows.Close()
 for rows.Next(){var i,n,ips int;var bytes int64;if err=rows.Scan(&i,&n,&ips,&bytes);err!=nil{return out,-1,err};if i>=0&&i<p.MaxBuckets{out.Requests[i]=n;out.UniqueIPs[i]=ips;out.Bytes[i]=bytes}}
 return out,p.MaxBuckets-1,rows.Err()
}
