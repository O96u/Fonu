package proxy

import "testing"

func TestExactDraftScope(t *testing.T) {
	e := WAFException{Exact: true, Method: "POST", Path: "/api", RuleID: 930120, Variable: "ARGS", Field: "json.items.0.name"}
	if err := ValidateWAFExceptions([]WAFException{e}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"method", "path", "variable", "field"} {
		d := e
		switch field {
		case "method":
			d.Method = ""
		case "path":
			d.Path = ""
		case "variable":
			d.Variable = ""
		case "field":
			d.Field = ""
		}
		if ValidateWAFExceptions([]WAFException{d}) == nil {
			t.Fatal(field)
		}
	}
	e.Field = ""
	e.Exact = false
	if err := ValidateWAFExceptions([]WAFException{e}); err != nil {
		t.Fatal(err)
	}
}
