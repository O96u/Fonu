package api

import (
	"context"
	"errors"
	"github.com/fonu/fonu/internal/ingest"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/waflog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"slices"
	"strings"
	"time"
)

func (a *mcpAPI) registerDiagnostics(s *mcp.Server, write bool) {
	read := &mcp.ToolAnnotations{ReadOnlyHint: true}
	type query struct {
		EventID   int64  `json:"event_id,omitempty"`
		RequestID string `json:"request_id,omitempty"`
		ServiceID int64  `json:"service_id,omitempty"`
	}
	for _, name := range []string{"get_waf_event", "get_request_trace", "get_waf_review_groups"} {
		desc := map[string]string{"get_waf_event": "Require event_id. Returns redacted metadata, never raw input.", "get_request_trace": "Require request_id. Correlate stored access and WAF records.", "get_waf_review_groups": "Last 24h review groups. Optional service_id."}
		mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc[name], Annotations: read}, func(ctx context.Context, _ *mcp.CallToolRequest, in query) (*mcp.CallToolResult, any, error) {
			ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
			if !g.Logs || in.ServiceID < 0 || g.ReadID > 0 && in.ServiceID != 0 && in.ServiceID != g.ReadID {
				return mcpFailure("超出服务读取范围"), nil, nil
			}
			if g.ReadID > 0 {
				in.ServiceID = g.ReadID
			}
			a.logger.Info("MCP diagnostics", "tool", name, "client_id", g.ID, "service_id", in.ServiceID)
			if name == "get_waf_review_groups" {
				return wafReply(a.deps.WAFLogs.ServiceReviewGroups(ctx, in.ServiceID))
			}
			if name == "get_waf_event" && in.EventID <= 0 || name == "get_request_trace" && (strings.TrimSpace(in.RequestID) == "" || len(in.RequestID) > 128) {
				return mcpFailure("请提供有效的事件或请求 ID"), nil, nil
			}
			f := waflog.Filter{ServiceID: in.ServiceID, Limit: 1}
			if name == "get_waf_event" {
				f.EventID = in.EventID
			} else {
				f.RequestID = in.RequestID
			}
			events, _, err := a.deps.WAFLogs.Query(ctx, f)
			if err != nil {
				return wafReply(nil, err)
			}
			out := row{}
			if len(events) > 0 {
				e := events[0]
				out["event"] = row{"id": e.ID, "time": e.Time, "service_id": e.ServiceID, "method": e.Method, "path": e.Path, "rule_ids": e.RuleIDs, "matches": e.Matches, "score": e.Score, "threshold": e.Threshold, "action": e.Action, "would_block": e.WouldBlock, "partial": e.Partial, "review": e.Review, "policy_revision": e.PolicyRevision, "request_id": e.RequestID, "crs_version": e.CRSVersion, "effective_mode": e.EffectiveMode, "level_scores": e.LevelScores}
			}
			if name == "get_request_trace" && a.deps.Ingest != nil {
				err = a.deps.Ingest.VisitAccessHistory(ctx, ingest.AccessQuery{RequestID: in.RequestID, ServiceID: in.ServiceID, From: a.logs.retentionCutoff(ctx)}, func(line string) bool {
					if x, ok := logstore.ParseAccess(line); ok {
						out["access"] = row{"time": x.Time, "method": x.Method, "domain": x.Domain, "status": x.Status, "response_time": x.ResponseTime}
					}
					return false
				})
			}
			if len(out) == 0 {
				return mcpFailure("没有可见记录"), nil, nil
			}
			return wafReply(out, err)
		})
	}
	if !write {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "simulate_waf_change", Description: "Estimate inbound scoring impact on up to 1000 recent comparable WAF events. Not request replay.", Annotations: read}, func(ctx context.Context, _ *mcp.CallToolRequest, in wafProposal) (*mcp.CallToolResult, any, error) {
		g, _ := ctx.Value(wafGrantKey{}).(mcpGrant)
		if !g.Logs || in.ServiceID <= 0 || in.ServiceID != g.WAFServiceID || g.ReadID > 0 && g.ReadID != in.ServiceID {
			return mcpFailure("未授权该服务"), nil, nil
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		plan, e := a.deps.Proxy.PreviewServiceWAF(ctx, in.ServiceID, in.Patch)
		if e != nil {
			return wafReply(nil, e)
		}
		events, more, e := a.deps.WAFLogs.Query(ctx, waflog.Filter{ServiceID: in.ServiceID, From: time.Now().Add(-24 * time.Hour), Limit: 1000})
		if e != nil {
			return wafReply(nil, e)
		}
		a.logger.Info("MCP simulation", "client_id", g.ID, "service_id", in.ServiceID)
		return wafReply(simulateWAF(events, more, plan, in.Patch))
	})
}

func simulateWAF(events []waflog.Event, more bool, plan service.ServiceWAFPlan, patch service.ServiceWAFPatch) (row, error) {
	threshold, ok := plan.After["inbound_threshold"].(int)
	if !ok {
		return nil, errors.New("missing threshold")
	}
	level := plan.After["paranoia"].(int)
	disabled := map[int]bool{}
	if len(patch.Disable) > 0 {
		files, e := nativegateway.RuleCatalog()
		if e != nil {
			return nil, e
		}
		for _, f := range files {
			if slices.Contains(patch.Disable, f.Name) {
				for _, id := range f.RuleIDs {
					disabled[id] = true
				}
			}
		}
	}
	compared, before, after, affected := 0, 0, 0, 0
	for _, x := range events {
		if x.PolicyRevision == "" || x.PolicyRevision != plan.Before["policy_revision"] || x.CRSVersion != nativegateway.CRSVersion || x.Partial || x.Action == "whitelist" || x.WouldBlock == nil || x.Threshold <= 0 || x.ResponseState != "" || x.InterruptRuleID != 0 && x.InterruptRuleID != 949110 || *x.WouldBlock != (x.Score >= x.Threshold) {
			continue
		}
		if len(patch.Enable)+len(patch.Restore)+len(patch.Remove) > 0 {
			continue
		}
		score := x.Score
		if level != x.Paranoia {
			if x.LevelScores == nil || level > x.DetectionParanoia || x.Paranoia < 1 || x.Paranoia > 4 {
				continue
			}
			old := 0
			score = 0
			for i, n := range *x.LevelScores {
				if i < x.Paranoia {
					old += n
				}
				if i < level {
					score += n
				}
			}
			if old != x.Score {
				continue
			}
		}
		hits, removed := 0, 0
		uncertain := false
		for _, id := range x.RuleIDs {
			if id == 949110 || id == 949111 {
				continue
			}
			hits++
			drop := disabled[id] || slices.Contains(patch.DetectOnly, id)
			for _, ex := range patch.Add {
				if id != ex.RuleID || x.Method != ex.Method {
					continue
				}
				if strings.Contains(x.Path, "[已隐藏]") || x.Path == "" || strings.HasSuffix(ex.Path, "/**") {
					uncertain = true
					continue
				}
				if ex.Path != x.Path {
					continue
				}
				if ex.Variable == "" {
					drop = true
					continue
				}
				found := false
				for _, m := range x.Matches {
					if m.RuleID != id {
						continue
					}
					for _, t := range m.Targets {
						found = true
						if t.Variable == ex.Variable && (ex.Field == "" || t.Field == ex.Field) {
							drop = true
						} else {
							uncertain = true
						}
					}
				}
				if !found {
					uncertain = true
				}
			}
			if drop {
				removed++
			}
		}
		if uncertain || removed > 0 && removed != hits {
			continue
		}
		if removed > 0 {
			score = 0
			affected++
		}
		compared++
		if *x.WouldBlock {
			before++
		}
		if score >= threshold {
			after++
		}
	}
	return row{"sample": len(events), "more": more, "comparable": compared, "unknown": len(events) - compared, "before_threshold_hits": before, "after_threshold_hits": after, "estimated_excluded": affected, "mode_after": plan.After["effective_mode"], "note": "最近 24 小时已记录事件的入站评分估算，无法推断未记录请求、新增命中或实际封禁。"}, nil
}
