package processutil

import ("fmt";"os";"strconv";"strings")

func ReadPID(path string)(int,error){
 b,err:=os.ReadFile(path);if err!=nil{return 0,err}
 pid,err:=strconv.Atoi(strings.TrimSpace(string(b)));if err!=nil||pid<=0{return 0,fmt.Errorf("invalid pid file")}
 return pid,nil
}
