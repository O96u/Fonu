package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/service"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wafGrantKey struct{}
type wafPreview struct {
	ServiceID int64
	Plan      service.ServiceWAFPlan
	Submitted bool
	ID        string
	Grant     mcpGrant
	Expires   time.Time
	Patch     service.ServiceWAFPatch
	Revision  string
}
type wafProposal struct {
	ServiceID int64                   `json:"service_id"`
	Patch     service.ServiceWAFPatch `json:"patch"`
}
type wafApply struct {
	ServiceID int64  `json:"service_id"`
	PreviewID string `json:"preview_id"`
}

func wafReply(v any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		var input service.WAFInputError
		if errors.As(err, &input) {
			return mcpFailure(input.Error()), nil, nil
		}
		return mcpFailure("操作失败，请检查服务状态和配置，重新预览"), nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

func (a *mcpAPI) registerWAFTools(s *mcp.Server, write bool) {
	a.registerHistory(s, write)
	read := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{Name: "get_service_waf", Description: "Read a WAF policy by service_id within the read scope. Specify service_id for multiple targets. Optional rule_id returns rule metadata.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
			ServiceID int64 `json:"service_id,omitempty"`
			RuleID    int   `json:"rule_id,omitempty"`
		}) (*mcp.CallToolResult, any, error) {
			g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
			id := g.defaultTarget(in.ServiceID)
			if !g.canRead(id) {
				return mcpFailure("请指定读取范围内的 service_id"), nil, nil
			}
			plan, err := a.deps.Proxy.PreviewServiceWAF(ctx, id, service.ServiceWAFPatch{})
			if err != nil {
				return wafReply(nil, err)
			}
			files, err := nativegateway.RuleCatalog()
			result := row{"writable": g.canWrite(id), "policy": plan.Before, "crs_version": nativegateway.CRSVersion}
			names := []string{}
			for _, f := range files {
				if f.Locked {
					continue
				}
				names = append(names, f.Name)
				for _, r := range f.Rules {
					if in.RuleID == r.ID && !r.Control {
						result["rule"] = r
						result["file"] = f.Name
					}
				}
			}
			result["configurable_files"] = names
			a.logger.Info("MCP read", "client_id", g.ID, "tool", "get_service_waf", "service_id", id)
			return wafReply(result, err)
		})
	mcp.AddTool(s, &mcp.Tool{Name: "preview_service_waf", Description: "Validate a patch for the authorized service. Returns before/after. Only writable targets receive a preview_id valid for 5 minutes. No gateway changes.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in wafProposal) (*mcp.CallToolResult, any, error) {
			g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
			if !g.canRead(in.ServiceID) {
				return mcpFailure("未授权该服务"), nil, nil
			}
			return a.makePreview(ctx, g, in)
		})
	if !write {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "apply_service_waf", Description: "Submit for administrator approval or publish if auto_apply is enabled. Confirm the changes with the user before applying.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in wafApply) (*mcp.CallToolResult, any, error) {
			g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
			a.previewMu.Lock()
			p := a.pending[g.ID]
			if p == nil || p.ID != in.PreviewID || p.ServiceID != in.ServiceID || !reflect.DeepEqual(p.Grant, g) || !g.canWrite(in.ServiceID) || !time.Now().Before(p.Expires) {
				a.previewMu.Unlock()
				return mcpFailure("未授权或预览已失效"), nil, nil
			}
			if g.Approval {
				p.Submitted = true
				a.previewMu.Unlock()
				a.logger.Info("MCP WAF approval requested", "client_id", g.ID, "service_id", in.ServiceID)
				return wafReply(row{"status": "pending_approval", "preview_id": in.PreviewID, "expires_at": p.Expires}, nil)
			}
			delete(a.pending, g.ID)
			a.previewMu.Unlock()
			return wafReply(a.publish(ctx, p))
		})
}
func (a *mcpAPI) makePreview(ctx context.Context, g mcpGrant, in wafProposal) (*mcp.CallToolResult, any, error) {
	plan, err := a.deps.Proxy.PreviewServiceWAF(ctx, in.ServiceID, in.Patch)
	if err != nil {
		return wafReply(nil, err)
	}
	before, _ := json.Marshal(plan.Before)
	after, _ := json.Marshal(plan.After)
	if string(before) == string(after) {
		return mcpFailure("配置未变化"), nil, nil
	}
	if !g.canWrite(in.ServiceID) {
		return wafReply(row{"plan": plan, "writable": false}, nil)
	}
	p := &wafPreview{ServiceID: in.ServiceID, ID: rand.Text(), Grant: g, Expires: time.Now().Add(5 * time.Minute), Patch: in.Patch, Revision: plan.Revision, Plan: plan}
	a.previewMu.Lock()
	if old := a.pending[g.ID]; old != nil && reflect.DeepEqual(old.Grant, g) && old.Submitted && time.Now().Before(old.Expires) {
		a.previewMu.Unlock()
		return mcpFailure("已有待审批申请"), nil, nil
	}
	a.pending[g.ID] = p
	a.previewMu.Unlock()
	a.logger.Info("MCP WAF preview", "client_id", g.ID, "service_id", in.ServiceID, "creates_profile", plan.CreatesProfile)
	return wafReply(row{"writable": true, "preview_id": p.ID, "expires_at": p.Expires, "plan": plan, "approval_required": g.Approval}, nil)

}
func (a *mcpAPI) publish(ctx context.Context, p *wafPreview) (service.ServiceWAFPlan, error) {
	g := p.Grant
	plan, err := a.deps.Proxy.ApplyServiceWAF(ctx, p.ServiceID, p.Patch, p.Revision, func(tx *sql.Tx) error {
		var raw string

		if e := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", mcpKey).Scan(&raw); e != nil {
			return e
		}
		current, e := parseMCPTokens(raw)
		if e != nil || !g.canWrite(p.ServiceID) || !current.valid(g) || !time.Now().Before(p.Expires) {
			return errors.New("expired authorization")
		}
		return nil
	}, service.WAFActor{ID: g.ID, Name: g.Name, Approved: g.Approval})
	a.logger.Info("MCP WAF apply", "client_id", g.ID, "service_id", p.ServiceID, "success", err == nil, "mode", p.Patch.Mode, "add_count", len(p.Patch.Add), "remove_count", len(p.Patch.Remove), "revision", p.Revision)

	return plan, err
}

func (a *mcpAPI) approvals(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	if r.Method == "GET" {
		grants, e := a.tokens(ctx)
		if e != nil {
			writeError(r, w, 500, "无法读取令牌")
			return
		}
		out := []row{}
		a.previewMu.Lock()
		for _, p := range a.pending {
			if p.Submitted && p.Grant.Approval && grants.valid(p.Grant) && time.Now().Before(p.Expires) {
				out = append(out, row{"id": p.ID, "client": p.Grant.Name, "expires_at": p.Expires, "plan": p.Plan, "rollback_of": p.Patch.RollbackID})
			}
		}
		a.previewMu.Unlock()
		writeJSON(w, 200, out)
		return
	}
	var in struct {
		ID       string `json:"id"`
		Decision string `json:"decision"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.ID == "" || (in.Decision != "approve" && in.Decision != "reject") {
		writeError(r, w, 400, "无效审批")
		return
	}
	var selected *wafPreview
	a.previewMu.Lock()
	for key, p := range a.pending {
		if p.ID == in.ID && p.Grant.Approval && p.Submitted && time.Now().Before(p.Expires) {
			selected = p
			delete(a.pending, key)
			break
		}
	}
	a.previewMu.Unlock()
	if selected == nil {
		writeError(r, w, 409, "该申请已处理或过期")
		return
	}
	a.logger.Info("MCP WAF decision", "decision", in.Decision, "client_id", selected.Grant.ID, "service_id", selected.ServiceID, "peer", r.RemoteAddr)
	if in.Decision == "approve" {
		if _, e := a.publish(ctx, selected); e != nil {
			writeError(r, w, 409, "授权或配置已变化，或网关校验失败。请重新预览")
			return
		}
	}
	writeJSON(w, 200, row{"decision": in.Decision})
}

func (a *mcpAPI) registerHistory(s *mcp.Server, write bool) {
	type query struct {
		ServiceID int64 `json:"service_id,omitempty"`
		ChangeID  int64 `json:"change_id"`
	}
	read := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{Name: "list_waf_changes", Description: "Latest 20 MCP changes on the authorized service", Annotations: read}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ServiceID int64 `json:"service_id,omitempty"`
	}) (*mcp.CallToolResult, any, error) {
		g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
		id := g.defaultTarget(in.ServiceID)
		if !g.canRead(id) {
			return mcpFailure("请指定读取范围内的 service_id"), nil, nil
		}
		items, e := a.deps.Proxy.WAFChanges(ctx, id, 0)
		out := []row{}
		for _, x := range items {
			out = append(out, row{"id": x.ID, "at": x.At, "client": x.Name, "approved": x.Approved, "rollback_of": x.RollbackOf, "service_id": x.ServiceID})
		}
		return wafReply(out, e)
	})
	mcp.AddTool(s, &mcp.Tool{Name: "get_waf_change", Description: "Inspect one change and its before/after policy", Annotations: read}, func(ctx context.Context, _ *mcp.CallToolRequest, in query) (*mcp.CallToolResult, any, error) {
		g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
		id := g.defaultTarget(in.ServiceID)
		if !g.canRead(id) {
			return mcpFailure("请指定读取范围内的 service_id"), nil, nil
		}
		if in.ChangeID <= 0 {
			return mcpFailure("无效记录"), nil, nil
		}
		items, e := a.deps.Proxy.WAFChanges(ctx, id, in.ChangeID)
		if e != nil || len(items) != 1 {
			return mcpFailure("未找到记录"), nil, nil
		}
		return wafReply(items[0], nil)
	})
	if !write {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "rollback_service_waf", Description: "Preview undo of a matching change. Use apply_service_waf for publication or approval."}, func(ctx context.Context, _ *mcp.CallToolRequest, in query) (*mcp.CallToolResult, any, error) {
		g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
		id := g.defaultTarget(in.ServiceID)
		if !g.canWrite(id) {
			return mcpFailure("请指定可写服务 service_id"), nil, nil
		}
		if in.ChangeID <= 0 || id <= 0 {
			return mcpFailure("无效记录"), nil, nil
		}
		return a.makePreview(ctx, g, wafProposal{ServiceID: id, Patch: service.ServiceWAFPatch{RollbackID: in.ChangeID}})
	})
}

func (a *mcpAPI) history(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.URL.Query().Get("service_id"), 10, 64)
	if err != nil || id <= 0 || a.deps.Proxy == nil {
		writeError(r, w, 400, "请选择服务")
		return
	}
	ctx := r.Context()
	if r.Method == "GET" {
		list, e := a.deps.Proxy.WAFChanges(ctx, id, 0)
		if e != nil {
			writeError(r, w, 500, "读取历史失败")
			return
		}
		writeJSON(w, 200, list)
		return
	}
	var in struct {
		ChangeID int64 `json:"change_id"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.ChangeID <= 0 {
		writeError(r, w, 400, "无效记录")
		return
	}
	patch := service.ServiceWAFPatch{RollbackID: in.ChangeID}
	plan, e := a.deps.Proxy.PreviewServiceWAF(ctx, id, patch)
	if e == nil {
		_, e = a.deps.Proxy.ApplyServiceWAF(ctx, id, patch, plan.Revision, func(*sql.Tx) error { return nil }, service.WAFActor{ID: "admin", Name: "管理员", Approved: true})
	}
	if e != nil {
		writeError(r, w, 409, "无法恢复。请检查后续配置变更、原规则组及服务绑定")
		return
	}
	a.logger.Info("MCP WAF admin rollback", "service_id", id, "change_id", in.ChangeID, "peer", r.RemoteAddr)
	writeJSON(w, 200, row{"ok": true})
}
