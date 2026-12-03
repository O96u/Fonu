package acme

import (
 "context"
 "io"
 "net/http"
 "strconv"
 "strings"
 "time"
)

// Preserve both the HTTP client's own deadline and application cancellation.
type jobTransport struct{ctx context.Context;base http.RoundTripper;onRateLimit func(time.Time)}
func(t jobTransport)RoundTrip(r *http.Request)(*http.Response,error){
 ctx,cancel:=context.WithCancel(r.Context())
 stop:=context.AfterFunc(t.ctx,cancel)
 finish:=func(){stop();cancel()}
 if t.ctx.Err()!=nil{finish();return nil,t.ctx.Err()}
 resp,err:=t.base.RoundTrip(r.Clone(ctx))
 if err!=nil{finish();return nil,err}
 if t.onRateLimit!=nil && (resp.StatusCode==http.StatusTooManyRequests || (resp.StatusCode==http.StatusServiceUnavailable&&resp.Header.Get("Retry-After")!="")){
  t.onRateLimit(retryAfter(resp.Header.Get("Retry-After"),time.Now()))
 }
 if resp.Body==nil{finish();return resp,nil}
 resp.Body=&jobResponseBody{ReadCloser:resp.Body,finish:finish}
 return resp,nil
}
type jobResponseBody struct{io.ReadCloser;finish func()}
func(b *jobResponseBody)Close()error{defer b.finish();return b.ReadCloser.Close()}

func retryAfter(value string,now time.Time)time.Time{
 value=strings.TrimSpace(value)
 if seconds,err:=strconv.ParseInt(value,10,32);err==nil&&seconds>=0{return now.Add(time.Duration(seconds)*time.Second)}
 if until,err:=http.ParseTime(value);err==nil&&until.After(now){return until}
 return now.Add(6*time.Hour)
}
