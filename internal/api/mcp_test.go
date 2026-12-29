package api

import (
	"encoding/json"
	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/ingest"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/nativegateway"

	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/settings"
	"github.com/fonu/fonu/internal/waflog"
)

func TestMCPGrants(t *testing.T) {
	c, err := db.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = db.Migrate(t.Context(), c, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	st := settings.NewStore(c)
	store := proxy.NewStore(c)
	_, err = store.Create(t.Context(), proxy.CreateInput{Hosts: []string{"example.test"}, ListenPort: 8080, ListenIPv4: true, Upstream: "http://127.0.0.1:8081"})
	if err != nil {
		t.Fatal(err)
	}
	svc := service.NewProxyService(config.Config{DataDir: t.TempDir(), ListenAddr: "127.0.0.1:6893"}, c, store, certificate.NewStore(c), st)
	if err = svc.EnableNativeDirect(nil, func([]logstore.AccessEntry) error { return nil }); err != nil {
		t.Fatal(err)
	}
	defer svc.CloseNative()
	ing := ingest.NewService(ingest.NewStore(c), filepath.Join(t.TempDir(), "access.log"), nil, nil, nil, nil, nil)
	a := newMCP(Deps{Settings: st, WAFLogs: waflog.New(c, st), Proxy: svc, Ingest: ing}, &LogsHandler{settings: st})

	configure := func(body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		a.settings(w, httptest.NewRequest("POST", "/api/settings/mcp", strings.NewReader(body)))
		var v struct{ Token string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal(w.Code)
		}
		return v.Token
	}
	rpc := func(token, method, params string, status int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	rpc("", "tools/list", "{}", 404)
	basic := configure(`{"action":"create","name":"basic"}`)
	rpc(basic, "tools/call", `{"name":"get_system_status","arguments":{}}`, 200)
	report, err := st.MCPAudit(t.Context(), nil)
	if err != nil || len(report.Calls) != 1 || report.Calls[0].IP != "192.0.2.1" || report.Calls[0].Outcome != "success" || report.Today != 1 {
		t.Fatal(report, err)
	}
	for token, expected := range map[string]int{basic: 200, "incorrect": 400} {
		w := httptest.NewRecorder()
		a.testConnection(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"`+token+`"}`)))
		if w.Code != expected || strings.Contains(w.Body.String(), token) {
			t.Fatal("probe", w.Code)
		}
	}
	raw, _ := st.Get(t.Context(), mcpKey)
	if basic == "" || strings.Contains(raw, basic) {
		t.Fatal("invalid token storage")
	}
	rpc("wrong", "tools/list", "{}", 401)
	init := rpc(basic, "initialize", `{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"},"capabilities":{}}`, 200)
	if !strings.Contains(init, "serverInfo") {
		t.Fatal(init)
	}
	list := rpc(basic, "tools/list", "{}", 200)
	if strings.Contains(list, "query_waf_logs") || !strings.Contains(list, "get_system_status") {
		t.Fatal(list)
	}
	full := configure(`{"action":"create","name":"logs","logs":true}`)
	if !strings.Contains(rpc(full, "tools/list", "{}", 200), "simulate_waf_change") || strings.Contains(list, "simulate_waf_change") || strings.Contains(list, "rollback_service_waf") || !strings.Contains(list, "list_waf_changes") {
		t.Fatal("incorrect read tools")
	}
	if got := rpc(basic, "tools/call", `{"name":"preview_service_waf","arguments":{"service_id":1,"patch":{"mode":"detect"}}}`, 200); !strings.Contains(got, "writable") || strings.Contains(got, "preview_id") {
		t.Fatal(got)
	}
	call := rpc(full, "tools/call", `{"name":"query_waf_logs","arguments":{"limit":5}}`, 200)
	if !strings.Contains(call, "events") {
		t.Fatal(call)
	}
	if strings.Contains(list, "apply_service_waf") {
		t.Fatal("unexpected write access")
	}
	writer := configure(`{"action":"create","name":"writer","auto_apply":true,"waf_service_id":1}`)
	for _, tc := range []struct{ args, want string }{
		{`{"name":"get_service_waf","arguments":{"rule_id":931100}}`, "configurable_files"},
		{`{"name":"preview_service_waf","arguments":{"service_id":0,"patch":{"mode":"block"}}}`, "未授权"},
		{`{"name":"preview_service_waf","arguments":{"service_id":1,"patch":{"mode":"detect"}}}`, "preview_id"},
	} {
		if reply := rpc(writer, "tools/call", tc.args, 200); !strings.Contains(reply, tc.want) {
			t.Fatal(reply)
		}
	}
	apply := func(id string) string {
		return rpc(writer, "tools/call", `{"name":"apply_service_waf","arguments":{"service_id":1,"preview_id":"`+id+`"}}`, 200)
	}
	clients, _ := a.tokens(t.Context())
	client, _ := clients.authenticate(writer)
	a.pending[client.ID].Expires = time.Now().Add(-time.Minute)
	if reply := apply(a.pending[client.ID].ID); !strings.Contains(reply, "已失效") {
		t.Fatal(reply)
	}
	reply := rpc(writer, "tools/call", `{"name":"preview_service_waf","arguments":{"service_id":1,"patch":{"mode":"detect","inbound_threshold":6,"add_exceptions":[{"method":"POST","rule_id":931100,"path":"/api/send","variable":"ARGS","field":"json.payload.referrer","exact":true}]}}}`, 200)
	if !strings.Contains(reply, "preview_id") {
		t.Fatal(reply)
	}
	id := a.pending[client.ID].ID
	second := configure(`{"action":"create","name":"other","waf_service_id":1}`)
	if result := rpc(second, "tools/call", `{"name":"preview_service_waf","arguments":{"service_id":1,"patch":{"mode":"block"}}}`, 200); !strings.Contains(result, "preview_id") {
		t.Fatal(result)
	}
	if result := rpc(second, "tools/call", `{"name":"apply_service_waf","arguments":{"service_id":1,"preview_id":"`+id+`"}}`, 200); !strings.Contains(result, "已失效") {
		t.Fatal(result)
	}
	if reply = apply(id); !strings.Contains(reply, "after") {
		t.Fatal(reply)
	}
	if reply = apply(id); !strings.Contains(reply, "已失效") {
		t.Fatal(reply)
	}
	rule, err := svc.Get(t.Context(), 1)
	if err != nil || rule.Security.WAFMode != "detect" || len(rule.Security.WAFExceptions) != 1 {
		t.Fatal("failed to persist policy", err)
	}
	// A scoped reviewer cannot publish without the matching admin decision.
	reviewer := configure(`{"action":"create","name":"reviewer","read_service_id":1,"waf_service_id":1,"logs":true}`)
	all, _ := a.tokens(t.Context())
	rg, _ := all.authenticate(reviewer)
	if !rg.Approval {
		t.Fatal("missing approval default")
	}
	submit := func() string {
		t.Helper()
		if v := rpc(reviewer, "tools/call", `{"name":"preview_service_waf","arguments":{"service_id":1,"patch":{"mode":"block"}}}`, 200); !strings.Contains(v, "preview_id") {
			t.Fatal(v)
		}
		preview := a.pending[rg.ID].ID
		if v := rpc(reviewer, "tools/call", `{"name":"apply_service_waf","arguments":{"service_id":1,"preview_id":"`+preview+`"}}`, 200); !strings.Contains(v, "pending_approval") {
			t.Fatal(v)
		}
		return preview
	}
	decide := func(id, decision string, code int) {
		t.Helper()
		w := httptest.NewRecorder()
		a.approvals(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"id":"`+id+`","decision":"`+decision+`"}`)))
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	first := submit()
	if row, _ := svc.Get(t.Context(), 1); row.Security.WAFMode != "detect" {
		t.Fatal("approval bypass")
	}
	audit := httptest.NewRecorder()
	a.audit(audit, httptest.NewRequest("GET", "/api/settings/mcp/audit?kind=write&outcome=pending&service=1", nil))
	var found settings.MCPReport
	if json.Unmarshal(audit.Body.Bytes(), &found) != nil || len(found.Calls) == 0 || strings.Contains(audit.Body.String(), reviewer) || strings.Contains(audit.Body.String(), "preview_id") {
		t.Fatal("missing or unsafe audit")
	}
	for _, x := range found.Calls {
		if x.Outcome != "pending" || x.Tool != "apply_service_waf" || x.Service != 1 {
			t.Fatal(x)
		}
	}
	decide(first, "reject", 200)
	decide(first, "approve", 409)
	next := submit()
	decide(next, "approve", 200)
	decide(next, "approve", 409)
	if row, _ := svc.Get(t.Context(), 1); row.Security.WAFMode != "block" {
		t.Fatal("not published")
	}
	changes, e := svc.WAFChanges(t.Context(), 1, 0)
	if e != nil || len(changes) != 2 || !changes[0].Approved || changes[0].Name != "reviewer" {
		t.Fatal(changes, e)
	}
	for i, req := range []string{"visible-req", "hidden-req"} {
		line := logstore.FormatAccess(logstore.NormalizeNativeAccess(logstore.AccessEntry{Time: time.Now().UTC().Format(time.RFC3339), Domain: req + ".test", Method: "GET", Path: "/private-account", Status: 403, ServerPort: 443, ClientIP: "192.0.2.1"}))
		if _, e = c.Exec("INSERT INTO access_events(ts,client_ip,status,line,request_id,waf_service_id) VALUES(?,?,?,?,?,?)", time.Now().UTC().Format(time.RFC3339), "192.0.2.1", 403, line, req, i+1); e != nil {
			t.Fatal(e)
		}
		_, e = c.Exec("INSERT INTO waf_events(at_ms,service_id,service,domain,port,client_ip,method,rule_ids,category,action,score,paranoia,duration_ms,request_id) VALUES(?,?,'service','test',80,'192.0.2.1','GET','[931100]','rfi','detect',5,1,1,?)", time.Now().UnixMilli(), i+1, req)
		if e != nil {
			t.Fatal(e)
		}
	}
	scoped := configure(`{"action":"create","name":"scoped","read_service_id":1,"waf_service_id":1,"logs":true}`)
	for _, test := range []struct{ arg, want string }{
		{`{"name":"query_waf_logs","arguments":{}}`, "visible-req"},
		{`{"name":"query_access_logs","arguments":{}}`, "visible-req.test"},
		{`{"name":"get_request_trace","arguments":{"request_id":"visible-req"}}`, "visible-req.test"},
		{`{"name":"list_waf_changes","arguments":{}}`, "reviewer"},
		{`{"name":"get_waf_review_groups","arguments":{}}`, "visible-req"},
		{`{"name":"get_waf_event","arguments":{"event_id":2}}`, "没有可见记录"},
		{`{"name":"get_request_trace","arguments":{"request_id":"hidden-req"}}`, "没有可见记录"},
		{`{"name":"get_waf_summary","arguments":{"service_id":2}}`, "超出服务"},
		{`{"name":"simulate_waf_change","arguments":{"service_id":1,"patch":{"inbound_threshold":8}}}`, "unknown"},
	} {
		if v := rpc(scoped, "tools/call", test.arg, 200); strings.Contains(v, "private-account") || strings.Contains(v, "192.0.2.1") || strings.Contains(v, "hidden-req") || !strings.Contains(v, test.want) {
			t.Fatal(v)
		}
	}
	configure(`{"action":"revoke","id":"` + client.ID + `"}`)
	rpc(writer, "tools/list", "{}", 401)
	rpc(full, "tools/list", "{}", 200)
	logClient, _ := clients.authenticate(full)
	replacement := configure(`{"action":"rotate","id":"` + logClient.ID + `","name":"logs"}`)
	rpc(full, "tools/list", "{}", 401)
	if result := rpc(replacement, "tools/list", "{}", 200); strings.Contains(result, "query_waf_logs") {
		t.Fatal("retained logs permission")
	}
	rpc(second, "tools/list", "{}", 200)
	rpc(basic, "tools/list", "{}", 200)
	w := httptest.NewRecorder()
	a.settings(w, httptest.NewRequest("GET", "/api/settings/mcp", nil))
	if strings.Contains(w.Body.String(), "digest") || strings.Contains(w.Body.String(), replacement) {
		t.Fatal("leaked credential")
	}
	for j, domain := range []string{"two.test", "three.test"} {
		if _, err = store.Create(t.Context(), proxy.CreateInput{Name: domain, Hosts: []string{domain}, ListenPort: 8090 + j, ListenIPv4: true, Upstream: "http://127.0.0.1:8081"}); err != nil {
			t.Fatal(err)
		}
	}
	reader := configure(`{"action":"create","name":"reader","read_service_id":1,"logs":true}`)
	for _, tc := range []struct{ arg, want string }{
		{`{"name":"list_waf_changes","arguments":{"service_id":2}}`, "读取范围"},
		{`{"name":"get_waf_change","arguments":{"service_id":2,"change_id":1}}`, "读取范围"},
		{`{"name":"preview_service_waf","arguments":{"service_id":2,"patch":{"inbound_threshold":7}}}`, "未授权"},
		{`{"name":"simulate_waf_change","arguments":{"service_id":2,"patch":{"inbound_threshold":7}}}`, "未授权"},
	} {
		if got := rpc(reader, "tools/call", tc.arg, 200); !strings.Contains(got, tc.want) {
			t.Fatal(got)
		}
	}
	multi := configure(`{"action":"create","name":"multi","auto_apply":true,"waf_service_ids":[1,2]}`)
	for _, tc := range []struct{ args, want string }{
		{`{"name":"get_service_waf","arguments":{"service_id":3}}`, "three.test"},
		{`{"name":"preview_service_waf","arguments":{"service_id":3,"patch":{"mode":"detect","inbound_threshold":7}}}`, "writable"},
		{`{"name":"preview_service_waf","arguments":{"service_id":2,"patch":{"mode":"detect","inbound_threshold":7}}}`, "preview_id"},
	} {
		if got := rpc(multi, "tools/call", tc.args, 200); !strings.Contains(got, tc.want) {
			t.Fatal(got)
		}
	}
	grants, _ := a.tokens(t.Context())
	mg, _ := grants.authenticate(multi)
	pid := a.pending[mg.ID].ID
	for _, v := range []struct{ id, want string }{{"1", "失效"}, {"2", "after"}} {
		got := rpc(multi, "tools/call", `{"name":"apply_service_waf","arguments":{"service_id":`+v.id+`,"preview_id":"`+pid+`"}}`, 200)
		if !strings.Contains(got, v.want) {
			t.Fatal(got)
		}
	}
	after, err := svc.PreviewServiceWAF(t.Context(), 2, service.ServiceWAFPatch{})
	if err != nil || after.Before["profile_name"] != "two.test · MCP 防护" {
		t.Fatal(after, err)
	}

}

func TestMCPImpact(t *testing.T) {
	v := true
	event := waflog.Event{CRSVersion: nativegateway.CRSVersion, PolicyRevision: "test", RuleIDs: []int{931100, 949110}, Method: "POST", Path: "/api/send", Score: 5, Threshold: 5, WouldBlock: &v, Paranoia: 1, Matches: []waflog.Match{{RuleID: 931100, Targets: []waflog.Target{{Variable: "ARGS", Field: "json.payload.referrer"}}}}}
	hidden := event
	hidden.Path = "/api/[已隐藏]"
	old := event
	old.PolicyRevision = "old"
	partial := event
	partial.Partial = true
	plan := service.ServiceWAFPlan{Before: row{"policy_revision": "test"}, After: row{"paranoia": 1, "inbound_threshold": 5}}
	patch := service.ServiceWAFPatch{Add: []proxy.WAFException{{Method: "POST", RuleID: 931100, Path: "/api/send", Variable: "ARGS", Field: "json.payload.referrer", Exact: true}}}
	result, e := simulateWAF([]waflog.Event{event, hidden, old, partial}, false, plan, patch)
	if e != nil || result["unknown"] != 3 || result["before_threshold_hits"] != 1 || result["after_threshold_hits"] != 0 {
		t.Fatal(result, e)
	}
}
