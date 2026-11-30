package logstore

import "testing"

func TestAccessHostFilterMatchesPortAwareRecords(t *testing.T) {
 line := "2026-11-30T12:00:00Z example.com 443 GET / 200 0.01 192.0.2.1 backend"
 if !AccessHostFilter([]string{"example.com"})(line) {
  t.Fatal("host-only filter must match a native port-aware record")
 }
 if AccessEndpointFilter([]AccessEndpoint{{Host:"example.com",Port:80}})(line) {
  t.Fatal("endpoint filter must not match a different port")
 }
 if !AccessEndpointFilter([]AccessEndpoint{{Host:"example.com",Port:443}})(line) {
  t.Fatal("endpoint filter must match the configured port")
 }
}
