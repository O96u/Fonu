//go:build windows

package processutil

import "golang.org/x/sys/windows"

func IsPIDAlive(pid int)bool{
 if pid<=0{return false}
 handle,err:=windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION,false,uint32(pid));if err!=nil{return false};defer windows.CloseHandle(handle)
 var code uint32
 return windows.GetExitCodeProcess(handle,&code)==nil&&code==259
}
