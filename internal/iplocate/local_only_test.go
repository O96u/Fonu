package iplocate

import (
 "context"
 "testing"

 "github.com/fonu/fonu/internal/config"
)

func TestAttributionLocalOnly(t *testing.T){
 s:=New(config.Config{DataDir:t.TempDir()})
 if opt:=s.Options();opt.Enabled||opt.URL!=""||!opt.Fallback{t.Fatalf("unexpected attribution options %+v",opt)}
 if got:=s.ResolveRemoteBatch(context.Background(),RemoteOptions{Enabled:true,URL:"http://127.0.0.1:1"},[]string{"223.5.5.5"});len(got)!=0{t.Fatal("remote query unexpectedly enabled")}
}
