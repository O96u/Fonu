package nativegateway

import "testing"

func TestDiagnosticJSONFields(t *testing.T) {
	for _, key := range []string{"json.payload.url", "json.items.0.Title", "json.1.data.name"} {
		if safeTargetField("ARGS", key) != key {
			t.Fatal(key)
		}
		if safeTargetField("REQUEST_HEADERS", key) != "[已隐藏]" {
			t.Fatal("header")
		}
	}
	for _, key := range []string{"json..title", "json.private.title", "json.token", "json.000.name", "json.items.1000", "json.data.data.data.data.data.data.data.id"} {
		if safeTargetField("ARGS", key) != "[已隐藏]" {
			t.Fatal(key)
		}
	}
}
