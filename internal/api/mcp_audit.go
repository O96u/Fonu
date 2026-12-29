package api

import (
	"context"
	"encoding/json"
	"github.com/fonu/fonu/internal/settings"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

type mcpSource struct{}

func (a *mcpAPI) audit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v, e := a.deps.Settings.MCPAudit(r.Context(), r.URL.Query())
	if e != nil {
		writeError(r, w, 500, "读取调用审计失败")
		return
	}
	writeJSON(w, 200, v)
}

func (a *mcpAPI) auditTool(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method != "tools/call" {
			return next(ctx, method, req)
		}
		p, ok := req.GetParams().(*mcp.CallToolParamsRaw)
		if !ok {
			return next(ctx, method, req)
		}
		g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
		source, _ := ctx.Value(mcpSource{}).(string)
		c := settings.MCPCall{Client: g.ID, Name: g.Name, IP: source, Tool: p.Name, Kind: "read", Outcome: "success"}
		var in struct {
			Service int64 `json:"service_id"`
		}
		_ = json.Unmarshal(p.Arguments, &in)
		switch p.Name {
		case "get_system_status", "list_certificates":
		case "list_services", "query_access_logs", "query_waf_logs", "get_waf_summary", "get_waf_event", "get_request_trace", "get_waf_review_groups":
			c.Service = in.Service
			if c.Service == 0 {
				c.Service = g.ReadID
			}
		case "apply_service_waf", "preview_service_waf", "rollback_service_waf", "get_service_waf", "list_waf_changes", "get_waf_change", "simulate_waf_change":
			c.Service = g.defaultTarget(in.Service)
			if in.Service > 0 {
				c.Service = in.Service
			}
			if p.Name == "apply_service_waf" {
				c.Kind = "write"
			}
		default:
			c.Tool = "unknown"
		}
		start := time.Now()
		result, err := next(ctx, method, req)
		c.At = time.Now().Unix()
		c.Ms = time.Since(start).Milliseconds()
		tool, ok := result.(*mcp.CallToolResult)
		if err != nil || !ok || tool == nil || tool.IsError {
			c.Outcome = "error"
		} else if c.Kind == "write" && g.Approval {
			c.Outcome = "pending"
		}
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if e := a.deps.Settings.RecordMCP(save, c); e != nil {
			a.logger.Warn("MCP audit failed", "error", e)
		}
		return result, err
	}
}

// Probe only the local MCP handler. The browser-facing route requires an
// admin session and never forwards the supplied credential to another host.
func (a *mcpAPI) testConnection(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct{ Token string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil || in.Token == "" {
		writeError(r, w, 400, "请输入令牌")
		return
	}
	req := httptest.NewRequestWithContext(r.Context(), "POST", "http://localhost/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/list","id":1,"params":{}}`))
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+in.Token)
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	var v struct {
		Result struct{ Tools []json.RawMessage }
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &v) != nil || len(v.Result.Tools) == 0 {
		writeError(r, w, 400, "测试失败，请检查令牌、有效期和调用频率")
		return
	}
	writeJSON(w, 200, row{"tools": len(v.Result.Tools)})
}
