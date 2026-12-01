package service

import (
	"context"
	"fmt"

	"github.com/fonu/fonu/internal/proxy"
)

// UpdateWAFModes applies all selected services in one transaction and publishes
// one validated gateway snapshot. Unrelated security settings are preserved.
func (s *ProxyService) UpdateWAFModes(ctx context.Context, ids []int64, mode string) ([]proxy.Rule, error) {
	return s.UpdateWAFPolicies(ctx, ids, &mode, nil)
}

// UpdateWAFPolicies changes only supplied fields, including an empty profile ID
// for inheritance. All selected rules are validated and published atomically.
func (s *ProxyService) UpdateWAFPolicies(ctx context.Context, ids []int64, mode, profileID *string) ([]proxy.Rule, error) {
 return s.UpdateWAFPoliciesAndWhitelist(ctx,ids,mode,profileID,nil,nil)
}

// A non-nil whitelist replaces the service list, including explicit clearing.
// All selected services are committed in the same gateway publication.
func (s *ProxyService) UpdateWAFPoliciesAndWhitelist(ctx context.Context, ids []int64, mode, profileID *string, whitelist *[]string, whitelistWAF *string) ([]proxy.Rule, error) {
	if len(ids) == 0 || len(ids) > 100 || (mode == nil && profileID == nil && whitelist==nil && whitelistWAF==nil) {
		return nil, fmt.Errorf("请选择 1–100 个服务及有效防护模式")
	}
	if mode != nil {
		if *mode == "" { return nil, fmt.Errorf("防护模式无效") }
		if err := proxy.ValidateWAFMode(*mode, true); err != nil { return nil, err }
	}
	if profileID != nil {
		if err := proxy.ValidateWAFProfileID(*profileID); err != nil { return nil, err }
	}
 if whitelistWAF!=nil{if err:=proxy.ValidateWhitelistWAF(*whitelistWAF,true);err!=nil{return nil,err}}
 var list []string;if whitelist!=nil{list=append([]string{},(*whitelist)...)}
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
				Security: &proxy.SecurityInput{WAFMode: mode, WAFProfileID: profileID,IPWhitelist:list,IPWhitelistWAF:whitelistWAF},
			})
			if err != nil {
				return nil, err
			}
			rows = append(rows, rule)
		}
		return rows, nil
	})
}
