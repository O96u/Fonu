package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/proxy"
)

type WAFActor struct {
	ID       string `json:"client_id"`
	Name     string `json:"client_name"`
	Approved bool   `json:"approved"`
}
type WAFChange struct {
	WAFActor
	ID         int64          `json:"id"`
	ServiceID  int64          `json:"service_id"`
	At         int64          `json:"at"`
	RollbackOf int64          `json:"rollback_of"`
	Plan       ServiceWAFPlan `json:"plan"`
}

func (s *ProxyService) WAFChanges(ctx context.Context, serviceID, changeID int64) ([]WAFChange, error) {
	query := "SELECT id,service_id,at,client_id,client_name,approved,rollback_of,plan FROM mcp_waf_changes WHERE service_id=?"
	args := []any{serviceID}
	if changeID > 0 {
		query += " AND id=?"
		args = append(args, changeID)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY id DESC LIMIT 20", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WAFChange{}
	for rows.Next() {
		var x WAFChange
		var raw string
		if err = rows.Scan(&x.ID, &x.ServiceID, &x.At, &x.WAFActor.ID, &x.Name, &x.Approved, &x.RollbackOf, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &x.Plan); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func recordWAFChange(ctx context.Context, tx *sql.Tx, id int64, patch ServiceWAFPatch, plan ServiceWAFPlan, actor WAFActor) error {
	b, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO mcp_waf_changes(service_id,at,client_id,client_name,approved,rollback_of,plan) VALUES(?,?,?,?,?,?,?)", id, time.Now().Unix(), actor.ID, actor.Name, actor.Approved, patch.RollbackID, string(b))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM mcp_waf_changes WHERE service_id=? AND id NOT IN (SELECT id FROM mcp_waf_changes WHERE service_id=? ORDER BY id DESC LIMIT 20)", id, id)
	return err
}

func privateExclusive(ctx context.Context, store *proxy.Store, cfg proxy.WAFProfiles, id int64, profileID string) error {
	if profileID != fmt.Sprintf("service-%d-mcp", id) || cfg.DefaultID == profileID {
		return invalidWAF("禁止修改共享或默认组")
	}
	rules, err := store.List(ctx)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if r.ID != id && r.Security.WAFProfileID == profileID {
			return invalidWAF("规则组已被其他服务引用，禁止修改")
		}
	}
	return nil
}

// Nested rule exceptions are structs before persistence and maps after JSON decoding.
func canonicalView(view map[string]any) []byte {
	raw, _ := json.Marshal(view)
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	data, _ := json.Marshal(value)
	return data
}

// Restore only fields controlled by MCP. Never restore the entire global profile set.
func undoWAF(ctx context.Context, tx *sql.Tx, store *proxy.Store, cfg *proxy.WAFProfiles, r *proxy.Rule, plan *ServiceWAFPlan, changeID int64, global string) (bool, error) {
	var raw string
	if err := tx.QueryRowContext(ctx, "SELECT plan FROM mcp_waf_changes WHERE service_id=? AND id=?", r.ID, changeID).Scan(&raw); err != nil {
		return false, invalidWAF("未找到该服务的变更")
	}
	var old ServiceWAFPlan
	if err := json.Unmarshal([]byte(raw), &old); err != nil {
		return false, err
	}
	current := canonicalView(plan.Before)
	after, _ := json.Marshal(old.After)
	if string(current) != string(after) {
		return false, invalidWAF("当前策略已变化，不能覆盖后续变更")
	}
	var prev struct {
		Mode       string               `json:"mode"`
		Profile    string               `json:"profile_id"`
		Inherit    bool                 `json:"inherited_profile"`
		Exceptions []proxy.WAFException `json:"exceptions"`
		PL         int                  `json:"paranoia"`
		Detection  int                  `json:"detection_paranoia"`
		Threshold  int                  `json:"inbound_threshold"`
		Files      []string             `json:"disabled_files"`
		Only       []int                `json:"detect_only"`
	}
	before, _ := json.Marshal(old.Before)
	if err := json.Unmarshal(before, &prev); err != nil {
		return false, err
	}
	sec := &r.Security
	id := sec.WAFProfileID
	changed := old.CreatesProfile
	if changed {
		if err := privateExclusive(ctx, store, *cfg, r.ID, id); err != nil {
			return false, err
		}
		cfg.Profiles = slices.DeleteFunc(cfg.Profiles, func(p proxy.WAFProfile) bool { return p.ID == id })
	}
	sec.WAFProfileID = prev.Profile
	if prev.Inherit {
		sec.WAFProfileID = ""
	}
	sec.WAFMode = prev.Mode
	sec.WAFExceptions = prev.Exceptions
	p, err := cfg.Resolve(sec.WAFProfileID)
	if err != nil {
		return false, err
	}
	if !changed && (p.Paranoia != prev.PL || p.DetectionParanoia != prev.Detection || p.InboundThreshold != prev.Threshold || !slices.Equal(p.DisabledFiles, prev.Files) || !slices.Equal(p.DetectOnlyRules, prev.Only)) {
		if err := privateExclusive(ctx, store, *cfg, r.ID, id); err != nil {
			return false, err
		}
		changed = true
		p.Paranoia = prev.PL
		p.DetectionParanoia = prev.Detection
		p.InboundThreshold = prev.Threshold
		p.DisabledFiles = prev.Files
		p.DetectOnlyRules = prev.Only
		for i := range cfg.Profiles {
			if cfg.Profiles[i].ID == id {
				cfg.Profiles[i] = p
			}
		}
	}
	plan.After = serviceWAFView(*r, p, global)
	check := canonicalView(plan.After)
	if string(check) != string(before) {
		return false, invalidWAF("原策略或绑定已变更，无法安全恢复")
	}
	return changed, nativegateway.ValidateProfileExceptions(sec.WAFExceptions, p)
}
