package redfish

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenStackProfileDiscoveryPaths(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	paths := []string{
		"/redfish",
		"/redfish/v1/",
		"/redfish/v1/SessionService",
		"/redfish/v1/SessionService/Sessions",
		"/redfish/v1/Systems",
		"/redfish/v1/Systems/1",
		"/redfish/v1/Managers",
		"/redfish/v1/Managers/1",
		"/redfish/v1/Chassis",
		"/redfish/v1/Chassis/1",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if path == "/redfish" {
				if rec.Code != http.StatusTemporaryRedirect {
					t.Fatalf("status = %d", rec.Code)
				}
				return
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if got := rec.Header().Get("OData-Version"); got != "4.0" {
				t.Fatalf("OData-Version = %q", got)
			}
		})
	}
}

func TestComputerSystemOpenStackProfileFields(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/redfish/v1/Systems/1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"PowerState", "Boot", "Links", "Actions"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("missing %q", key)
		}
	}
	links := body["Links"].(map[string]any)
	for _, key := range []string{"Chassis", "ManagedBy"} {
		if _, ok := links[key]; !ok {
			t.Fatalf("Links missing %q", key)
		}
	}
	actions := body["Actions"].(map[string]any)
	reset := actions["#ComputerSystem.Reset"].(map[string]any)
	if reset["target"] == nil {
		t.Fatal("missing reset target")
	}
}

func TestSessionServiceDisabled(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/redfish/v1/SessionService", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if enabled, _ := body["ServiceEnabled"].(bool); enabled {
		t.Fatal("SessionService should be disabled")
	}

	req = httptest.NewRequest(http.MethodPost, "/redfish/v1/SessionService/Sessions", nil)
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}
