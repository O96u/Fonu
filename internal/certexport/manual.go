//go:build fnstore

package certexport

import (
 "context"
 "errors"
 "log/slog"

 "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/config"
)

// Keep the common application wiring without linking deployment transports or hooks.
type Service struct{}

func New(config.Config, *certificate.Store, *slog.Logger) *Service { return &Service{} }

func (*Service) SyncRenewalChannel(context.Context, string, string) error {
 return errors.New("商店版仅支持手动下载证书")
}
