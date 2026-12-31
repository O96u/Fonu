//go:build !fnstore

package certexport

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/fonu/fonu/internal/config"
)

type PathHints struct {
	CertsDir               string   `json:"certs_dir"`
	DeployKind             string   `json:"deploy_kind"`
	RunAsRoot              bool     `json:"run_as_root"`
	DataSharePaths         []string `json:"data_share_paths"`
	AccessiblePaths        []string `json:"accessible_paths"`
	SuggestedExportTargets []string `json:"suggested_export_targets"`
}

func PathHintsFor(cfg config.Config) PathHints {
	shares := splitEnvPaths(os.Getenv("TRIM_DATA_SHARE_PATHS"))
	accessible := splitEnvPaths(os.Getenv("TRIM_DATA_ACCESSIBLE_PATHS"))
	suggested := suggestExportTargets(accessible)

	return PathHints{
		CertsDir:               cfg.CertsDir(),
		DeployKind:             detectDeployKind(),
		RunAsRoot:              os.Getuid() == 0,
		DataSharePaths:         shares,
		AccessiblePaths:        accessible,
		SuggestedExportTargets: suggested,
	}
}

func (s *Service) PathHints() PathHints {
	return PathHintsFor(s.cfg)
}

func detectDeployKind() string {
	if strings.TrimSpace(os.Getenv("TRIM_PKGVAR")) != "" {
		return "fnos"
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "docker"
	}
	return "generic"
}

func splitEnvPaths(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ":")
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// Only recommend explicitly authorized directories. Legacy declared shares
// remain visible to API clients for compatibility, but are never implicit targets.
func suggestExportTargets(accessible []string) []string {
	out := make([]string, 0, len(accessible))
	seen := map[string]bool{}
	for _, p := range accessible {
		p = filepath.Clean(strings.TrimSpace(p))
		if !filepath.IsAbs(p) || p == filepath.VolumeName(p)+string(filepath.Separator) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
