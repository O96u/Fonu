package api

import (
	"net/http"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/version"
)

type versionResponse struct {
	Version           string `json:"version"`
	GatewayHTTPPort     int    `json:"gateway_http_port"`
	GatewayHTTPSPort    int    `json:"gateway_https_port"`
}

func Version(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, versionResponse{
			Version:        version.Version,
			GatewayHTTPPort:  cfg.GatewayDefaultHTTPPort,
			GatewayHTTPSPort: cfg.GatewayDefaultHTTPSPort,
		})
	}
}
