package logstore

import (
 "context"
 "io"
 "os"
 "path/filepath"
 "sync"
 "time"

 "gopkg.in/natefinch/lumberjack.v2"
)

// AppLogWriter owns the active system log. Closing and rewriting it while holding
// the same lock as Write prevents writes into an unlinked inode.
type AppLogWriter struct {
 mu sync.Mutex
 path string
 logger *lumberjack.Logger
 fallback io.Writer
}

func NewAppLogWriter(logsDir string) *AppLogWriter {
 w:=&AppLogWriter{path:filepath.Join(logsDir,"app.log"),fallback:os.Stdout}
 if os.MkdirAll(logsDir,0o755)!=nil{return w}
 w.logger=&lumberjack.Logger{Filename:w.path,MaxSize:20,MaxBackups:10,MaxAge:0,Compress:false}
 // Existing gzip archives remain supported. Disable asynchronous compression
 // so it cannot recreate an archive while retention or clear removes it.
 return w
}

func(w *AppLogWriter) Write(p []byte)(int,error){
 w.mu.Lock();defer w.mu.Unlock()
 if w.logger==nil{return w.fallback.Write(p)}
 return w.logger.Write(p)
}

func(w *AppLogWriter) Maintain(ctx context.Context,cutoff time.Time,clearAll bool)error{
 w.mu.Lock();defer w.mu.Unlock()
 if w.logger==nil{return os.ErrInvalid}
 if err:=w.logger.Close();err!=nil{return err}
 return MaintainHistory(ctx,w.path,"system",cutoff,true,clearAll)
}
