package backup

import (
 "encoding/json"
 "io"
 "os"
 "path/filepath"
)

type backupManifest struct{
 Version int `json:"version"`
 CredentialWarnings []string `json:"credential_warnings"`
}

// Store the small report alongside local archives so list operations never
// decompress a large backup. The archive also carries its own portable report.
func writeBackupWarnings(path string,warnings []string)error{
 f,err:=os.CreateTemp(filepath.Dir(path),".backup-report-*");if err!=nil{return err}
 defer os.Remove(f.Name())
 err=json.NewEncoder(f).Encode(backupManifest{Version:1,CredentialWarnings:warnings})
 if err==nil{err=f.Sync()};closeErr:=f.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
 return os.Rename(f.Name(),path+".report.json")
}
func readBackupWarnings(path string)[]string{
 p:=path+".report.json"
 info,err:=os.Lstat(p);if err!=nil||!info.Mode().IsRegular()||info.Size()>1<<20{return nil}
 f,err:=os.Open(p);if err!=nil{return nil};defer f.Close()
 var report backupManifest
 if json.NewDecoder(io.LimitReader(f,1<<20)).Decode(&report)!=nil||report.Version!=1{return nil}
 return report.CredentialWarnings
}
func removeBackupFiles(path string)error{
 if err:=os.Remove(path);err!=nil{return err}
 if err:=os.Remove(path+".report.json");err!=nil&&!os.IsNotExist(err){return err}
 return nil
}
