package nativegateway

import (
 "bufio"
 "net"
 "sync"
 "time"
)

// trackedListener retains raw accepted sockets, including those later hijacked
// by ReverseProxy. Shutdown can close them even after net/http loses ownership.
type trackedListener struct{
 net.Listener
 mu sync.Mutex
 conns map[*trackedConn]struct{}
 stopped bool
}
type trackedConn struct{net.Conn;owner *trackedListener;once sync.Once}
func(t *trackedListener)Accept()(net.Conn,error){
 c,err:=t.Listener.Accept();if err!=nil{return nil,err}
 t.mu.Lock();defer t.mu.Unlock()
 if t.stopped{c.Close();return nil,net.ErrClosed}
 tc:=&trackedConn{Conn:c,owner:t};t.conns[tc]=struct{}{};return tc,nil
}
func(c *trackedConn)Close()error{
 var err error
 c.once.Do(func(){err=c.Conn.Close();c.owner.mu.Lock();delete(c.owner.conns,c);c.owner.mu.Unlock()})
 return err
}
func(t *trackedListener)CloseAll(){
 t.mu.Lock();t.stopped=true
 conns:=make([]*trackedConn,0,len(t.conns));for c:=range t.conns{conns=append(conns,c)}
 t.mu.Unlock()
 _=t.Listener.Close()
 for _,c:=range conns{_ = c.Close()}
}
// CloseConnections revokes already accepted connections without closing
// the listening socket. A newly restrictive snapshot may not leave an old
// unrestricted WebSocket/tunnel or streaming response alive.
func(t *trackedListener)CloseConnections(){
 t.mu.Lock()
 conns:=make([]*trackedConn,0,len(t.conns));for c:=range t.conns{conns=append(conns,c)}
 t.mu.Unlock()
 for _,c:=range conns{_ = c.Close()}
}
func(t *trackedListener)Count()int{t.mu.Lock();defer t.mu.Unlock();return len(t.conns)}

type bufferedConn struct{net.Conn;reader *bufio.Reader}
func(c *bufferedConn)Read(b []byte)(int,error){return c.reader.Read(b)}

// protocolListener is one half of a bounded TLS/plain HTTP accept dispatcher.
// The owning managedListener, not either half, owns the underlying socket.
type protocolListener struct{
 addr net.Addr
 incoming chan net.Conn
 done chan struct{}
 once sync.Once
}
func newProtocolListener(addr net.Addr)*protocolListener{return &protocolListener{addr:addr,incoming:make(chan net.Conn),done:make(chan struct{})}}
func(l *protocolListener)Addr()net.Addr{return l.addr}
func(l *protocolListener)Close()error{l.once.Do(func(){close(l.done)});return nil}
func(l *protocolListener)Accept()(net.Conn,error){
 select{case <-l.done:return nil,net.ErrClosed;case c:=<-l.incoming:return c,nil}
}
func(l *protocolListener)deliver(c net.Conn){
 timer:=time.NewTimer(5*time.Second);defer timer.Stop()
 select{case <-l.done:_=c.Close();case <-timer.C:_=c.Close();case l.incoming<-c:}
}
// No serial blocking on a slow client: only 64 pending classifiers may read
// the first byte, with a strict deadline. TLS still validates the full record.
func splitProtocols(raw *trackedListener,tlsSide,httpSide *protocolListener){
 defer tlsSide.Close();defer httpSide.Close()
 slots:=make(chan struct{},64)
 var workers sync.WaitGroup
 defer workers.Wait()
 for{
  c,err:=raw.Accept();if err!=nil{return}
  select{case slots<-struct{}{}:default:_=c.Close();continue}
  workers.Add(1)
  go func(c net.Conn){
   defer workers.Done();defer func(){<-slots}()
   _=c.SetReadDeadline(time.Now().Add(5*time.Second))
   b:=bufio.NewReaderSize(c,4096);first,err:=b.Peek(1)
   if err!=nil{_ = c.Close();return}
   _=c.SetReadDeadline(time.Time{})
   wrapped:=&bufferedConn{Conn:c,reader:b}
   if first[0]==22{tlsSide.deliver(wrapped);return}
   if first[0]>='A'&&first[0]<='Z'{httpSide.deliver(wrapped);return}
   _=c.Close()
  }(c)
 }
}
