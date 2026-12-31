//go:build fnstore

package certificate

import "testing"

func TestFnStorePersistence(t *testing.T) {
	s := &Store{}
	if raw, err := s.encodeExportConfig(ExportConfig{}); err != nil || raw != "" {
		t.Fatal("ordinary certificate cannot be saved")
	}
	if _, err := s.encodeExportConfig(ExportConfig{SSH: SSHExportConfig{Password: "fixture"}}); err == nil {
		t.Fatal("accepted disabled SSH credentials")
	}
	cfg, err := s.decodeExportConfig(`{"enabled":true,"ssh":{"enabled":true,"password":"fixture"}}`)
	if err != nil || cfg.Enabled || cfg.SSH != (SSHExportConfig{}) {
		t.Fatal("legacy settings are active")
	}
}
