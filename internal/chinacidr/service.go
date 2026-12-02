package chinacidr

import (
	"encoding/json"
	"strings"
)

// ParseGlobalIPList reads the legacy JSON string-list settings format.
func ParseGlobalIPList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	return list
}
