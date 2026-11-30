package iplocate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/settings"
	ipservice "github.com/lionsoul2014/ip2region/binding/golang/service"
	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

const xdbBaseURL = "https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/"
const maxXDBBytes = 256 * 1024 * 1024

type Service struct {
	cfg config.Config
	client *http.Client
	settings *settings.Store

	mu sync.RWMutex
	v4, v6 *ipservice.Ip2Region
	ensureMu sync.Mutex
	ensureTry sync.Once

	remoteMu sync.Mutex
	remoteOptions RemoteOptions
	optionsUntil time.Time
	remoteCache map[string]remoteCacheEntry
	remotePending map[string]struct{}
}

func New(cfg config.Config) *Service {
	return &Service{cfg:cfg, client:&http.Client{Timeout:5*time.Minute}}
}

func (s *Service) SetSettings(store *settings.Store) { s.settings = store }

func (s *Service) DBPath() string { return s.dbPath(false) }
func (s *Service) dbPath(v6 bool) string {
	name := "ip2region_v4.xdb"
	if v6 { name = "ip2region_v6.xdb" }
	return filepath.Join(s.cfg.DataDir,"geo",name)
}

// Ensure initializes each family independently so a failed download never disables the other.
func (s *Service) Ensure(ctx context.Context) error {
	s.ensureMu.Lock()
	defer s.ensureMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.DBPath()),0755); err != nil { return err }
	errs := make(chan error,2)
	for _, v6 := range []bool{false,true} {
		go func(v6 bool) { errs <- s.ensureFamily(ctx,v6) }(v6)
	}
	return errors.Join(<-errs,<-errs)
}

func (s *Service) ensureFamily(ctx context.Context,v6 bool) error {
	s.mu.RLock()
	ready := s.v4 != nil
	if v6 { ready = s.v6 != nil }
	s.mu.RUnlock()
	if ready { return nil }
	path := s.dbPath(v6)
	open := func(path string) (*ipservice.Ip2Region,error) {
		if v6 {
			cfg,err := ipservice.NewV6Config(ipservice.VIndexCache,path,4)
			if err != nil { return nil,err }
			return ipservice.NewIp2Region(nil,cfg)
		}
		cfg,err := ipservice.NewV4Config(ipservice.VIndexCache,path,4)
		if err != nil { return nil,err }
		return ipservice.NewIp2Region(cfg,nil)
	}
	db,err := open(path)
	if err != nil {
		url := xdbBaseURL+filepath.Base(path)
		for _, source := range []string{url,"https://ghfast.top/"+url} {
			if ctx.Err()!=nil { return ctx.Err() }
			if err = s.download(ctx,source,path,v6); err != nil { continue }
			db,err = open(path)
			if err == nil { break }
		}
	}
	if err != nil { return fmt.Errorf("%s: %w",filepath.Base(path),err) }
	s.mu.Lock()
	if v6 { s.v6=db } else { s.v4=db }
	s.mu.Unlock()
	return nil
}

func (s *Service) download(ctx context.Context,url,dest string,v6 bool) error {
	req,err := http.NewRequestWithContext(ctx,http.MethodGet,url,nil)
	if err!=nil {return err}
	resp,err := s.client.Do(req)
	if err!=nil {return err}
	defer resp.Body.Close()
	if resp.StatusCode!=http.StatusOK {return fmt.Errorf("database download HTTP %d",resp.StatusCode)}
	f,err:=os.CreateTemp(filepath.Dir(dest),".xdb-*")
	if err!=nil{return err}
	tmp:=f.Name()
	defer os.Remove(tmp)
	n,err:=io.Copy(f,io.LimitReader(resp.Body,maxXDBBytes+1))
	closeErr:=f.Close()
	if err!=nil{return err};if closeErr!=nil{return closeErr}
	if n<1024*1024||n>maxXDBBytes{return fmt.Errorf("invalid database size: %d",n)}
	if err:=xdb.VerifyFromFile(tmp);err!=nil{return err}
	h,err:=xdb.LoadHeaderFromFile(tmp);if err!=nil{return err}
	ver,err:=xdb.VersionFromHeader(h);if err!=nil{return err}
	want:=xdb.IPv4;if v6{want=xdb.IPv6}
	if ver.Id!=want.Id{return fmt.Errorf("wrong database address family")}
	return os.Rename(tmp,dest)
}

func (s *Service) Ready() bool {
	s.mu.RLock();defer s.mu.RUnlock()
	return s.v4!=nil||s.v6!=nil
}
func (s *Service) kickEnsure() {
	s.ensureTry.Do(func(){go func(){
		ctx,cancel:=context.WithTimeout(context.Background(),6*time.Minute);defer cancel()
		_ = s.Ensure(ctx)
	}()})
}
func (s *Service) lookupRaw(ip string) string {
	parsed:=net.ParseIP(ip);if parsed==nil{return ""}
	s.mu.RLock()
	db:=s.v4;if parsed.To4()==nil{db=s.v6}
	if db==nil{s.mu.RUnlock();s.kickEnsure();return ""}
	raw,err:=db.Search(parsed.String())
	s.mu.RUnlock()
	if err!=nil{return ""}
	return strings.TrimSpace(raw)
}
func (s *Service) Lookup(ip string) string { return s.ParseRegion(ip).Label }
func (s *Service) LookupCached(ip string,cache map[string]string) string {
	ip=strings.TrimSpace(ip)
	if v,ok:=cache[ip];ok{return v}
	v:=s.Lookup(ip);cache[ip]=v;return v
}
