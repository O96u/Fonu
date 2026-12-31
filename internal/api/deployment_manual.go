//go:build fnstore

package api

import "net/http"

func (r *Router) registerDeploymentRoutes(protect func(string, http.HandlerFunc)) {}
