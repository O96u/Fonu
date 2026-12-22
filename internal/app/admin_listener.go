package app

import (
	"net"

	"github.com/fonu/fonu/internal/config"
)

// listenAdmin controls only the management HTTP(S) socket. The proxy gateway
// owns its listeners independently.
func listenAdmin(cfg config.Config) (net.Listener, error) {
	network := "tcp4"
	if cfg.AdminIPv6 {
		network = "tcp"
	}
	return net.Listen(network, cfg.ListenAddr)
}
