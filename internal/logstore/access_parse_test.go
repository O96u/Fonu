package logstore

import "testing"

func TestParseAccessWithUserAgent(t *testing.T) {
	line := `2026-09-12T19:55:18+08:00 speedtest.example.com 6893 GET /api 200 0.010 1.2.3.4 192.168.1.1:8080 512 4096 "Mozilla/5.0 (ScannerBot)"`
	entry, ok := parseAccess(line)
	if !ok {
		t.Fatal("parse failed")
	}
	if entry.UserAgent != "Mozilla/5.0 (ScannerBot)" {
		t.Fatalf("ua=%q", entry.UserAgent)
	}
	if entry.ServerPort != 6893 {
		t.Fatalf("server_port=%d", entry.ServerPort)
	}
}

func TestParseRealNginxAccessLine(t *testing.T) {
	line := "2026-09-12T19:55:18+08:00 127.0.0.1 GET / 200 0.000 127.0.0.1 [::1]:5173"
	entry, ok := parseAccess(line)
	if !ok {
		t.Fatal("parse failed")
	}
	if entry.Status != 200 {
		t.Fatalf("status %d", entry.Status)
	}
}

func TestParseAccessWithBytes(t *testing.T) {
	line := "2026-09-12T19:55:18+08:00 speedtest.example.com 6893 GET /api 200 0.010 1.2.3.4 192.168.1.1:8080 512 4096"
	entry, ok := parseAccess(line)
	if !ok {
		t.Fatal("parse failed")
	}
	if entry.ServerPort != 6893 {
		t.Fatalf("server_port=%d", entry.ServerPort)
	}
	if entry.RequestLength != 512 || entry.BytesSent != 4096 {
		t.Fatalf("bytes upload=%d download=%d", entry.RequestLength, entry.BytesSent)
	}
}

func TestAccessEndpointFilterMatchesPort(t *testing.T) {
	line := "2026-09-12T19:55:18+08:00 speedtest.example.com 6893 GET /api 200 0.010 1.2.3.4 192.168.1.1:8080"
	other := "2026-09-12T19:55:19+08:00 speedtest.example.com 8443 GET / 404 0.010 1.2.3.4 192.168.1.2:8080"
	filter := AccessEndpointFilter([]AccessEndpoint{{Host: "speedtest.example.com", Port: 6893}})
	if filter == nil || !filter(line) || filter(other) {
		t.Fatal("endpoint filter mismatch")
	}
}

func TestAccessHostFilter(t *testing.T) {
	line := "2026-09-12T19:55:18+08:00 speedtest.example.com GET /api 200 0.010 1.2.3.4 192.168.1.1:8080"
	other := "2026-09-12T19:55:19+08:00 other.example.com GET / 404 0.010 1.2.3.4 192.168.1.2:8080"
	filter := AccessHostFilter([]string{"speedtest.example.com"})
	if filter == nil || !filter(line) || filter(other) {
		t.Fatal("host filter mismatch")
	}
}

func TestParseExplicitPolicyReason(t *testing.T){
 line:=`2026-09-12T19:55:18+08:00 example.com 443 GET /api 403 0.001 192.0.2.1 192.168.1.1:8080 0 30 policy=region_policy "test agent"`
 entry,ok:=parseAccess(line);if !ok||entry.PolicyReason!="region_policy"||entry.UserAgent!="test agent"{t.Fatalf("%+v %v",entry,ok)}
}

func TestGatewayDiagnosticRoundTrip(t *testing.T){
 id:="0123456789abcdef0123456789abcdef"
 base:=AccessEntry{Time:"2026-09-12T19:55:18+08:00",Domain:"example.com",ServerPort:443,Method:"GET",Path:"/index.css",Status:503,ClientIP:"192.0.2.1",Upstream:"192.0.2.2:80",UserAgent:"test agent"}
 base.Gateway=&GatewayDiagnostic{Failure:"waf_queue_timeout",Resource:"service",QueueMicros:500000,RequestID:id}
 got,ok:=ParseAccess(FormatAccess(NormalizeNativeAccess(base)))
 if !ok||got.Gateway==nil||*got.Gateway!=*base.Gateway||got.UserAgent!=base.UserAgent{t.Fatalf("round trip: %+v %v",got,ok)}
 base.Status=200
 got,ok=ParseAccess(FormatAccess(NormalizeNativeAccess(base)))
 if !ok||got.Gateway!=nil{t.Fatalf("incompatible status: %+v %v",got,ok)}
 base.Gateway=&GatewayDiagnostic{QueueMicros:2500,InspectionMicros:1000,RequestID:id}
 got,ok=ParseAccess(FormatAccess(NormalizeNativeAccess(base)))
 if !ok||got.Gateway==nil||got.Gateway.QueueMicros!=2500{t.Fatalf("queued success: %+v %v",got,ok)}
}
