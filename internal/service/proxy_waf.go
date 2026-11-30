package service

import (
	"context"
	"fmt"

	"github.com/fonu/fonu/internal/proxy"
)

// UpdateWAFModes applies all selected services in one transaction and publishes
// one validated gateway snapshot. Unrelated security settings are preserved.
func (s *ProxyService) UpdateWAFModes(ctx context.Context, ids []int64, mode string) ([]proxy.Rule, error) {
	if len(ids) == 0 || len(ids) > 100 || mode == "" {
		return nil, fmt.Errorf("请选择 1–100 个服务及有效防护模式")
	}
	if err := proxy.ValidateWAFMode(mode, true); err != nil {
		return nil, err
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return nil, fmt.Errorf("服务 ID 无效或重复")
		}
		seen[id] = true
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxy(ctx, s, func(store *proxy.Store) ([]proxy.Rule, error) {
		rows := make([]proxy.Rule, 0, len(ids))
		for _, id := range ids {
			rule, err := store.Update(ctx, id, proxy.UpdateInput{
				Security: &proxy.SecurityInput{WAFMode: &mode},
			})
			if err != nil {
				return nil, err
			}
			rows = append(rows, rule)
		}
		return rows, nil
	})
}
