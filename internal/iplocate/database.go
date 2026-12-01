package iplocate

import (
 "context"
 "fmt"
 "os"
 "path/filepath"
 "time"

 ipservice "github.com/lionsoul2014/ip2region/binding/golang/service"
)

type DatabaseInfo struct {
 Ready bool `json:"ready"`
 Source string `json:"source"`
 Format string `json:"format"`
 Province bool `json:"province"`
 City bool `json:"city"`
 District bool `json:"district"`
 ISP bool `json:"isp"`
 SelectionError string `json:"selection_error,omitempty"`
 Size int64 `json:"size"`
 UpdatedAt string `json:"updated_at,omitempty"`
}
type DatabaseStatus struct {
 IPv4 DatabaseInfo `json:"ipv4"`
 IPv6 DatabaseInfo `json:"ipv6"`
 Updating bool `json:"updating"`
}
type RefreshResult struct {
 IPv4Error string `json:"ipv4_error,omitempty"`
 IPv6Error string `json:"ipv6_error,omitempty"`
 Status DatabaseStatus `json:"status"`
}

func databaseInfo(path string,ready bool) DatabaseInfo{
 info:=DatabaseInfo{Ready:ready}
 if f,err:=os.Stat(path);err==nil{
  info.Size=f.Size()
  info.UpdatedAt=f.ModTime().UTC().Format(time.RFC3339)
 }
 return info
}
func(s *Service) DatabaseStatus()DatabaseStatus{
 if data:=s.RemoteDataset();data!=nil&&!data.IsGenerated(){return data.DatabaseStatus(s.dbUpdating.Load())}
 if err:=s.RemoteDatasetError();err!=""{return DatabaseStatus{IPv4:DatabaseInfo{Source:"remote",SelectionError:err},IPv6:DatabaseInfo{Source:"remote",SelectionError:err}}}
 return s.XDBStatus()
}
func(s *Service) XDBStatus()DatabaseStatus{
 s.mu.RLock();defer s.mu.RUnlock()
 return DatabaseStatus{IPv4:s.familyInfo(false,s.v4!=nil),IPv6:s.familyInfo(true,s.v6!=nil),Updating:s.dbUpdating.Load()}
}
func(s *Service) installDatabase(next *ipservice.Ip2Region,path string,v6 bool){s.installDatabaseFormat(next,path,v6,FormatOpen)}
func(s *Service) installDatabaseFormat(next *ipservice.Ip2Region,path string,v6 bool,format string){
 revision:=""
 if info,err:=os.Stat(path);err==nil{revision=fmt.Sprintf("%s-%s-%d-%d",filepath.Base(path),format,info.ModTime().UnixNano(),info.Size())}
 s.mu.Lock()
 old:=s.v4
 if v6{old=s.v6;s.v6=next;s.v6Revision=revision;s.v6Format=format;s.v6Path=path}else{s.v4=next;s.v4Revision=revision;s.v4Format=format;s.v4Path=path}
 s.mu.Unlock()
 if old!=nil{old.Close()}
}
func(s *Service) localRevision()string{
 s.mu.RLock();defer s.mu.RUnlock()
 return s.v4Revision+":"+s.v6Revision
}

// RefreshDatabase validates and opens each new database before replacing the
// corresponding live file. Failed refreshes leave the current database intact.
func(s *Service) RefreshDatabase(ctx context.Context)(RefreshResult,error){
 if !s.ensureMu.TryLock(){return RefreshResult{},fmt.Errorf("归属地数据库正在初始化或更新，请稍后重试")}
 defer s.ensureMu.Unlock()
 s.dbUpdating.Store(true)
 defer s.dbUpdating.Store(false)
 if err:=os.MkdirAll(filepath.Dir(s.DBPath()),0755);err!=nil{return RefreshResult{},err}
 result:=RefreshResult{}
 v4ctx,cancel4:=context.WithTimeout(ctx,90*time.Second)
 if err:=s.refreshOpenIfSelected(v4ctx,false);err!=nil{result.IPv4Error="IPv4 数据库更新失败，保留已有数据库及地域规则: "+err.Error()};cancel4()
 v6ctx,cancel6:=context.WithTimeout(ctx,90*time.Second)
 if err:=s.refreshOpenIfSelected(v6ctx,true);err!=nil{result.IPv6Error="IPv6 数据库更新失败，保留已有数据库及地域规则: "+err.Error()};cancel6()
 result.Status=s.DatabaseStatus()
 result.Status.Updating=false
 return result,nil
}
func(s *Service) refreshOpenIfSelected(ctx context.Context,v6 bool)error{selection,err:=s.readSelection(v6);if err!=nil{return err};if selection!=nil{return nil};return s.refreshFamily(ctx,v6)}
func(s *Service) refreshFamily(ctx context.Context,v6 bool)(retErr error){
 defer func(){s.RecordGeoUpdate("xdb",geoFamily(v6),"refresh",retErr==nil)}()
 dest:=s.dbPath(v6)
 dir,err:=os.MkdirTemp(filepath.Dir(dest),".geo-refresh-")
 if err!=nil{return err}
 defer os.RemoveAll(dir)
 staged:=filepath.Join(dir,filepath.Base(dest))
 endpoint:=xdbBaseURL+filepath.Base(dest)
 for _,source:=range []string{endpoint,"https://ghfast.top/"+endpoint}{
  if ctx.Err()!=nil{return ctx.Err()}
  sourceCtx,cancel:=context.WithTimeout(ctx,40*time.Second)
  err=s.download(sourceCtx,source,staged,v6)
  cancel()
  if err!=nil{continue}
  var next *ipservice.Ip2Region
  next,err=openDatabase(staged,v6)
  if err!=nil{continue}
  return s.publishDatabase(ctx,next,PolicySource{Path:staged,Format:FormatOpen,V6:v6},dest,func()error{return os.Rename(staged,dest)})
 }
 return err
}
