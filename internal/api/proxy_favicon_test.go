package api
import("net/netip";"testing";"net/url";"context";"time";"sync/atomic";"os")
func TestFaviconPublic(t *testing.T){
 for _,s:=range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","::1","::ffff:192.168.1.1","fc00::1","64:ff9b::a00:1"}{if faviconPublic(netip.MustParseAddr(s)){t.Errorf("allowed %s",s)}}
 if !faviconPublic(netip.MustParseAddr("8.8.8.8")){t.Error("public IP rejected")}
}
func TestFaviconURL(t *testing.T){
 if got,ok:=faviconURL("example.com",8443,true);!ok||got!="https://example.com:8443/favicon.ico"{t.Fatalf("%s %v",got,ok)}
 for _,s:=range []string{"*.example.com","127.0.0.1","foo/bar","localhost","user@example.com"}{if _,ok:=faviconURL(s,443,true);ok{t.Errorf("allowed %s",s)}}
}

func TestFaviconCandidatesSameOrigin(t *testing.T){
 base,_:=url.Parse("https://example.com:8443/")
 got:=faviconCandidates(base,[]byte(`<link rel="shortcut icon" href="/assets/logo.png"><link rel="icon" href="http://127.0.0.1/icon"><link rel="icon" href="//evil.example/icon"><link rel="apple-touch-icon" href="/touch.png">`))
 if len(got)!=2||got[0]!="https://example.com:8443/assets/logo.png"||got[1]!="https://example.com:8443/touch.png"{t.Fatalf("unexpected %v",got)}
}

func TestLocalFaviconRestrictsConfiguredOrigin(t *testing.T){
 for _,s:=range []string{"http://127.0.0.1:80","http://169.254.169.254","http://100.64.0.1","http://example.local","http://user:pass@192.168.1.2","file://192.168.1.2","http://[::ffff:192.168.1.2]"}{if _,ok:=localFaviconURL(s);ok{t.Errorf("allowed %s",s)}}
 got,ok:=localFaviconURL("http://192.168.1.2:8080/base");if !ok||got!="http://192.168.1.2:8080/favicon.ico"{t.Fatalf("%s %v",got,ok)}
 u,_:=url.Parse(got);if _,err:=faviconDialFor(u,true)(context.Background(),"tcp","192.168.1.3:8080");err==nil{t.Fatal("different origin allowed")}
}
func TestFaviconManifestSameOrigin(t *testing.T){
 base,_:=url.Parse("https://example.com/app/manifest.json")
 got:=manifestFaviconCandidates(base,[]byte(`{"icons":[{"src":"icon.png"},{"src":"//other.example/secret.png"},{"src":"http://169.254.169.254/icon"}]}`))
 if len(got)!=1||got[0]!="https://example.com/app/icon.png"{t.Fatalf("%v",got)}
}
func TestFaviconDiskAndNegativeCache(t *testing.T){
 dir:=t.TempDir();key:="local test"
 var calls atomic.Int32
 fetch:=func(context.Context)faviconEntry{calls.Add(1);return faviconEntry{Expires:time.Now().Add(time.Hour),SavedAt:time.Now()}}
 for i:=0;i<2;i++{if _,ok:=cachedFavicon(context.Background(),dir,key,fetch);!ok{t.Fatal("cache unavailable")}}
 if calls.Load()!=1{t.Fatal("negative result fetched again")}
 faviconCache.Lock();delete(faviconCache.entries,dir+"\n"+key);faviconCache.Unlock()
 if _,ok:=cachedFavicon(context.Background(),dir,key,fetch);!ok||calls.Load()!=1{t.Fatal("disk cache missed")}
 if err:=os.WriteFile(faviconDiskPath(dir,key),[]byte("invalid"),0600);err!=nil{t.Fatal(err)}
 if e:=readFaviconDisk(dir,key);!e.Expires.IsZero(){t.Fatal("corrupt cache accepted")}
}
