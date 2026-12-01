package service

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/iplocate"

	"github.com/fonu/fonu/internal/chinacidr"
 "github.com/fonu/fonu/internal/proxytrust"
	"github.com/fonu/fonu/internal/settings"
)

type gatewayOptions struct{
 TrustedProxy proxytrust.TrustedProxyConfig
 GlobalIPBlacklist,GlobalIPWhitelist []string
 GlobalWhitelistWAF string
 ChinaCIDRPathOverride string
 GlobalCustomMode string
 WAFProfilesRaw string
 WAFProfilesError error
 GlobalRegion proxy.RegionPolicy
 GlobalRegionError error
 RegionContext context.Context
 RegionSources *[2]iplocate.PolicySource
 RemoteDataset *iplocate.RemoteDataset
 RemoteDatasetOverride bool
}

func (s *ProxyService) loadGatewayOptions(ctx context.Context) gatewayOptions {
	opts := gatewayOptions{RegionContext:ctx}
	opts.WAFProfilesRaw,opts.WAFProfilesError=readWAFProfilesRaw(ctx,s.db,proxy.WAFProfileKey)
	if s.settings == nil {
		return opts
	}
	opts.GlobalCustomMode, _ = s.settings.Get(ctx, settings.KeyLegacyGlobalConfigMode)
 regionRaw,regionErr:=s.settings.Get(ctx,settings.KeyGlobalRegionPolicy);if regionErr!=nil{opts.GlobalRegionError=regionErr}else{opts.GlobalRegion,opts.GlobalRegionError=proxy.ParseGlobalRegionPolicy(regionRaw)}
	raw, err := s.settings.Get(ctx, settings.KeyTrustedProxy)
	if err == nil {
		opts.TrustedProxy = proxytrust.ParseTrustedProxyJSON(raw)
	}
	blRaw, err := s.settings.Get(ctx, settings.KeyGlobalIPBlacklist)
	if err == nil {
		opts.GlobalIPBlacklist = chinacidr.ParseGlobalIPList(blRaw)
	}
 opts.GlobalWhitelistWAF,_=s.settings.Get(ctx,settings.KeyGlobalWhitelistWAF)
	wlRaw, err := s.settings.Get(ctx, settings.KeyGlobalIPWhitelist)
	if err == nil {
		opts.GlobalIPWhitelist = chinacidr.ParseGlobalIPList(wlRaw)
	}
	return opts
}

 // SaveSettingsWithPublication commits global policy changes together with
 // the candidate native gateway snapshot, rather than storing a rejected policy.
func (s *ProxyService) SaveSettingsWithPublication(ctx context.Context, values map[string]string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return s.saveSettingsWithPublicationLocked(ctx, values)
}

// Caller holds applyMu; read-modify-write actions must share this lock.
func (s *ProxyService) saveSettingsWithPublicationLocked(ctx context.Context, values map[string]string) error {
	var trusted *proxytrust.TrustedProxyConfig
	if raw,ok:=values[settings.KeyTrustedProxy];ok {
		var cfg proxytrust.TrustedProxyConfig
		if raw!="" {
			if err:=json.Unmarshal([]byte(raw),&cfg);err!=nil{return err}
		}
		trusted=&cfg
	}
	_,err:=mutateProxyWithOptions(ctx,s,func(_ *proxy.Store,tx *sql.Tx)(struct{},error){
		for key,value:=range values{
			if _,err:=tx.ExecContext(ctx,`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,key,value);err!=nil{return struct{}{},err}
		}
		return struct{}{},nil
	},func(opts *gatewayOptions){
		if trusted!=nil{opts.TrustedProxy=*trusted}
		if raw,ok:=values[settings.KeyGlobalIPBlacklist];ok{opts.GlobalIPBlacklist=chinacidr.ParseGlobalIPList(raw)}
		if raw,ok:=values[settings.KeyGlobalIPWhitelist];ok{opts.GlobalIPWhitelist=chinacidr.ParseGlobalIPList(raw)}
  if raw,ok:=values[settings.KeyGlobalWhitelistWAF];ok{opts.GlobalWhitelistWAF=raw}
  if raw,ok:=values[settings.KeyGlobalRegionPolicy];ok{opts.GlobalRegion,opts.GlobalRegionError=proxy.ParseGlobalRegionPolicy(raw)}
	})
	return err
}
