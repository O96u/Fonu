package nativegateway

import (
 "context"
 "crypto/tls"
 "errors"
 "fmt"
 "net"
 "net/http"
 "os"
 "strconv"
 "syscall"
 "sync"
 "sync/atomic"
 "time"
 "github.com/fonu/fonu/internal/proxy"
)

// ListenerManager owns the selected native data plane. A single snapshot
// swap publishes all routes and
// TLS certificates only after every new socket has been reserved.
type ListenerManager struct{
 mu sync.Mutex
 active atomic.Pointer[Snapshot]
 servers map[ListenerKey]*managedListener
 retired map[*managedListener]struct{}
 bind func(ListenerKey)(net.Listener,error)
 guard func(http.Handler)http.Handler
 closed bool
 revision uint64
 publishedAt time.Time
 metrics gatewayMetrics
}
type managedListener struct{
 server *http.Server
 ln *trackedListener
 plain *http.Server
 secure bool
 stopping atomic.Bool
 done chan struct{}
}
func NewLoopbackManager(guard func(http.Handler)http.Handler)*ListenerManager{
 return &ListenerManager{servers:map[ListenerKey]*managedListener{},retired:map[*managedListener]struct{}{},guard:guard,bind:func(k ListenerKey)(net.Listener,error){
  host:="127.0.0.1";if k.Network=="tcp6"{host="::1"}
  return net.Listen(k.Network,net.JoinHostPort(host,strconv.Itoa(k.Port)))
 }}
}
// NewDevelopmentManager binds the production gateway addresses.
func NewDevelopmentManager(reservedPort int)*ListenerManager{
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h})
 m.bind=func(k ListenerKey)(net.Listener,error){
  if k.Port==reservedPort{return nil,fmt.Errorf("端口 %d 与 Fonu 管理后台端口冲突，请选择其他监听端口",k.Port)}
  host:="0.0.0.0";if k.Network=="tcp6"{host="::"}
  return net.Listen(k.Network,net.JoinHostPort(host,strconv.Itoa(k.Port)))
 };return m
}
type LiveStatus struct{
 State string `json:"state"`
 Listeners int `json:"listeners"`
 Revision uint64 `json:"revision"`
 RegionPolicies int `json:"region_policies"`
 RegionCIDRsV4 int `json:"region_cidrs_v4"`
 RegionCIDRsV6 int `json:"region_cidrs_v6"`
 PublishedAt string `json:"published_at,omitempty"`
 Connections int `json:"connections"`
 Metrics MetricsStatus `json:"metrics"`
 RetiredConnections int `json:"retired_connections"`
 WAFEngines int `json:"waf_engines"`
}
func(m *ListenerManager)Status()LiveStatus{
 m.mu.Lock();defer m.mu.Unlock()
 state:="stopped";n:=0;connections:=0
 if m.active.Load()!=nil{state="running"}
 for _,s:=range m.servers{connections+=s.ln.Count();select{case <-s.done:state="error";default:n++}}
 retired:=0;for s:=range m.retired{retired+=s.ln.Count()}
 engines,regionPolicies,v4,v6:=0,0,0,0
 if active:=m.active.Load();active!=nil{engines=len(active.engines);for key:=range active.whitelistEngines{if active.engines[key]==nil{engines++}};regionPolicies=active.regionPolicies;v4=active.regionCIDRsV4;v6=active.regionCIDRsV6}
 published:="";if !m.publishedAt.IsZero(){published=m.publishedAt.UTC().Format(time.RFC3339)}
 return LiveStatus{State:state,Listeners:n,Revision:m.revision,Connections:connections,Metrics:m.metrics.status(),RetiredConnections:retired,WAFEngines:engines,RegionPolicies:regionPolicies,RegionCIDRsV4:v4,RegionCIDRsV6:v6,PublishedAt:published}
}
// Compile uses immutable policy references from the active snapshot only.
// No candidate can change existing policy or sockets before Prepare commits.
func(m *ListenerManager)Compile(rules []proxy.Rule,opts CompileOptions)(*Snapshot,Compatibility){
 opts.previous=m.active.Load()
 return Compile(rules,opts)
}
func(m *ListenerManager)Apply(candidate *Snapshot)error{
 commit,abort,err:=m.Prepare(candidate);if err!=nil{return err};defer abort();commit();return nil
}
// Prepare reserves sockets without changing the active snapshot. Its returned
// commit and abort functions are mutually exclusive and must be called once.
func(m *ListenerManager)Prepare(candidate *Snapshot)(commit,abort func(),err error){
 if candidate==nil{return nil,nil,fmt.Errorf("invalid candidate")}
 if m.guard==nil{return nil,nil,fmt.Errorf("listener requires explicit guard")}
 m.mu.Lock()
 if m.closed{m.mu.Unlock();return nil,nil,fmt.Errorf("listener manager closed")}
 staged:=map[ListenerKey]*managedListener{}
 rollback:=func(){for _,s:=range staged{_ = s.ln.Close()};if m.active.Load()!=candidate{candidate.retire()};m.mu.Unlock()}
 for k,l:=range candidate.listeners{
  if existing:=m.servers[k];existing!=nil{
   select{case <-existing.done:rollback();return nil,nil,fmt.Errorf("existing listener stopped: %v",k);default:}
   if existing.secure!=l.secure{rollback();return nil,nil,fmt.Errorf("protocol change requires controlled restart: %v",k)}
   continue
  }
  ln,err:=m.bind(k);if err!=nil{rollback();return nil,nil,listenerBindError(k,err)}
  handler:=m.metrics.wrap(m.guard(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   s:=m.active.Load();if s==nil{writeGatewayError(w,r,503,"gateway not ready");return}
   s.Handler(k).ServeHTTP(w,r)
  })))
  server:=&http.Server{Handler:handler,DisableGeneralOptionsHandler:true,ReadHeaderTimeout:10*time.Second,IdleTimeout:90*time.Second,MaxHeaderBytes:64*1024}
  if l.secure{
   server.TLSConfig=&tls.Config{MinVersion:tls.VersionTLS12,GetConfigForClient:func(hello *tls.ClientHelloInfo)(*tls.Config,error){
    s:=m.active.Load();if s==nil{return nil,fmt.Errorf("gateway not ready")}
    cfg:=s.TLSConfig(k);if cfg==nil{return nil,fmt.Errorf("listener removed")}
    return cfg.GetConfigForClient(hello)
   }}
  }
  managed:=&managedListener{server:server,ln:&trackedListener{Listener:ln,conns:map[*trackedConn]struct{}{}},secure:l.secure,done:make(chan struct{})}
  if l.secure{managed.plain=&http.Server{Handler:m.metrics.wrap(m.guard(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){s:=m.active.Load();if s==nil{writeGatewayError(w,r,503,"gateway not ready");return};s.RedirectHandler(k).ServeHTTP(w,r)}))),ReadHeaderTimeout:5*time.Second,IdleTimeout:10*time.Second,MaxHeaderBytes:16*1024,DisableGeneralOptionsHandler:true}}
  staged[k]=managed
 }
 var once sync.Once
 abort=func(){once.Do(rollback)}
 commit=func(){once.Do(func(){defer m.mu.Unlock()
 // Only a successful publication may clear active temporary bans.
 for id,b:=range candidate.bans{b.clearWhitelist(candidate.whitelistPolicies[id])}
 previous:=m.active.Swap(candidate);m.revision++;m.publishedAt=time.Now()
 if previous!=candidate{
  previous.retire()
  // A restricted scope takes effect for already connected clients as
  // well as new requests. Do not leave an old hijacked stream alive.
  for k,s:=range m.servers{if pathScopeRevoked(previous,candidate,k){s.ln.CloseConnections()}}
 }
 for k,s:=range staged{
  m.servers[k]=s
  go func(s *managedListener){
   defer close(s.done)
   if s.secure{
    tlsSide,plainSide:=newProtocolListener(s.ln.Addr()),newProtocolListener(s.ln.Addr())
    go splitProtocols(s.ln,tlsSide,plainSide)
    go func(){_ = s.plain.Serve(plainSide)}()
    _ = s.server.ServeTLS(tlsSide,"","")
    _ = s.plain.Close();if !s.stopping.Load(){s.ln.CloseAll()}
   }else{_ = s.server.Serve(s.ln)}
  }(s)
 }
 for k,s:=range m.servers{
  if _,ok:=candidate.listeners[k];!ok{
   delete(m.servers,k)
   // No new requests can route via the removed key after publication.
   // Gracefully finish ordinary active requests; bound shutdown duration.
   s.stopping.Store(true);m.retired[s]=struct{}{}
   _ = s.ln.Close()
   go func(){drainListener(s);m.mu.Lock();delete(m.retired,s);m.mu.Unlock()}()
  }
 }
 })}
 return commit,abort,nil
}
func drainListener(s *managedListener){
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
 if s.plain!=nil{_ = s.plain.Close()}
 if err:=s.server.Shutdown(ctx);err!=nil{_ = s.server.Close()}
 s.ln.CloseAll()
}
func(m *ListenerManager)Close()error{
 m.mu.Lock();defer m.mu.Unlock()
 m.closed=true;m.active.Swap(nil).retire()
 var err error
 for s:=range m.retired{s.ln.CloseAll();_ = s.server.Close();if s.plain!=nil{_ = s.plain.Close()}}
 for k,s:=range m.servers{
  s.stopping.Store(true)
  if s.plain!=nil{_ = s.plain.Close()}
  if e:=s.server.Close();e!=nil&&!errors.Is(e,net.ErrClosed){err=errors.Join(err,e)}
  s.ln.CloseAll()
  if e:=s.ln.Close();e!=nil&&!errors.Is(e,net.ErrClosed){err=errors.Join(err,e)}
  delete(m.servers,k)
 }
 return err
}

// RegionPrefixChanges compares immutable compiled sets by policy. Counts are
// prefix additions/removals, not exact address-space changes.
func(m *ListenerManager) RegionPrefixChanges(candidate *Snapshot)(added4,removed4,added6,removed6 int){
 var old,next map[string]prefixes
 if s:=m.active.Load();s!=nil{old=s.regionSets}
 if candidate!=nil{next=candidate.regionSets}
 for policy,set:=range next{
  for p:=range set{if _,ok:=old[policy][p];!ok{if p.Addr().Is4(){added4++}else{added6++}}}
 }
 for policy,set:=range old{
  for p:=range set{if _,ok:=next[policy][p];!ok{if p.Addr().Is4(){removed4++}else{removed6++}}}
 }
 return
}

// Report the actual bind result rather than assuming all non-root processes
// cannot bind low ports (the kernel threshold and file capabilities may differ).
func listenerBindError(k ListenerKey,err error)error{
 if errors.Is(err,os.ErrPermission){
  if k.Port<1024{return fmt.Errorf("无法监听 %d 端口（%s）：系统拒绝低端口绑定权限。普通 FPK 请使用 1024–65535 的空闲端口（例如 HTTPS 9443），或由管理员选择对应 Root 版；原有配置未切换。底层错误：%w",k.Port,k.Network,err)}
  return fmt.Errorf("无法监听 %d 端口（%s）：系统拒绝绑定权限，请检查运行用户及系统安全策略。底层错误：%w",k.Port,k.Network,err)
 }
 if errors.Is(err,syscall.EADDRINUSE){return fmt.Errorf("无法监听 %d 端口（%s）：端口已被其他进程或监听地址占用，请释放端口或选择其他端口。底层错误：%w",k.Port,k.Network,err)}
 if errors.Is(err,syscall.EADDRNOTAVAIL)||errors.Is(err,syscall.EAFNOSUPPORT){return fmt.Errorf("无法监听 %d 端口（%s）：当前系统不支持该监听地址或地址族，请检查 IPv4/IPv6 配置。底层错误：%w",k.Port,k.Network,err)}
 return fmt.Errorf("无法监听 %d 端口（%s）：%w",k.Port,k.Network,err)
}
