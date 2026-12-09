package logstore

import (
 "fmt"
 "encoding/hex"
 "strconv"
 "strings"
 "unicode"
)

// NormalizeNativeAccess preserves the previous native log's bounds and
// strips control characters, with no query string, header or body capture.
func NormalizeNativeAccess(e AccessEntry)AccessEntry{
 e.Domain=accessToken(e.Domain)
 e.Method=accessToken(e.Method)
 e.Path=accessToken(e.Path)
 e.ClientIP=accessToken(e.ClientIP)
 e.Upstream=accessToken(e.Upstream)
 e.UserAgent=strings.Map(func(r rune)rune{if unicode.IsControl(r)||r=='"'{return '_'};return r},e.UserAgent)
 if len(e.UserAgent)>512{e.UserAgent=e.UserAgent[:512]}
 e.UserAgent=strings.ToValidUTF8(e.UserAgent,"_")
 if !ValidPolicyReason(e.PolicyReason)||e.Status!=403{e.PolicyReason=""}
 if !validGatewayDiagnostic(e.Gateway,e.Status){e.Gateway=nil}
 return e
}
func accessToken(s string)string{
 s=strings.Map(func(r rune)rune{if unicode.IsSpace(r)||unicode.IsControl(r)||r=='"'{return '_'};return r},s)
 if len(s)>4096{s=s[:4096]}
 s=strings.ToValidUTF8(s,"_")
 if s==""{return "-"};return s
}
// FormatAccess uses the existing wire format for the live log UI.
func FormatAccess(e AccessEntry)string{
 suffix:="";if ValidPolicyReason(e.PolicyReason){suffix=" policy="+e.PolicyReason}
 if d:=e.Gateway;validGatewayDiagnostic(d,e.Status){suffix+=fmt.Sprintf(" diag=%s,%s,%d,%d,%s",d.Failure,d.Resource,d.QueueMicros,d.InspectionMicros,d.RequestID)}
 return fmt.Sprintf("%s %s %d %s %s %d %.6f %s %s %d %d%s \"%s\"",e.Time,e.Domain,e.ServerPort,e.Method,e.Path,e.Status,e.ResponseTime,e.ClientIP,e.Upstream,e.RequestLength,e.BytesSent,suffix,e.UserAgent)
}

func validGatewayDiagnostic(d *GatewayDiagnostic,status int)bool{
 if d==nil||d.QueueMicros<0||d.InspectionMicros<0{return false}
 if d.RequestID!=""{if len(d.RequestID)!=32{return false};if _,err:=hex.DecodeString(d.RequestID);err!=nil{return false}}
 switch d.Resource{case "","service","engine","global","response","memory","response_memory":default:return false}
 switch d.Failure{
 case "":return d.Resource==""&&d.QueueMicros>0
 case "waf_capacity","waf_queue_full","waf_queue_timeout":return status==503
 case "waf_inspection_error","upstream_503":return status==503&&d.Resource==""
 case "waf_inspection_timeout":return status==408&&d.Resource==""
 case "waf_response_inspection_error":return (status==502||status==504||status==499)&&d.Resource==""
 }
 return false
}
func parseGatewayDiagnostic(raw string)*GatewayDiagnostic{
 fields:=strings.Split(raw,",");if len(fields)!=5{return nil}
 queue,err:=strconv.ParseInt(fields[2],10,64);if err!=nil{return nil}
 inspect,err:=strconv.ParseInt(fields[3],10,64);if err!=nil{return nil}
 return &GatewayDiagnostic{Failure:fields[0],Resource:fields[1],QueueMicros:queue,InspectionMicros:inspect,RequestID:fields[4]}
}
