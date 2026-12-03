package nginx

import "testing"

func TestValidateConfigSyntax(t *testing.T) {
	cases := []struct {
		name, content string
		valid         bool
	}{
		{"multiline", "server {\n listen 80;\n location / {\n proxy_pass http://127.0.0.1:8080;\n }\n}", true},
		{"inline protection", "server { location / { if ($uri ~* \"(^|/)[.](env([./]|$)|git(/|$)|svn(/|$))\") { return 403; } if ($request_method !~ \"^(GET|HEAD|POST)$\") { return 405; } } }", true},
		{"quoted regex and comments", "server { location ~ \"^/a{2,3}#x$\" { return 403; } # } ;\nadd_header X-Test 'a{;#'; }", true},
		{"escaped quotes", "server { add_header X-Test \"a\\\"}#b\"; }", true},
		{"variable", "server { set $test ${host}; }", true},
		{"multiline directive", "server {\n add_header X-Test\n 'value';\n}", true},
		{"inline comment", "# comment\nserver { listen 80; # }\n}", true},
		{"missing semicolon", "server { listen 80 }", false},
		{"garbage line", "server {\n 1 1\n}\n", false},
		{"unbalanced brace", "server { listen 80;", false},
		{"extra brace", "server {} }", false},
		{"unterminated quote", "server { add_header X-Test \"abc; }", false},
		{"unterminated variable", "server { set $test ${host", false},
		{"unterminated escape", "server { set $test a\\", false},
		{"missing terminator at EOF", "listen 80", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateConfigSyntax(tc.content); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, got %v", tc.valid, err)
			}
		})
	}
}
