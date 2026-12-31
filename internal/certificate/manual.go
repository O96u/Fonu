//go:build fnstore

package certificate

import (
 "context"
 "errors"
 "reflect"
)

var errManualOnly = errors.New("商店版仅支持手动下载证书")

// An omitted export field is valid. Reject even disabled deployment payloads
// because they can still contain passwords, keys and hook commands.
func (*ExportConfig) UnmarshalJSON([]byte) error { return errManualOnly }
func (ExportConfig) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

type exportEnvelope struct { ExportConfig }

func (*Store) ValidateDeployment(_ context.Context, cfg ExportConfig, _ string) (ExportConfig, error) {
 if !reflect.DeepEqual(cfg, ExportConfig{}) {
  return ExportConfig{}, errManualOnly
 }
 return ExportConfig{}, nil
}

func (s *Store) encodeExportConfig(cfg ExportConfig) (string, error) {
 _, err := s.ValidateDeployment(context.Background(), cfg, "")
 return "", err
}

func (*Store) decodeExportConfig(string) (ExportConfig, error) { return ExportConfig{}, nil }
