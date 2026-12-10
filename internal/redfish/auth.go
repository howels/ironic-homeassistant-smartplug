package redfish

import (
	"crypto/subtle"
	"net/http"
)

// BasicAuthMiddleware applies Redfish authentication.
// Discovery GETs are public. Other methods require HTTP Basic authentication.
func BasicAuthMiddleware(username, password string, next http.Handler) http.Handler {
	userBytes := []byte(username)
	passBytes := []byte(password)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicRead(r.Method, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		user, pass, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(user), userBytes) != 1 || subtle.ConstantTimeCompare([]byte(pass), passBytes) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="Redfish"`)
			writeRedfishError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}
