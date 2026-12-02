//go:build linux

package backup

import ("fmt";"golang.org/x/sys/unix")
func checkRestoreSpace(dir string,needed int64)error{
 var st unix.Statfs_t
 if err:=unix.Statfs(dir,&st);err!=nil{return err}
 const reserve=64*1024*1024
 if st.Bsize<=0||uint64(st.Bavail)<(uint64(needed)+reserve+uint64(st.Bsize)-1)/uint64(st.Bsize){return fmt.Errorf("磁盘剩余空间不足，无法安全恢复备份")}
 return nil
}
