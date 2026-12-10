package redfish

import (
	"net/http"
	"strings"
)

const (
	redfishVersion = "1.15.0"
	managerID      = "1"
	chassisID      = "1"
)

// isPublicRead reports whether Redfish allows this request without authentication.
// Service-root and discovery GETs are public so Ironic redfish_auth_type=auto can probe.
// Mutating calls require HTTP Basic authentication.
func isPublicRead(method, path string) bool {
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	switch path {
	case "/healthz", "/redfish", "/redfish/v1", "/redfish/v1/":
		return true
	case "/redfish/v1/SessionService", "/redfish/v1/SessionService/Sessions":
		return true
	case "/redfish/v1/Systems", "/redfish/v1/Managers", "/redfish/v1/Chassis":
		return true
	}
	if strings.HasPrefix(path, "/redfish/v1/Systems/") && !strings.Contains(path, "/Actions/") {
		return true
	}
	if strings.HasPrefix(path, "/redfish/v1/Managers/") {
		return true
	}
	if strings.HasPrefix(path, "/redfish/v1/Chassis/") {
		return true
	}
	return false
}

func odataLink(path string) map[string]string {
	return map[string]string{"@odata.id": path}
}

func headAsGet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			clone := r.Clone(r.Context())
			clone.Method = http.MethodGet
			next.ServeHTTP(w, clone)
			return
		}
		next.ServeHTTP(w, r)
	})
}
