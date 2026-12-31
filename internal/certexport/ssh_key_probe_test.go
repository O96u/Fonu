//go:build !fnstore

package certexport

import (
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "net"
 "testing"
 "time"
 certstore "github.com/fonu/fonu/internal/certificate"
 "golang.org/x/crypto/ssh"
)

func TestProbeSSHHostKeyBeforeAuthentication(t *testing.T){
 _,private,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 signer,err:=ssh.NewSignerFromKey(private);if err!=nil{t.Fatal(err)}
 listener,err:=net.Listen("tcp","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer listener.Close()
 done:=make(chan bool,1)
 go func(){
  conn,e:=listener.Accept();if e!=nil{done<-false;return};defer conn.Close()
  _=conn.SetDeadline(time.Now().Add(5*time.Second))
  authenticated:=false
  cfg:=&ssh.ServerConfig{PasswordCallback:func(ssh.ConnMetadata,[]byte)(*ssh.Permissions,error){authenticated=true;return nil,nil},PublicKeyCallback:func(ssh.ConnMetadata,ssh.PublicKey)(*ssh.Permissions,error){authenticated=true;return nil,nil}}
  cfg.AddHostKey(signer)
  server,_,_,_:=ssh.NewServerConn(conn,cfg);if server!=nil{server.Close()}
  done<-!authenticated
 }()
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 actual,err:=ProbeSSHHostKey(ctx,certstore.SSHExportConfig{Host:"127.0.0.1",Port:listener.Addr().(*net.TCPAddr).Port,Password:"must-not-be-used"})
 if err!=nil||actual!=ssh.FingerprintSHA256(signer.PublicKey()){t.Fatalf("probe: %q %v",actual,err)}
 select{case safe:=<-done:if !safe{t.Fatal("authentication occurred during probe")};case <-ctx.Done():t.Fatal("server did not close")}
}
