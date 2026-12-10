package redfish

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/state"
)

func newTestServer(t *testing.T) (*Server, *state.Machine, *state.FakeClock, http.Handler) {
	t.Helper()
	clk := state.NewFakeClock(time.Unix(0, 0).UTC())
	timings := state.DefaultTimings()
	machine := state.New(state.Options{HostLabel: "host-a", Timings: &timings, Clock: clk})
	srv := New("1", machine, "test", nil)
	return srv, machine, clk, BasicAuthMiddleware("admin", "secret", srv.Handler())
}

func TestServiceRootAndSystem(t *testing.T) {
	_, _, _, handler := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/redfish/v1/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("service root status = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(rec.Header().Get("Cache-Control"))
	}

	req = httptest.NewRequest(http.MethodGet, "/redfish/v1/Systems/1", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("system status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["PowerState"] != "Off" {
		t.Fatalf("PowerState = %v", body["PowerState"])
	}
	if body["Manufacturer"] != Manufacturer || body["Model"] != Model {
		t.Fatalf("identity = %v %v", body["Manufacturer"], body["Model"])
	}
	boot := body["Boot"].(map[string]any)
	if boot["BootSourceOverrideMode"] != "UEFI" {
		t.Fatalf("boot = %#v", boot)
	}
	targets := boot["BootSourceOverrideTarget@Redfish.AllowableValues"].([]any)
	found := false
	for _, target := range targets {
		if target == "Pxe" {
			found = true
		}
	}
	if !found {
		t.Fatal("Pxe not allowable")
	}
}

func TestResetOnEntersPoweringOn(t *testing.T) {
	_, machine, clk, handler := newTestServer(t)
	body := []byte(`{"ResetType":"On"}`)
	req := httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", bytes.NewReader(body))
	req.SetBasicAuth("admin", "secret")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if machine.Snapshot().PowerState != state.PoweringOn || !machine.Snapshot().PlugOn {
		t.Fatalf("%+v", machine.Snapshot())
	}
	clk.Advance(4 * time.Second)

	req = httptest.NewRequest(http.MethodGet, "/redfish/v1/Systems/1", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["PowerState"] != "On" {
		t.Fatalf("PowerState = %v", got["PowerState"])
	}
}

func TestForceRestartWhileOnCycles(t *testing.T) {
	_, machine, clk, handler := newTestServer(t)
	if _, err := machine.Apply("On"); err != nil {
		t.Fatal(err)
	}
	clk.Advance(4 * time.Second)

	body := []byte(`{"ResetType":"ForceRestart"}`)
	req := httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", bytes.NewReader(body))
	req.SetBasicAuth("admin", "secret")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	snap := machine.Snapshot()
	if snap.PowerState != state.PowerOff || snap.PlugOn {
		t.Fatalf("restart did not cycle: %+v", snap)
	}
}

func TestResetRequiresAuthAndRejectsUnknownType(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", bytes.NewReader([]byte(`{"ResetType":"On"}`)))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", bytes.NewReader([]byte(`{"ResetType":"Nmi"}`)))
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestPatchBootOverride(t *testing.T) {
	_, machine, _, handler := newTestServer(t)
	body := []byte(`{"Boot":{"BootSourceOverrideTarget":"Pxe","BootSourceOverrideEnabled":"Once","BootSourceOverrideMode":"UEFI"}}`)
	req := httptest.NewRequest(http.MethodPatch, "/redfish/v1/Systems/1", bytes.NewReader(body))
	req.SetBasicAuth("admin", "secret")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	boot := machine.Snapshot().Boot
	if boot.Target != "Pxe" || boot.Enabled != "Once" || boot.Mode != "UEFI" {
		t.Fatalf("%+v", boot)
	}

	req = httptest.NewRequest(http.MethodPatch, "/redfish/v1/Systems/1", bytes.NewReader([]byte(`{"Boot":{"BootSourceOverrideMode":"Sideways"}}`)))
	req.SetBasicAuth("admin", "secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	if machine.Snapshot().Boot.Mode != "UEFI" {
		t.Fatal("invalid mode stored")
	}
}

func TestHeadUsesGet(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodHead, "/redfish/v1/Systems/1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Fatal("expected encoded body; net/http strips it for a real HEAD")
	}
	_, _ = io.Copy(io.Discard, rec.Body)
}

func TestHealthz(t *testing.T) {
	_, _, _, handler := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte("ok")) {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
}

func TestPlaintextHealthIsNotTheRedfishAPI(t *testing.T) {
	srv, _, _, _ := newTestServer(t)
	health := srv.HealthHandler()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	health.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/redfish/v1/Systems/1", nil)
	rec = httptest.NewRecorder()
	health.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestResetRejectsTrailingJSON(t *testing.T) {
	_, machine, _, handler := newTestServer(t)
	body := []byte(`{"ResetType":"On"}{"ResetType":"ForceOff"}`)
	req := httptest.NewRequest(http.MethodPost, "/redfish/v1/Systems/1/Actions/ComputerSystem.Reset", bytes.NewReader(body))
	req.SetBasicAuth("admin", "secret")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if machine.Snapshot().PowerState != state.PowerOff || machine.Snapshot().Commanded {
		t.Fatalf("trailing JSON changed state: %+v", machine.Snapshot())
	}
}
