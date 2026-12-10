package redfish

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsPublicRead(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   bool
	}{
		{http.MethodGet, "/healthz", true},
		{http.MethodGet, "/redfish", true},
		{http.MethodGet, "/redfish/v1/", true},
		{http.MethodGet, "/redfish/v1/SessionService", true},
		{http.MethodGet, "/redfish/v1/Systems/1", true},
		{http.MethodHead, "/redfish/v1/Systems/1", true},
		{http.MethodGet, "/redfish/v1/Managers/1", true},
		{http.MethodGet, "/redfish/v1/Chassis/1", true},
		{http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", false},
		{http.MethodPatch, "/redfish/v1/Systems/1", false},
		{http.MethodGet, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", false},
		{http.MethodPost, "/redfish/v1/", false},
	}
	for _, tc := range tests {
		if got := isPublicRead(tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s: got %v want %v", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestBasicAuthMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := BasicAuthMiddleware("admin", "secret", next)

	req := httptest.NewRequest(http.MethodGet, "/redfish/v1/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("anonymous GET status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous POST status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", nil)
	req.SetBasicAuth("admin", "wrong")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad password status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", nil)
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("good password status = %d", rec.Code)
	}
}
