package iplocate

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "os"
 "path/filepath"
 "strings"

 ipservice "github.com/lionsoul2014/ip2region/binding/golang/service"
 "github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

const (
 FormatOpen="open"
 FormatStandard="standard"
 FormatFull="full"
 FormatCompact="compact"
 MaxImportBytes int64=512*1024*1024
)
type databaseSelection struct {File string `json:"file"`;Format string `json:"format"`}
func validFormat(f string)bool{return f==FormatOpen||f==FormatStandard||f==FormatFull||f==FormatCompact}
func districtFormat(f string)bool{return f==FormatStandard||f==FormatFull}
func(s *Service) selectionPath(v6 bool)string{return s.dbPath(v6)+".selection.json"}
func(s *Service) readSelection(v6 bool)(*databaseSelection,error){
 b,err:=os.ReadFile(s.selectionPath(v6));if errors.Is(err,os.ErrNotExist){return nil,nil};if err!=nil{return nil,err}
 var v databaseSelection
 if json.Unmarshal(b,&v)!=nil||!validFormat(v.Format)||filepath.Base(v.File)!=v.File||!strings.HasPrefix(v.File,customPrefix(v6))||!strings.HasSuffix(v.File,".xdb"){return nil,fmt.Errorf("自定义数据库配置无效")}
 return &v,nil
}
func customPrefix(v6 bool)string{if v6{return "custom-v6-"};return "custom-v4-"}
func(s *Service) familyInfo(v6,ready bool)DatabaseInfo{
 path:=s.dbPath(v6);selection,err:=s.readSelection(v6)
 format,source:=FormatOpen,"official"
 if err!=nil{return DatabaseInfo{Source:"custom",SelectionError:err.Error()}}
 if selection!=nil{path=filepath.Join(filepath.Dir(path),selection.File);format,source=selection.Format,"custom"}
 info:=databaseInfo(path,ready);info.Source=source;info.Format=format;info.Province=ready;info.City=ready;info.District=ready&&districtFormat(format);info.ISP=ready;return info
}
func safeSearch(db *ipservice.Ip2Region,ip string)(raw string,err error){
 defer func(){if recover()!=nil{raw="";err=fmt.Errorf("XDB 查询失败")}}()
 return db.Search(ip)
}
func regionFromFormat(raw,format string)Region{
 if format==""||format==FormatOpen{return regionFromRaw(raw)}
 parts:=strings.Split(strings.TrimSpace(raw),"|")
 offset:=0;if format==FormatFull{offset=1}
 required:=4;if districtFormat(format){required=5}
 if len(parts)<offset+required{return Region{}}
 country:=translateCountry(trimField(parts[offset]))
 if country==""||country=="Reserved"{return Region{}}
 province,city:=trimField(parts[offset+1]),trimField(parts[offset+2])
 district:="";ispIndex:=offset+3
 if districtFormat(format){district=trimField(parts[offset+3]);ispIndex++;if isCountryCode(trimField(parts[ispIndex])){return Region{}}}
 isp:=trimField(parts[ispIndex]);label:=formatForeignLabel(country,province,city,isp)
 if country=="中国"{label=chinaLabel(province,city,district);province=normalizeProvinceKey(province)}
 return Region{Country:country,Province:province,City:city,District:district,ISP:isp,Label:label}
}
func verifyImport(path string,v6 bool)error{
 if err:=xdb.VerifyFromFile(path);err!=nil{return err}
 h,err:=xdb.LoadHeaderFromFile(path);if err!=nil{return err}
 ver,err:=xdb.VersionFromHeader(h);if err!=nil{return err}
 want:=xdb.IPv4;if v6{want=xdb.IPv6};if ver.Id!=want.Id{return fmt.Errorf("XDB 地址类型不匹配")}
 return nil
}
func(s *Service) ImportDatabase(ctx context.Context,v6 bool,format,sample string,body io.Reader)(retErr error){
 defer func(){s.RecordGeoUpdate("xdb",geoFamily(v6),"import",retErr==nil)}()
 if !validFormat(format){return fmt.Errorf("请选择数据库字段格式")}
 ip:=net.ParseIP(strings.TrimSpace(sample));if ip==nil||(ip.To4()==nil)!=v6||!IsPublicIP(ip.String()){return fmt.Errorf("请输入匹配地址类型的公网测试 IP")}
 if !s.ensureMu.TryLock(){return fmt.Errorf("数据库正在初始化或更新")}
 defer s.ensureMu.Unlock();s.dbUpdating.Store(true);defer s.dbUpdating.Store(false)
 dir:=filepath.Dir(s.dbPath(v6));if err:=os.MkdirAll(dir,0755);err!=nil{return err}
 old,err:=s.readSelection(v6);if err!=nil{return err}
 f,err:=os.CreateTemp(dir,customPrefix(v6)+"*.xdb");if err!=nil{return err}
 path:=f.Name();keep:=false;defer func(){if !keep{os.Remove(path)}}()
 n,copyErr:=io.Copy(f,io.LimitReader(body,MaxImportBytes+1));closeErr:=f.Close()
 if copyErr!=nil{return copyErr};if closeErr!=nil{return closeErr}
 if n<1024*1024||n>MaxImportBytes{return fmt.Errorf("XDB 文件大小无效")}
 if err=ctx.Err();err!=nil{return err}
 if err=verifyImport(path,v6);err!=nil{return fmt.Errorf("XDB 校验失败: %w",err)}
 next,err:=openDatabase(path,v6);if err!=nil{return err}
 handedOff:=false;defer func(){if !handedOff{next.Close()}}()
 raw,err:=safeSearch(next,ip.String());if err!=nil{return err}
 sampleRegion:=regionFromFormat(raw,format)
 if sampleRegion.Country!="中国"||sampleRegion.Province==""{return fmt.Errorf("测试 IP 未返回有效中国大陆省份，请检查数据库格式和测试 IP")}
 if districtFormat(format)&&(sampleRegion.District==""||isCNISPName(sampleRegion.District)||!containsHan(sampleRegion.District)){return fmt.Errorf("测试 IP 未返回有效区县，请选择具有已知区县归属的公网 IP 或检查字段格式")}
 if err=ctx.Err();err!=nil{return err}
 selection:=databaseSelection{File:filepath.Base(path),Format:format}
 b,_:=json.Marshal(selection)
 manifest,err:=os.CreateTemp(dir,".xdb-selection-*");if err!=nil{return err}
 tmp:=manifest.Name();defer os.Remove(tmp)
 _,err=manifest.Write(b);if err==nil{err=manifest.Sync()};cerr:=manifest.Close();if err!=nil{return err};if cerr!=nil{return cerr}
 handedOff=true
 if err=s.publishDatabase(ctx,next,PolicySource{Path:path,Format:format,V6:v6},path,func()error{return os.Rename(tmp,s.selectionPath(v6))});err!=nil{return err}
 keep=true
 if old!=nil&&old.File!=selection.File{_ = os.Remove(filepath.Join(dir,old.File))}
 return nil
}
func(s *Service) RestoreOfficial(ctx context.Context,v6 bool)(retErr error){
 defer func(){s.RecordGeoUpdate("xdb",geoFamily(v6),"restore",retErr==nil)}()
 if !s.ensureMu.TryLock(){return fmt.Errorf("数据库正在初始化或更新")}
 defer s.ensureMu.Unlock();s.dbUpdating.Store(true);defer s.dbUpdating.Store(false)
 old,err:=s.readSelection(v6);if err!=nil{return err};if old==nil{return nil}
 path:=s.dbPath(v6)
 next,err:=openDatabase(path,v6)
 if err!=nil{
  endpoint:=xdbBaseURL+filepath.Base(path)
  if err=s.download(ctx,endpoint,path,v6);err!=nil{return fmt.Errorf("恢复开源库失败，保留自定义库: %w",err)}
  next,err=openDatabase(path,v6);if err!=nil{return err}
 }
 if err=ctx.Err();err!=nil{next.Close();return err}
 if err=s.publishDatabase(ctx,next,PolicySource{Path:path,Format:FormatOpen,V6:v6},path,func()error{return os.Remove(s.selectionPath(v6))});err!=nil{return err}
 _ = os.Remove(filepath.Join(filepath.Dir(path),old.File));return nil
}
