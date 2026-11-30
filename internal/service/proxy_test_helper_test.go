package service

import (
 "database/sql"
 "testing"
 "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/settings"
 "net/http"
)

func newTestProxyService(t *testing.T,cfg config.Config,db *sql.DB,store *proxy.Store,certs *certificate.Store,st *settings.Store)*ProxyService{
 t.Helper()
 svc:=NewProxyService(cfg,db,store,certs,st)
 svc.live=nativegateway.NewLoopbackManager(func(h http.Handler)http.Handler{return h})
 t.Cleanup(func(){if err:=svc.CloseNative();err!=nil{t.Error(err)}})
 return svc
}
