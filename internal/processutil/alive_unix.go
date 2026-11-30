//go:build !windows

package processutil

import ("os";"syscall")

func IsPIDAlive(pid int)bool{
 if pid<=0{return false}
 proc,err:=os.FindProcess(pid);return err==nil&&proc.Signal(syscall.Signal(0))==nil
}
