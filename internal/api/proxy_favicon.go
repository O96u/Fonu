package api

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "sort"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "strconv"
 "strings"
 "sync"
 "time"

 "golang.org/x/net/html"
)

const faviconMax = 256 * 1024
const faviconTTL = 7*24*time.Hour
const faviconNegativeTTL = 6*time.Hour
const faviconDiskLimit = 256

type faviconEntry struct {
 Data []byte `json:"data,omitempty"`
 MIME string `json:"mime,omitempty"`
 Expires time.Time `json:"expires"`
 SavedAt time.Time `json:"saved_at"`
}
type faviconFlight struct { done chan struct{}; entry faviconEntry }
var faviconCache = struct {
 sync.Mutex
 entries map[string]faviconEntry
 inflight map[string]*faviconFlight
}{entries: make(map[string]faviconEntry), inflight: make(map[string]*faviconFlight)}
var faviconSlots = make(chan struct{}, 4)

// Only public addresses are allowed, including after DNS resolution.
// Pin the actual dial to a checked address to prevent DNS rebinding.
func faviconPublic(ip netip.Addr) bool {
 ip = ip.Unmap()
 if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() { return false }
 for _, prefix := range []string{"100.64.0.0/10","192.0.0.0/24","192.0.2.0/24","198.18.0.0/15","198.51.100.0/24","203.0.113.0/24","240.0.0.0/4","2001:db8::/32","64:ff9b::/96","64:ff9b:1::/48","2002::/16","2001::/23"} {
  if netip.MustParsePrefix(prefix).Contains(ip) { return false }
 }
 return true
}
func faviconDial(ctx context.Context, network, addr string) (net.Conn,error) {
 host, port, err := net.SplitHostPort(addr)
 if err != nil { return nil,err }
 ips, err := net.DefaultResolver.LookupNetIP(ctx,"ip",host)
 if err != nil { return nil,err }
 for _, ip := range ips { if !faviconPublic(ip) { return nil,fmt.Errorf("non-public favicon address") } }
 for _, ip := range ips {
  conn, err := (&net.Dialer{Timeout:2*time.Second}).DialContext(ctx,network,net.JoinHostPort(ip.String(),port))
  if err == nil { return conn,nil }
 }
 return nil,fmt.Errorf("favicon unavailable")
}
func faviconURL(domain string, port int, https bool) (string,bool) {
 domain = strings.TrimSpace(domain)
 if domain == "" || strings.ContainsAny(domain,"/*:@?#\\[] ") || net.ParseIP(domain)!=nil || !strings.Contains(domain,".") || port<1 || port>65535 { return "",false }
 scheme := "http"
 if https { scheme = "https" }
 host := domain
 if (https && port!=443) || (!https && port!=80) { host=net.JoinHostPort(domain,strconv.Itoa(port)) }
 return (&url.URL{Scheme:scheme,Host:host,Path:"/favicon.ico"}).String(),true
}
// Only same-origin HTTP(S) redirects and icon links are followed. Every
// connection continues to use the public-address-only, pinned dialer.
func sameFaviconOrigin(a,b *url.URL) bool {
 return a != nil && b != nil && a.Scheme == b.Scheme && strings.EqualFold(a.Host,b.Host) && b.User==nil && (b.Scheme=="http"||b.Scheme=="https")
}
func faviconCandidates(base *url.URL, data []byte) []string {
 z:=html.NewTokenizer(strings.NewReader(string(data)))
 var out []string
 for len(out)<4 {
  tt:=z.Next()
  if tt==html.ErrorToken {break}
  if tt!=html.StartTagToken && tt!=html.SelfClosingTagToken {continue}
  t:=z.Token()
  if t.Data!="link" {continue}
  var rel,href string
  for _,a:=range t.Attr {switch a.Key {case "rel":rel=a.Val;case "href":href=a.Val}}
  icon:=false
  for _,v:=range strings.Fields(strings.ToLower(rel)){if v=="icon"||v=="apple-touch-icon"||v=="apple-touch-icon-precomposed"{icon=true}}
  if !icon||href==""{continue}
  u,err:=base.Parse(href);if err!=nil||!sameFaviconOrigin(base,u){continue}
  u.Fragment=""
  out=append(out,u.String())
 }
 return out
}
// Only literal RFC1918/ULA addresses already present in the saved upstream
// are eligible for local discovery. No user-supplied arbitrary icon URL,
// hostname resolving to private IP, metadata endpoint or loopback is allowed.
func localFaviconURL(upstream string)(string,bool){
 u,err:=url.Parse(upstream)
 if err!=nil||u.User!=nil||(u.Scheme!="http"&&u.Scheme!="https")||u.Host==""{return "",false}
 ip,err:=netip.ParseAddr(u.Hostname());if err!=nil||ip.Zone()!=""||ip.Is4In6()||!ip.IsPrivate(){return "",false}
 if u.Port()!=""{n,e:=strconv.Atoi(u.Port());if e!=nil||n<1||n>65535{return "",false}}
 if u.Path==""||u.Path=="/"{u.Path="/favicon.ico";u.RawPath=""};u.RawQuery="";u.Fragment=""
 return u.String(),true
}
func faviconDialFor(origin *url.URL,local bool)func(context.Context,string,string)(net.Conn,error){
 if !local{return faviconDial}
 port:=origin.Port();if port==""{if origin.Scheme=="https"{port="443"}else{port="80"}}
 allowed:=net.JoinHostPort(origin.Hostname(),port)
 return func(ctx context.Context,network,addr string)(net.Conn,error){
  if addr!=allowed{return nil,fmt.Errorf("favicon upstream origin mismatch")}
  return (&net.Dialer{Timeout:2*time.Second}).DialContext(ctx,network,allowed)
 }
}
func manifestFaviconCandidates(base *url.URL,data []byte)[]string{
 var doc struct{Icons []struct{Src string `json:"src"`}}
 if json.Unmarshal(data,&doc)!=nil{return nil}
 var out []string
 for _,i:=range doc.Icons{u,e:=base.Parse(i.Src);if e!=nil||i.Src==""||!sameFaviconOrigin(base,u){continue};u.Fragment="";out=append(out,u.String());if len(out)>=4{break}}
 return out
}
func manifestFaviconURL(base *url.URL,data []byte)string{
 z:=html.NewTokenizer(strings.NewReader(string(data)))
 for{tt:=z.Next();if tt==html.ErrorToken{return ""};if tt!=html.StartTagToken&&tt!=html.SelfClosingTagToken{continue};t:=z.Token();if t.Data!="link"{continue}
  var rel,href string;for _,a:=range t.Attr{switch a.Key{case "rel":rel=a.Val;case "href":href=a.Val}}
  if !strings.EqualFold(strings.TrimSpace(rel),"manifest")||href==""{continue}
  u,e:=base.Parse(href);if e==nil&&sameFaviconOrigin(base,u){u.Fragment="";return u.String()}
 }
}
func faviconImageMIME(data []byte)string{
 switch mime:=http.DetectContentType(data);mime{case "image/png","image/jpeg","image/gif","image/webp","image/x-icon","image/vnd.microsoft.icon":return mime}
 return ""
}
func fetchFavicon(ctx context.Context, target string,local bool) faviconEntry {
 result:=faviconEntry{Expires:time.Now().Add(faviconNegativeTTL),SavedAt:time.Now()}
 origin,err:=url.Parse(target);if err!=nil{return result}
 transport:= &http.Transport{DialContext:faviconDialFor(origin,local),DisableKeepAlives:true,TLSHandshakeTimeout:2*time.Second}
 defer transport.CloseIdleConnections()
 return discoverFavicon(ctx,target,transport)
}
func discoverFavicon(ctx context.Context,target string,transport http.RoundTripper)faviconEntry{
 result:=faviconEntry{Expires:time.Now().Add(faviconNegativeTTL),SavedAt:time.Now()}
 origin,err:=url.Parse(target);if err!=nil{return result}
 client:= &http.Client{Transport:transport,Timeout:3*time.Second,CheckRedirect:func(req *http.Request,via []*http.Request)error{
  if len(via)>=3||!sameFaviconOrigin(origin,req.URL){return http.ErrUseLastResponse};return nil
 }}
 read:=func(addr string,accept string,max int)([]byte,*url.URL){
  req,err:=http.NewRequestWithContext(ctx,http.MethodGet,addr,nil);if err!=nil{return nil,nil}
  req.Header.Set("Accept",accept)
  resp,err:=client.Do(req);if err!=nil{return nil,nil}
  defer resp.Body.Close()
  if resp.StatusCode!=http.StatusOK{return nil,nil}
  data,err:=io.ReadAll(io.LimitReader(resp.Body,int64(max+1)));if err!=nil||len(data)==0||len(data)>max{return nil,nil}
  return data,resp.Request.URL
 }
 image:=func(addr string)bool{
  data,_:=read(addr,"image/png,image/x-icon,image/vnd.microsoft.icon,image/jpeg,image/gif,image/webp",faviconMax)
  if len(data)==0{return false}
  mime:=faviconImageMIME(data);if mime==""{return false}
  result.Data,result.MIME,result.Expires=data,mime,time.Now().Add(faviconTTL)
  return true
 }
 if image(target){return result}
 page:=*origin;page.RawQuery=""
 if strings.HasSuffix(strings.ToLower(page.Path),".ico")||strings.HasSuffix(strings.ToLower(page.Path),".png")||strings.HasSuffix(strings.ToLower(page.Path),".jpg"){page.Path="/";page.RawPath=""}
 data,base:=read(page.String(),"text/html",256*1024)
 if base!=nil{
  for _,candidate:=range faviconCandidates(base,data){if candidate!=target&&image(candidate){return result}}
  if manifest:=manifestFaviconURL(base,data);manifest!=""{
   raw,manifestBase:=read(manifest,"application/manifest+json,application/json",128*1024)
   if manifestBase!=nil{for _,candidate:=range manifestFaviconCandidates(manifestBase,raw){if image(candidate){return result}}}
  }
 }
 for _,path:=range []string{"/favicon.ico","/apple-touch-icon.png","/favicon.png"}{u:=*origin;u.Path=path;u.RawPath="";u.RawQuery="";if u.String()!=target&&image(u.String()){return result}}
 return result
}
// Catalog lookup sends only an allowlisted generic product slug, never a
// user's service name, upstream or domain. See docs/service-icons.md.
func faviconCatalog(name string)string{
 switch strings.ToLower(strings.TrimSpace(name)){
 case "ikuai","爱快":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/ikuai.png"
 case "fnos","飞牛","飞牛 nas","飞牛nas":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/fnos.png"
 case "飞牛影视","fnos media","fnos-media":return "https://raw.githubusercontent.com/selfhst/icons/main/png/fnos-media.png"
 case "vaultwarden":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/vaultwarden.png"
 case "jellyfin":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/jellyfin.png"
 case "immich":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/immich.png"
 case "plex":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/plex.png"
 case "emby":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/emby.png"
 case "home assistant","home-assistant":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/home-assistant.png"
 case "nextcloud":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/nextcloud.png"
 case "portainer":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/portainer.png"
 case "qbittorrent","qb":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/qbittorrent.png"
 case "syncthing":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/syncthing.png"
 case "navidrome":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/navidrome.png"
 case "adguard home","adguard-home":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/adguard-home.png"
 case "audiobookshelf":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/audiobookshelf.png"
 case "gitea":return "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/png/gitea.png"
 default:return ""
 }
}
func (h *ProxyHandler) Favicon(w http.ResponseWriter,r *http.Request) {
 id,err:=parseID(r.PathValue("id"))
 if err!=nil {http.NotFound(w,r);return}
 rule,err:=h.svc.Get(r.Context(),id)
 if err!=nil{http.NotFound(w,r);return}
 custom,err:=h.svc.CustomFavicon(r.Context(),id)
 if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取自定义图标失败");return}
 if len(custom)>0{writeFaviconImage(w,r,faviconEntry{Data:custom,MIME:"image/png"});return}
 if !rule.Enabled {w.Header().Set("Cache-Control","private, max-age=300");http.NotFound(w,r);return}
 domain,port:=rule.Domain,rule.ListenPort
 if len(rule.Hosts)>0 {domain=rule.Hosts[0].Hostname;if rule.Hosts[0].ListenPort!=nil {port=*rule.Hosts[0].ListenPort}}
 target,_:=faviconURL(domain,port,rule.HTTPSEnabled)
 local,_:=localFaviconURL(rule.Upstream)
 catalog:=faviconCatalog(rule.Name)
 if target==""&&local==""&&catalog==""{w.Header().Set("Cache-Control","private, max-age=21600");http.NotFound(w,r);return}
 key:=strings.Join([]string{"favicon-v2",local,target,catalog},"\n")
 entry,ok:=cachedFavicon(r.Context(),filepath.Join(h.cfg.DataDir,"cache","service-icons"),key,func(ctx context.Context)faviconEntry{
  for _,candidate:=range []struct{url string;local bool}{{local,true},{target,false},{catalog,false}}{
   if candidate.url==""||ctx.Err()!=nil{continue}
   budget:=5*time.Second;if candidate.url==catalog{budget=3*time.Second}
   sub,cancel:=context.WithTimeout(ctx,budget);result:=fetchFavicon(sub,candidate.url,candidate.local);cancel()
   if len(result.Data)>0{return result}
  }
  return faviconEntry{Expires:time.Now().Add(faviconNegativeTTL),SavedAt:time.Now()}
 })
 if !ok {w.Header().Set("Retry-After","2");w.Header().Set("Cache-Control","no-store");w.WriteHeader(http.StatusServiceUnavailable);return}
 if len(entry.Data)==0 {w.Header().Set("Cache-Control","private, max-age=21600");http.NotFound(w,r);return}
 writeFaviconImage(w,r,entry)
}
func writeFaviconImage(w http.ResponseWriter,r *http.Request,entry faviconEntry){
 w.Header().Set("Content-Type",entry.MIME)
 w.Header().Set("X-Content-Type-Options","nosniff")
 w.Header().Set("Cache-Control","private, max-age=86400")
 digest:=sha256.Sum256(entry.Data);etag:="\""+hex.EncodeToString(digest[:])+"\""
 w.Header().Set("ETag",etag)
 if r.Header.Get("If-None-Match")==etag{w.WriteHeader(http.StatusNotModified);return}
 _,_=w.Write(entry.Data)
}

func faviconDiskPath(dir,key string)string{
 sum:=sha256.Sum256([]byte(key));return filepath.Join(dir,hex.EncodeToString(sum[:])+".json")
}
func readFaviconDisk(dir,key string)faviconEntry{
 file,err:=os.Open(faviconDiskPath(dir,key));if err!=nil{return faviconEntry{}};defer file.Close()
 var entry faviconEntry
 if json.NewDecoder(io.LimitReader(file,2*faviconMax)).Decode(&entry)!=nil||len(entry.Data)>faviconMax||entry.SavedAt.IsZero()||time.Since(entry.SavedAt)>30*24*time.Hour{return faviconEntry{}}
 if len(entry.Data)>0&&(entry.MIME==""||faviconImageMIME(entry.Data)!=entry.MIME){return faviconEntry{}}
 return entry
}
var faviconDiskMu sync.Mutex
func writeFaviconDisk(dir,key string,entry faviconEntry){
 faviconDiskMu.Lock();defer faviconDiskMu.Unlock()
 if os.MkdirAll(dir,0700)!=nil{return}
 file,err:=os.CreateTemp(dir,".icon-");if err!=nil{return}
 name:=file.Name();defer os.Remove(name)
 err=json.NewEncoder(file).Encode(entry);closeErr:=file.Close()
 if err!=nil||closeErr!=nil||os.Rename(name,faviconDiskPath(dir,key))!=nil{return}
 files,err:=os.ReadDir(dir);if err!=nil{return}
 type item struct{name string;at time.Time};var items []item
 for _,f:=range files{if f.IsDir()||!strings.HasSuffix(f.Name(),".json")||len(f.Name())!=69{continue};if _,e:=hex.DecodeString(strings.TrimSuffix(f.Name(),".json"));e!=nil{continue};info,e:=f.Info();if e!=nil{continue};if time.Since(info.ModTime())>30*24*time.Hour{_ = os.Remove(filepath.Join(dir,f.Name()));continue};items=append(items,item{f.Name(),info.ModTime()})}
 sort.Slice(items,func(i,j int)bool{return items[i].at.Before(items[j].at)})
 for len(items)>faviconDiskLimit{_ = os.Remove(filepath.Join(dir,items[0].name));items=items[1:]}
}

// Identical requests share a bounded fetch, including callers with different
// browser deadlines. Successful and negative results survive process restarts.
func cachedFavicon(ctx context.Context,dir,key string,fetch func(context.Context)faviconEntry)(faviconEntry,bool){
 cacheKey:=dir+"\n"+key
 faviconCache.Lock()
 entry,exists:=faviconCache.entries[cacheKey]
 if exists&&time.Now().Before(entry.Expires){faviconCache.Unlock();return entry,true}
 flight:=faviconCache.inflight[cacheKey]
 if flight==nil{
  if len(faviconCache.inflight)>=64{faviconCache.Unlock();return faviconEntry{},false}
  flight=&faviconFlight{done:make(chan struct{})};faviconCache.inflight[cacheKey]=flight
  go func(stale faviconEntry,f *faviconFlight){
   defer func(){faviconCache.Lock();delete(faviconCache.inflight,cacheKey);close(f.done);faviconCache.Unlock()}()
   disk:=readFaviconDisk(dir,key)
   if disk.SavedAt.After(stale.SavedAt){stale=disk}
   result:=stale
   if !time.Now().Before(stale.Expires){
    fetchCtx,cancel:=context.WithTimeout(context.Background(),16*time.Second);defer cancel()
    select{case faviconSlots<-struct{}{}:
     result=fetch(fetchCtx);<-faviconSlots
     if len(result.Data)==0&&len(stale.Data)>0&&time.Since(stale.SavedAt)<30*24*time.Hour{result=stale;result.Expires=time.Now().Add(time.Hour)}
     writeFaviconDisk(dir,key,result)
    case <-fetchCtx.Done():return}
   }
   faviconCache.Lock()
   // Waiters retain their immutable result even if another service evicts
   // the cache entry before their goroutine wakes up.
   f.entry=result
   if len(faviconCache.entries)>=128{
    for k,v:=range faviconCache.entries{if time.Now().After(v.Expires){delete(faviconCache.entries,k)}}
    if len(faviconCache.entries)>=128{var oldest string;var expiry time.Time;for k,v:=range faviconCache.entries{if oldest==""||v.Expires.Before(expiry){oldest=k;expiry=v.Expires}};delete(faviconCache.entries,oldest)}
   }
   faviconCache.entries[cacheKey]=result;faviconCache.Unlock()
  }(entry,flight)
 }
 faviconCache.Unlock()
 select{case <-flight.done:return flight.entry,time.Now().Before(flight.entry.Expires)
 case <-ctx.Done():return faviconEntry{},false}
}
