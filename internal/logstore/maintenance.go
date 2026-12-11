package logstore

import(
 "bufio"
 "compress/gzip"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"
)

var frpTimePrefix=regexp.MustCompile(`^(\d{4}[-/]\d{2}[-/]\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?)`)

// RecordTime uses the actual record, never file modification time or a
// synthesized timestamp for malformed records. Unknown lines are preserved.
func RecordTime(source,line string)(time.Time,bool){
 switch source{
 case "system":
  var v struct{Time string `json:"time"`}
  if json.Unmarshal([]byte(line),&v)!=nil{return time.Time{},false}
  return ParseAccessTime(v.Time)
 case "access":
  e,ok:=ParseAccess(line);if !ok{return time.Time{},false};return ParseAccessTime(e.Time)
 case "frp":
  m:=frpTimePrefix.FindStringSubmatch(line);if len(m)!=2{return time.Time{},false}
  t,err:=time.ParseInLocation("2006-01-02 15:04:05",strings.ReplaceAll(m[1],"/","-"),time.Local)
  return t,err==nil
 }
 return time.Time{},false
}

func RetainedLine(source,line string,cutoff time.Time)bool{
 if cutoff.IsZero(){return true}
 at,ok:=RecordTime(source,line);return !ok||!at.Before(cutoff)
}

// MaintainHistory touches only known regular files. Active file maintenance
// requires exclusive ownership by the caller. Never copy-truncate a live log.
func MaintainHistory(ctx context.Context,path,source string,cutoff time.Time,includeActive,clearAll bool)error{
 historyFileMu.Lock();defer historyFileMu.Unlock()
 files,err:=HistoryFiles(path);if err!=nil{return err}
 var result error
 for _,name:=range files{
  if err:=ctx.Err();err!=nil{return errors.Join(result,err)}
  if name==path&&!includeActive{continue}
  if clearAll{
   if err:=os.Remove(name);err!=nil&&!os.IsNotExist(err){result=errors.Join(result,err)}
   continue
  }
  if err:=compactHistoryFile(ctx,name,source,cutoff);err!=nil&&!os.IsNotExist(err){result=errors.Join(result,err)}
 }
 return result
}

func compactHistoryFile(ctx context.Context,name,source string,cutoff time.Time)error{
 info,err:=os.Lstat(name);if err!=nil{return err}
 if !info.Mode().IsRegular(){return fmt.Errorf("unsafe log file")}
 f,err:=os.Open(name);if err!=nil{return err};defer f.Close()
 actual,err:=f.Stat();if err!=nil||!os.SameFile(info,actual){return fmt.Errorf("log file changed")}
 compressed:=strings.HasSuffix(name,".gz")
 scanLines:=func(visit func(string)error)error{
  if _,err:=f.Seek(0,io.SeekStart);err!=nil{return err}
  var reader io.Reader=f
  if compressed{gz,e:=gzip.NewReader(f);if e!=nil{return e};defer gz.Close();reader=gz}
  scan:=bufio.NewScanner(reader);scan.Buffer(make([]byte,64*1024),historyLineLimit)
  var total int64
  for scan.Scan(){
   if err:=ctx.Err();err!=nil{return err}
   line:=scan.Text();total+=int64(len(line)+1)
   if compressed&&total>historyArchiveLimit{return fmt.Errorf("log archive exceeds size limit")}
   if err:=visit(line);err!=nil{return err}
  }
  return scan.Err()
 }
 expired:=false
 if err=scanLines(func(line string)error{if !RetainedLine(source,line,cutoff){expired=true};return nil});err!=nil{return err}
 if !expired{return nil}
 tmp,err:=os.CreateTemp(filepath.Dir(name),".fonu-log-maintenance-*");if err!=nil{return err}
 defer os.Remove(tmp.Name());defer tmp.Close()
 if err=tmp.Chmod(info.Mode().Perm());err!=nil{return err}
 var output io.Writer=tmp
 var gzipOut *gzip.Writer
 if compressed{gzipOut=gzip.NewWriter(tmp);output=gzipOut}
 buf:=bufio.NewWriterSize(output,64*1024)
 kept:=false
 if err=scanLines(func(line string)error{
  if !RetainedLine(source,line,cutoff){return nil}
  kept=true
  _,e:=buf.WriteString(line+"\n");return e
 });err!=nil{return err}
 if err=buf.Flush();err!=nil{return err}
 if gzipOut!=nil{if err=gzipOut.Close();err!=nil{return err}}
 if err=tmp.Sync();err!=nil{return err}
 if err=tmp.Close();err!=nil{return err}
 if err=f.Close();err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 current,err:=os.Lstat(name);if err!=nil{return err}
 if !os.SameFile(info,current)||current.Size()!=info.Size()||!current.ModTime().Equal(info.ModTime()){return fmt.Errorf("log changed during maintenance")}
 if !kept{return os.Remove(name)}
 if err=os.Chtimes(tmp.Name(),info.ModTime(),info.ModTime());err!=nil{return err}
 return os.Rename(tmp.Name(),name)
}
