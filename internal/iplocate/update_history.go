package iplocate

import (
 "encoding/json"
 "io"
 "log/slog"
 "os"
 "path/filepath"
 "time"
)

const maxGeoHistory = 20

type GeoUpdateEvent struct {
 Source string `json:"source"`
 Family string `json:"family,omitempty"`
 Action string `json:"action"`
 Success bool `json:"success"`
 At string `json:"at"`
}

func geoFamily(v6 bool) string {if v6{return "IPv6"};return "IPv4"}
func(s *Service) historyPath()string{return filepath.Join(s.cfg.DataDir,"geo","update-history.json")}
func(s *Service) readGeoHistory()[]GeoUpdateEvent{
 out:=[]GeoUpdateEvent{}
 f,err:=os.Open(s.historyPath());if err!=nil{return out};defer f.Close()
 b,err:=io.ReadAll(io.LimitReader(f,65537));if err!=nil||len(b)>65536||json.Unmarshal(b,&out)!=nil||out==nil{return []GeoUpdateEvent{}}
 if len(out)>maxGeoHistory{out=out[:maxGeoHistory]}
 return out
}
func(s *Service) GeoUpdateHistory()[]GeoUpdateEvent{
 s.historyMu.Lock();defer s.historyMu.Unlock();return s.readGeoHistory()
}
// Keep history independent from the active data snapshot. History failures must
// not invalidate a successful publication. No URLs, credentials or raw errors.
func(s *Service) RecordGeoUpdate(source,family,action string,success bool){
 switch source{case "xdb","apnic","snapshot","remote","local","local_cidr","legacy-cidr":default:source="cidr"}
 s.historyMu.Lock();defer s.historyMu.Unlock()
 rows:=append([]GeoUpdateEvent{{Source:source,Family:family,Action:action,Success:success,At:time.Now().UTC().Format(time.RFC3339)}},s.readGeoHistory()...)
 if len(rows)>maxGeoHistory{rows=rows[:maxGeoHistory]}
 path:=s.historyPath()
 err:=func()error{
  if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return err}
  f,err:=os.CreateTemp(filepath.Dir(path),".geo-history-*");if err!=nil{return err};defer os.Remove(f.Name())
  err=json.NewEncoder(f).Encode(rows);if err==nil{err=f.Sync()};closeErr:=f.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
  return os.Rename(f.Name(),path)
 }()
 if err!=nil{slog.Warn("无法保存 IP 数据更新记录")}
}
