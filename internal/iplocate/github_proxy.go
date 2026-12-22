package iplocate

import (
	"context"
	"fmt"

	"github.com/fonu/fonu/internal/settings"
)

func (s *Service) savedGitHubProxy(ctx context.Context) string {
	if s == nil || s.settings == nil {
		return DefaultGitHubProxy
	}
	raw, ok, err := s.settings.GetPresent(ctx, settings.KeyGitHubProxy)
	if err != nil || !ok {
		return DefaultGitHubProxy
	}
	proxy, err := NormalizeGitHubProxy(raw)
	if err != nil {
		return ""
	}
	return proxy
}

func (s *Service) GitHubProxy(ctx context.Context) string {
	return s.savedGitHubProxy(ctx)
}

func (s *Service) SaveGitHubProxy(ctx context.Context, raw string) (string, error) {
	if s == nil || s.settings == nil {
		return "", fmt.Errorf("设置存储未初始化")
	}
	proxy, err := NormalizeGitHubProxy(raw)
	if err != nil {
		return "", err
	}
	if err := s.settings.Set(ctx, settings.KeyGitHubProxy, proxy); err != nil {
		return "", err
	}
	return proxy, nil
}
