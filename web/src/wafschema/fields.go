// Package wafschema shares diagnostic allowlists with the web client.
package wafschema

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed fields.json
var definitions []byte
var sets map[string]map[string]bool

func init() {
	var lists map[string][]string
	if err := json.Unmarshal(definitions, &lists); err != nil {
		panic(err)
	}
	sets = make(map[string]map[string]bool)
	for name, list := range lists {
		sets[name] = make(map[string]bool)
		for _, key := range list {
			sets[name][key] = true
		}
	}
}
func Known(list, key string) bool { return sets[list][key] }
func JSONField(key string) bool {
	if len(key) > 48 || !strings.HasPrefix(key, "json.") {
		return false
	}
	parts := strings.Split(key[5:], ".")
	if len(parts) > 7 {
		return false
	}
	for _, p := range parts {
		if Known("jsonFields", strings.ToLower(p)) {
			continue
		}
		if len(p) == 0 || len(p) > 3 || len(p) > 1 && p[0] == '0' {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
