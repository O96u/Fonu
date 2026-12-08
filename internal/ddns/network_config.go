package ddns

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fonu/fonu/internal/publicip"
)

const networkConfigKey = "ddns_network_config"

func (s *Service) NetworkConfig(ctx context.Context) (publicip.NetworkConfig, error) {
	cfg := publicip.DefaultNetworkConfig()
	if s.settings == nil {
		return cfg, nil
	}
	raw, err := s.settings.Get(ctx, networkConfigKey)
	if err != nil || raw == "" {
		return cfg, err
	}
	// Existing saved configurations without a strategy remain HTTP-only.
	cfg.IPv4Method, cfg.IPv6Method = "http", "http"
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	cfg = cfg.Normalize()
	return cfg, cfg.Validate()
}

func (s *Service) SaveNetworkConfig(ctx context.Context, cfg publicip.NetworkConfig) error {
	cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	if s.settings == nil {
		return fmt.Errorf("设置存储不可用")
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err:=s.settings.Set(ctx, networkConfigKey, string(raw));err!=nil{return err}
 s.publicIPCache.Invalidate();return nil
}

func(s *Service) ProbePublicIP(ctx context.Context,force bool)publicip.Snapshot{
 cfg,err:=s.NetworkConfig(ctx);if err!=nil{return publicip.Snapshot{Err:err}}
 raw,err:=json.Marshal(cfg);if err!=nil{return publicip.Snapshot{Err:err}}
 return s.publicIPCache.Get(ctx,string(raw),force,func(c context.Context)(string,string,error){return publicip.DetectWithConfig(c,cfg)},func(c context.Context,a,b string)error{
  if s.notify==nil{return nil};err:=s.notify.ObservePublicIPs(c,a,b);if err!=nil{s.logger.Warn("public IP observation failed","error",err.Error())};return err
 })
}
func (s *Service) DetectPublicIP(ctx context.Context) (string, string, error) {
 v:=s.ProbePublicIP(ctx,false);return v.IPv4,v.IPv6,v.Err
}
