package secret

import (
 "context"
 "strings"
 "github.com/fonu/fonu/internal/credentialstore"
)

type CredentialState string
const (
 CredentialMissing CredentialState="missing"
 CredentialValid CredentialState="valid"
 CredentialInvalid CredentialState="invalid"
)

func State(box *Box, value string)CredentialState{
 if value==""{return CredentialMissing}
 if box==nil{return CredentialInvalid}
 if _,err:=box.Decrypt(value);err!=nil{return CredentialInvalid}
 return CredentialValid
}

type CredentialStatus struct{
 Module string `json:"module"`
 Label string `json:"label"`
 State CredentialState `json:"state"`
}
type CredentialReport struct{
 Items []CredentialStatus `json:"items"`
 Valid int `json:"valid"`
 Invalid int `json:"invalid"`
}
func moduleFor(label string)string{
 switch{
 case strings.HasPrefix(label,"DDNS "):return "ddns"
 case strings.HasPrefix(label,"DNSHE "):return "dnshe"
 case strings.HasPrefix(label,"FRP "):return "frp"
 case strings.HasPrefix(label,"证书部署 ")||strings.HasPrefix(label,"SSH 主机 "):return "certificate"
 default:return "notify"
 }
}
func Inspect(ctx context.Context,conn credentialstore.Querier,box *Box)(CredentialReport,error){
 report:=CredentialReport{Items:[]CredentialStatus{}}
 entries,err:=credentialstore.Scan(ctx,conn);if err!=nil{return report,err}
 for _,entry:=range entries{
  if err:=ctx.Err();err!=nil{return report,err}
  state:=State(box,entry.Value)
  report.Items=append(report.Items,CredentialStatus{Module:moduleFor(entry.Label),Label:entry.Label,State:state})
  if state==CredentialValid{report.Valid++}else if state==CredentialInvalid{report.Invalid++}
 }
 return report,nil
}
func(r CredentialReport) InvalidLabels()[]string{
 labels:=[]string{}
 for _,item:=range r.Items{if item.State==CredentialInvalid{labels=append(labels,item.Label)}}
 return labels
}
