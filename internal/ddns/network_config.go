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
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return cfg, err
	}
	return cfg, cfg.Validate()
}

func (s *Service) SaveNetworkConfig(ctx context.Context, cfg publicip.NetworkConfig) error {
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
	return s.settings.Set(ctx, networkConfigKey, string(raw))
}

func (s *Service) DetectPublicIP(ctx context.Context) (string, string, error) {
	cfg, err := s.NetworkConfig(ctx)
	if err != nil {
		return "", "", err
	}
	return publicip.DetectWithConfig(ctx, cfg)
}
