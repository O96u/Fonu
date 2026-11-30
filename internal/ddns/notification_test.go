package ddns

import (
 "strings"
 "testing"
)
func TestDNSChangeNotificationUsesProviderRecord(t *testing.T){
 changes:=[]string{describeDNSChange("s.example.com","A","192.0.2.1","192.0.2.2"),describeDNSChange("media.example.com","AAAA","","2001:db8::1")}
 msg:=formatDNSChanges("example.com",changes)
 for _,want:=range []string{"已更新 2 条","s.example.com [A]: 192.0.2.1 → 192.0.2.2","media.example.com [AAAA]: （无记录） → 2001:db8::1"}{if !strings.Contains(msg,want){t.Fatalf("missing %q in %s",want,msg)}}
}
