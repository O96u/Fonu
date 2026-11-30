package logstore

import (
 "fmt"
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
 return fmt.Sprintf("%s %s %d %s %s %d %.6f %s %s %d %d%s \"%s\"",e.Time,e.Domain,e.ServerPort,e.Method,e.Path,e.Status,e.ResponseTime,e.ClientIP,e.Upstream,e.RequestLength,e.BytesSent,suffix,e.UserAgent)
}
