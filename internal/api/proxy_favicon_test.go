package api
import("net/netip";"testing";"net/url";"context";"time";"sync/atomic";"os";"sync";"bytes";"image";"image/png";"net/http";"net/http/httptest";"fmt";"path/filepath";"strings";"github.com/fonu/fonu/internal/config";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/proxy";"github.com/fonu/fonu/internal/service")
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
 got,ok:=localFaviconURL("http://192.168.1.2:8080/base");if !ok||got!="http://192.168.1.2:8080/base"{t.Fatalf("%s %v",got,ok)}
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

func testIconPNG(t *testing.T)[]byte{
 t.Helper()
 var b bytes.Buffer
 if err:=png.Encode(&b,image.NewRGBA(image.Rect(0,0,16,16)));err!=nil{t.Fatal(err)}
 return b.Bytes()
}
func TestFaviconDiscoveryManifestAndRedirect(t *testing.T){
 data:=testIconPNG(t)
 var forbidden atomic.Int32
 other:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){forbidden.Add(1);w.Write(data)}));defer other.Close()
 for _,mode:=range []string{"ico","html","manifest","oversize","invalid","redirect"}{
 t.Run(mode,func(t *testing.T){
  server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   switch r.URL.Path{
   case "/favicon.ico":
    switch mode{case "ico":w.Write(data);case "oversize":w.Write(make([]byte,faviconMax+1));case "invalid":fmt.Fprint(w,"<html>not an image</html>");case "redirect":http.Redirect(w,r,other.URL+"/icon.png",http.StatusFound);default:http.NotFound(w,r)}
   case "/":
    if mode=="html"{fmt.Fprint(w,`<link rel="icon" href="/assets/icon.png">`)}else if mode=="manifest"{fmt.Fprint(w,`<link rel="manifest" href="/app/manifest.json">`)}else{http.NotFound(w,r)}
   case "/app/manifest.json":fmt.Fprint(w,`{"icons":[{"src":"icon.png"}]}`)
   case "/assets/icon.png","/app/icon.png":w.Write(data)
   default:http.NotFound(w,r)
   }
  }));defer server.Close()
  ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
  result:=discoverFavicon(ctx,server.URL+"/favicon.ico",http.DefaultTransport)
  want:=mode=="ico"||mode=="html"||mode=="manifest"
  if (len(result.Data)>0)!=want{t.Fatalf("unexpected discovery success=%v want=%v",len(result.Data)>0,want)}
  if want&&(result.MIME!="image/png"||!bytes.Equal(result.Data,data)){t.Fatal("invalid image data")}
  if forbidden.Load()!=0{t.Fatal("cross-origin redirect was fetched")}
 })
 }
}
func TestFaviconConcurrentRequestsAndStaleRecovery(t *testing.T){
 dir:=t.TempDir();key:="shared"
 data:=testIconPNG(t)
 var calls atomic.Int32
 fetch:=func(context.Context)faviconEntry{calls.Add(1);return faviconEntry{Data:data,MIME:"image/png",SavedAt:time.Now(),Expires:time.Now().Add(time.Hour)}}
 var wg sync.WaitGroup
 for i:=0;i<24;i++{wg.Add(1);go func(){defer wg.Done();e,ok:=cachedFavicon(context.Background(),dir,key,fetch);if !ok||!bytes.Equal(e.Data,data){t.Error("missing shared icon")}}()}
 wg.Wait()
 if calls.Load()!=1{t.Fatalf("duplicate fetches: %d",calls.Load())}
 // Force expiration, simulate a restart, then verify an outage keeps the
 // last successful image rather than replacing it with a negative entry.
 e:=readFaviconDisk(dir,key);e.Expires=time.Now().Add(-time.Minute);writeFaviconDisk(dir,key,e)
 faviconCache.Lock();delete(faviconCache.entries,dir+"\n"+key);faviconCache.Unlock()
 got,ok:=cachedFavicon(context.Background(),dir,key,func(context.Context)faviconEntry{return faviconEntry{SavedAt:time.Now(),Expires:time.Now().Add(time.Hour)}})
 if !ok||!bytes.Equal(got.Data,data){t.Fatal("last good image discarded")}
}

func TestFaviconSubpathDiscovery(t *testing.T){
 data:=testIconPNG(t)
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  switch r.URL.Path{case "/app/":fmt.Fprint(w,`<link rel="icon" href="assets/icon.png">`);case "/app/assets/icon.png":w.Write(data);default:http.NotFound(w,r)}
 }));defer server.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 got:=discoverFavicon(ctx,server.URL+"/app/",http.DefaultTransport)
 if !bytes.Equal(got.Data,data){t.Fatal("subpath icon not discovered")}
}

func TestDisabledProxyServesCachedFavicon(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=proxy.NewStore(conn)
 rule,err:=store.Create(ctx,proxy.CreateInput{Upstream:"http://192.168.1.20:8080",Hosts:[]string{"icon.example.test"},ListenPort:8080,ListenIPv4:true,Enabled:false,Name:"fixture"});if err!=nil{t.Fatal(err)}
 if rule.Enabled{t.Fatal("expected disabled rule")}
 cfg:=config.Config{DataDir:dir}
 h:=NewProxyHandler(cfg,service.NewProxyService(cfg,conn,store,nil,nil),nil,nil)
 target,_:=faviconURL("icon.example.test",8080,false)
 local,_:=localFaviconURL(rule.Upstream)
 key:=strings.Join([]string{"favicon-v2",local,target,""},"\n")
 data:=testIconPNG(t)
 writeFaviconDisk(filepath.Join(dir,"cache","service-icons"),key,faviconEntry{Data:data,MIME:"image/png",SavedAt:time.Now(),Expires:time.Now().Add(time.Hour)})
 r:=httptest.NewRequest("GET",fmt.Sprintf("/api/proxies/%d/favicon",rule.ID),nil)
 r.SetPathValue("id",fmt.Sprint(rule.ID))
 w:=httptest.NewRecorder()
 h.Favicon(w,r)
 if w.Code!=200||!bytes.Equal(w.Body.Bytes(),data){t.Fatalf("disabled rule favicon status=%d",w.Code)}
}
