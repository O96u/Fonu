package ddns
import("context";"errors";"log/slog";"testing")
type familyProvider struct{reads,writes []string;fail string}
func(p *familyProvider)Name()string{return "test"}
func(p *familyProvider)Verify(context.Context,Credentials)error{return nil}
func(p *familyProvider)HasZone(context.Context,Credentials,string)(bool,error){return true,nil}
func(p *familyProvider)GetRecordIP(_ context.Context,_ Credentials,_,_,kind string)(string,error){p.reads=append(p.reads,kind);if kind==p.fail{return "",errors.New("provider failure")};return "",nil}
func(p *familyProvider)UpdateRecord(_ context.Context,_ Credentials,_,_,kind,ip string)error{p.writes=append(p.writes,kind+":"+ip);return nil}
func TestSyncRecordFamiliesNeverWritesHistoricalAddress(t *testing.T){
 cfg:=Config{IPv4Enabled:true,IPv6Enabled:true,LastIPv4:"9.9.9.9",LastIPv6:"2606:4700::1001"}
 for _,tc:=range []struct{name,v4,v6,fail,want string}{{"v4 probe failed","","2606:4700::1111","","AAAA:2606:4700::1111"},{"v6 probe failed","8.8.8.8","","","A:8.8.8.8"},{"v4 provider failed","8.8.8.8","2606:4700::1111","A","AAAA:2606:4700::1111"},{"private IPv4","192.168.1.1","2606:4700::1111","","AAAA:2606:4700::1111"}}{
 t.Run(tc.name,func(t *testing.T){p:=&familyProvider{fail:tc.fail};dr,changes,ok,err:=syncRecordFamilies(context.Background(),p,Credentials{},"example.test","a","a.example.test",cfg,tc.v4,tc.v6,slog.Default());if err==nil||ok!=1||len(changes)!=1||len(p.writes)!=1||p.writes[0]!=tc.want||dr.Status!="error"{t.Fatalf("record=%+v writes=%v changes=%v successes=%d err=%v",dr,p.writes,changes,ok,err)}})
 }
 p:=&familyProvider{};_,_,ok,err:=syncRecordFamilies(context.Background(),p,Credentials{},"example.test","a","a.example.test",cfg,"","",slog.Default());if err==nil||ok!=0||len(p.reads)!=0||len(p.writes)!=0{t.Fatal("failed probes contacted provider")}
}
