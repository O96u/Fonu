package service

import (
 "context"
 "database/sql"
 "errors"
 "fmt"

 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/settings"
)

// Caller holds applyMu. SQLite changes are committed only after every new
// listener has been reserved. No generated configuration files are written.
func mutateProxy[T any](ctx context.Context,s *ProxyService,mutate func(*proxy.Store)(T,error))(T,error){
 return mutateProxyWithOptions(ctx,s,func(store *proxy.Store,_ *sql.Tx)(T,error){return mutate(store)},nil)
}

func mutateProxyWithOptions[T any](ctx context.Context,s *ProxyService,mutate func(*proxy.Store,*sql.Tx)(T,error),override func(*gatewayOptions))(T,error){
 var zero T
 if s.live==nil{return zero,fmt.Errorf("原生网关未初始化")}
 if err:=s.recoverPendingLocked(ctx);err!=nil{return zero,err}
 certs,err:=s.loadCertSources(ctx);if err!=nil{return zero,err}
 opts:=s.loadGenerateOptions(ctx);if override!=nil{override(&opts)}
 tx,err:=s.db.BeginTx(ctx,nil);if err!=nil{return zero,err};defer tx.Rollback()
 store:=proxy.NewStoreWithTx(tx)
 value,err:=mutate(store,tx);if err!=nil{return zero,err}
 opts.WAFProfilesRaw,opts.WAFProfilesError=readWAFProfilesRaw(ctx,tx,proxy.WAFProfileKey)
 if opts.WAFProfilesError!=nil{return zero,opts.WAFProfilesError}
 profiles,err:=nativegateway.ParseWAFProfiles(opts.WAFProfilesRaw);if err!=nil{return zero,err}
 if err=validateWAFBindings(ctx,tx,profiles);err!=nil{return zero,err}
 rules,err:=store.ListEnabled(ctx);if err!=nil{return zero,err}
 mode:="off"
 err=tx.QueryRowContext(ctx,"SELECT value FROM settings WHERE key=?",settings.KeyWAFDefaultMode).Scan(&mode)
 if errors.Is(err,sql.ErrNoRows){mode="off";err=nil};if err!=nil{return zero,err};if mode==""{mode="off"}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return zero,err}
 commit,abort,err:=s.live.Prepare(candidate);if err!=nil{return zero,err};defer abort()
 if err=tx.Commit();err!=nil{return zero,err}
 commit()
 return value,nil
}
