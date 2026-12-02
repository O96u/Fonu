package acme

import (
 "context"
 "io"
 "net/http"
)

// Preserve both the HTTP client's own deadline and application cancellation.
type jobTransport struct{ctx context.Context;base http.RoundTripper}
func(t jobTransport)RoundTrip(r *http.Request)(*http.Response,error){
 ctx,cancel:=context.WithCancel(r.Context())
 stop:=context.AfterFunc(t.ctx,cancel)
 finish:=func(){stop();cancel()}
 if t.ctx.Err()!=nil{finish();return nil,t.ctx.Err()}
 resp,err:=t.base.RoundTrip(r.Clone(ctx))
 if err!=nil{finish();return nil,err}
 if resp.Body==nil{finish();return resp,nil}
 resp.Body=&jobResponseBody{ReadCloser:resp.Body,finish:finish}
 return resp,nil
}
type jobResponseBody struct{io.ReadCloser;finish func()}
func(b *jobResponseBody)Close()error{defer b.finish();return b.ReadCloser.Close()}
