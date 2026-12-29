package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/settings"
)

// ServiceWAFPatch only permits structured changes. Missing fields preserve current values.
type ServiceWAFPatch struct {
	RollbackID int64                `json:"-"`
	Mode       string               `json:"mode,omitempty" jsonschema:"detect or block"`
	Threshold  *int                 `json:"inbound_threshold,omitempty" jsonschema:"1 to 20"`
	Level      *int                 `json:"paranoia,omitempty" jsonschema:"1 to 4"`
	Detection  *int                 `json:"detection_paranoia,omitempty" jsonschema:"0 inherits paranoia or 1 to 4"`
	Disable    []string             `json:"disable_files,omitempty"`
	Enable     []string             `json:"enable_files,omitempty"`
	DetectOnly []int                `json:"detect_only,omitempty" jsonschema:"Add supported rule IDs to score-only overrides"`
	Restore    []int                `json:"restore_scoring,omitempty"`
	Add        []proxy.WAFException `json:"add_exceptions,omitempty" jsonschema:"Require method, literal path and rule_id. Prefer variable and field."`
	Remove     []proxy.WAFException `json:"remove_exceptions,omitempty" jsonschema:"Exact existing entries to remove"`
}

type ServiceWAFPlan struct {
	Before         map[string]any `json:"before"`
	After          map[string]any `json:"after"`
	CreatesProfile bool           `json:"creates_profile"`
	Revision       string         `json:"-"`
}
type WAFInputError struct{ Message string }

func (e WAFInputError) Error() string { return e.Message }
func invalidWAF(msg string) error     { return WAFInputError{msg} }

func editList[T comparable](items, add, remove []T) ([]T, error) {
	out := slices.Clone(items)
	for _, v := range remove {
		i := slices.Index(out, v)
		if i < 0 || slices.Contains(add, v) {
			return nil, invalidWAF("移除项不存在或操作冲突")
		}
		out = slices.Delete(out, i, i+1)
	}
	for _, v := range add {
		if slices.Contains(out, v) {
			return nil, invalidWAF("不能重复添加已有项")
		}
		out = append(out, v)
	}
	return out, nil
}

func serviceWAFView(r proxy.Rule, p proxy.WAFProfile, global string) map[string]any {
	mode := r.Security.WAFMode
	if mode == "" || mode == "inherit" {
		mode = global
	}
	return map[string]any{"policy_revision": nativegateway.WAFPolicyRevision(r.Security, p), "service_id": r.ID, "domain": r.Domain, "name": r.Name, "enabled": r.Enabled, "mode": r.Security.WAFMode, "effective_mode": mode,
		"profile_id": p.ID, "profile_name": p.Name, "inherited_profile": r.Security.WAFProfileID == "", "exceptions": r.Security.WAFExceptions,
		"paranoia": p.Paranoia, "detection_paranoia": p.DetectionParanoia, "inbound_threshold": p.InboundThreshold, "disabled_files": p.DisabledFiles, "detect_only": p.DetectOnlyRules}
}

func planWAF(ctx context.Context, store *proxy.Store, tx *sql.Tx, id int64, patch ServiceWAFPatch, apply bool, expected string) (ServiceWAFPlan, error) {
	var plan ServiceWAFPlan
	r, err := store.Get(ctx, id)
	if err != nil {
		return plan, err
	}
	raw, err := readWAFProfilesRaw(ctx, tx, proxy.WAFProfileKey)
	if err != nil {
		return plan, err
	}
	cfg, err := nativegateway.ParseWAFProfiles(raw)
	if err != nil {
		return plan, err
	}
	global, err := readWAFProfilesRaw(ctx, tx, settings.KeyWAFDefaultMode)
	if err != nil {
		return plan, err
	}
	if global == "" {
		global = "off"
	}
	p, err := cfg.Resolve(r.Security.WAFProfileID)
	if err != nil {
		return plan, err
	}
	plan.Before = serviceWAFView(r, p, global)
	data, err := json.Marshal([]any{r, raw, global, patch, patch.RollbackID, nativegateway.CRSVersion})
	if err != nil {
		return plan, err
	}
	plan.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
	if apply && (expected == "" || expected != plan.Revision) {
		return plan, invalidWAF("预览已失效，请重新预览")
	}
	prev, err := json.Marshal(cfg)
	if err != nil {
		return plan, err
	}
	sec := &r.Security
	var changeProfile bool
	if patch.RollbackID > 0 {
		changeProfile, err = undoWAF(ctx, tx, store, &cfg, &r, &plan, patch.RollbackID, global)
		if err != nil {
			return plan, err
		}
	} else {
		if patch.Mode != "" {
			if patch.Mode != "detect" && patch.Mode != "block" {
				return plan, invalidWAF("仅支持 detect 或 block")
			}
			sec.WAFMode = patch.Mode
		}
		for _, x := range patch.Add {
			if x.Method == "" || x.Path == "" || x.RuleID == 0 {
				return plan, invalidWAF("新增例外须指定请求方法、路径和规则 ID")
			}
		}
		sec.WAFExceptions, err = editList(sec.WAFExceptions, patch.Add, patch.Remove)
		if err != nil {
			return plan, err
		}
		if len(sec.WAFExceptions) == 0 {
			sec.WAFExceptions = nil
		}
		changeProfile = patch.Threshold != nil || patch.Level != nil || patch.Detection != nil || len(patch.Disable)+len(patch.Enable)+len(patch.DetectOnly)+len(patch.Restore) > 0
		if changeProfile {
			privateID := fmt.Sprintf("service-%d-mcp", id)
			if sec.WAFProfileID != privateID {
				if _, e := cfg.Resolve(privateID); e == nil {
					return plan, invalidWAF("已存在未绑定的专属规则组，请先在面板核对")
				}
				if len(cfg.Profiles) >= 8 {
					return plan, invalidWAF("规则组已达 8 个，无法创建独立规则组")
				}
				p.ID = privateID
				name := strings.TrimSpace(r.Name)
				if name == "" {
					name = r.Domain
				}
				if name == "" {
					name = fmt.Sprintf("服务 #%d", id)
				}
				p.Name = fmt.Sprintf("%.48s · MCP 防护", name)
				p.Scene = "custom"
				sec.WAFProfileID = p.ID
				cfg.Profiles = append(cfg.Profiles, p)
				plan.CreatesProfile = true
			} else {
				if err = privateExclusive(ctx, store, cfg, id, privateID); err != nil {
					return plan, err
				}
			}
			if patch.Level != nil {
				p.Paranoia = *patch.Level
			}
			if patch.Detection != nil {
				p.DetectionParanoia = *patch.Detection
			}
			if patch.Threshold != nil {
				p.InboundThreshold = *patch.Threshold
			}
			p.DisabledFiles, err = editList(p.DisabledFiles, patch.Disable, patch.Enable)
			if err != nil {
				return plan, err
			}
			p.DetectOnlyRules, err = editList(p.DetectOnlyRules, patch.DetectOnly, patch.Restore)
			if err != nil {
				return plan, err
			}
			for i := range cfg.Profiles {
				if cfg.Profiles[i].ID == privateID {
					cfg.Profiles[i] = p
				}
			}
			if err = nativegateway.ValidateWAFProfiles(cfg); err != nil {
				return plan, invalidWAF("规则组无效，请检查等级、阈值、文件名及仅检测规则")
			}
		}
		if err = nativegateway.ValidateProfileExceptions(sec.WAFExceptions, p); err != nil {
			return plan, invalidWAF(err.Error())
		}
		plan.After = serviceWAFView(r, p, global)
	}
	if !apply {
		return plan, nil
	}
	if changeProfile {
		if err = nativegateway.CheckWAFProfiles(cfg); err != nil {
			return plan, errors.New("WAF compilation failed")
		}
		next, err := json.Marshal(cfg)
		if err != nil {
			return plan, err
		}
		for k, v := range map[string]string{proxy.WAFProfileKey: string(next), proxy.WAFProfilePreviousKey: string(prev)} {
			if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES (?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", k, v); err != nil {
				return plan, err
			}
		}
	}
	_, err = store.Update(ctx, id, proxy.UpdateInput{Security: &proxy.SecurityInput{WAFMode: &sec.WAFMode, WAFProfileID: &sec.WAFProfileID, WAFExceptions: &sec.WAFExceptions}})
	return plan, err
}

func (s *ProxyService) PreviewServiceWAF(ctx context.Context, id int64, p ServiceWAFPatch) (ServiceWAFPlan, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ServiceWAFPlan{}, err
	}
	defer tx.Rollback()
	return planWAF(ctx, proxy.NewStoreWithTx(tx), tx, id, p, false, "")
}

// Recheck authorization in the same transaction that publishes the policy.
func (s *ProxyService) ApplyServiceWAF(ctx context.Context, id int64, p ServiceWAFPatch, revision string, authorize func(*sql.Tx) error, actors ...WAFActor) (ServiceWAFPlan, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxyWithOptions(ctx, s, func(store *proxy.Store, tx *sql.Tx) (ServiceWAFPlan, error) {
		if err := authorize(tx); err != nil {
			return ServiceWAFPlan{}, err
		}
		plan, e := planWAF(ctx, store, tx, id, p, true, revision)
		if e != nil {
			return plan, e
		}
		var actor WAFActor
		if len(actors) > 0 {
			actor = actors[0]
		}
		return plan, recordWAFChange(ctx, tx, id, p, plan, actor)
	}, nil)
}
