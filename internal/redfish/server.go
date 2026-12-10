// Package redfish serves the OpenStack Ironic Redfish power subset.
package redfish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/identity"
	"github.com/howels/ironic-homeassistant-smart-plug/internal/state"
)

const maxJSONBody = 64 << 10

var (
	bootTargets = []string{"None", "Pxe", "Hdd", "Cd", "Usb", "BiosSetup", "UefiHttp"}
	bootModes   = []string{"UEFI", "Legacy"}
	bootEnabled = []string{"Disabled", "Once", "Continuous"}
	resetTypes  = []string{
		"On",
		"ForceOn",
		"ForceOff",
		"GracefulShutdown",
		"GracefulRestart",
		"ForceRestart",
		"PowerCycle",
	}
)

// Server is the Redfish HTTP handler for one host.
type Server struct {
	systemID string
	machine  *state.Machine
	version  string
	logger   *slog.Logger
}

// New returns a Server that reads and updates machine.
func New(systemID string, machine *state.Machine, version string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if version == "" {
		version = "dev"
	}
	return &Server{
		systemID: systemID,
		machine:  machine,
		version:  version,
		logger:   logger,
	}
}

// Handler is the Redfish mux, with HEAD served as GET.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /redfish", s.handleRedfishEntry)
	mux.HandleFunc("GET /redfish/v1", s.handleServiceRoot)
	mux.HandleFunc("GET /redfish/v1/", s.handleServiceRoot)
	mux.HandleFunc("GET /redfish/v1/SessionService", s.handleSessionService)
	mux.HandleFunc("GET /redfish/v1/SessionService/Sessions", s.handleSessionCollection)
	mux.HandleFunc("POST /redfish/v1/SessionService/Sessions", s.handleSessionCreate)
	mux.HandleFunc("GET /redfish/v1/Systems", s.handleSystemsCollection)
	mux.HandleFunc("GET /redfish/v1/Systems/{id}", s.handleGetSystem)
	mux.HandleFunc("PATCH /redfish/v1/Systems/{id}", s.handlePatchSystem)
	mux.HandleFunc("GET /redfish/v1/Managers", s.handleManagersCollection)
	mux.HandleFunc("GET /redfish/v1/Managers/{id}", s.handleGetManager)
	mux.HandleFunc("GET /redfish/v1/Chassis", s.handleChassisCollection)
	mux.HandleFunc("GET /redfish/v1/Chassis/{id}", s.handleGetChassis)
	mux.HandleFunc("POST /redfish/v1/Systems/{id}/Actions/ComputerSystem.Reset", s.handleReset)
	return headAsGet(mux)
}

func (s *Server) systemPath() string {
	return fmt.Sprintf("/redfish/v1/Systems/%s", s.systemID)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.writeProbe(w)
}

// HealthHandler serves plaintext /healthz when the process terminates TLS.
// The handler reads the state machine, so a stuck machine lock fails the probe.
// Other paths are not the Redfish API.
func (s *Server) HealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		s.writeProbe(w)
	})
}

func (s *Server) writeProbe(w http.ResponseWriter) {
	_ = s.machine.Snapshot()
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

func (s *Server) handleRedfishEntry(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/redfish" {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/redfish/v1/", http.StatusTemporaryRedirect)
}

func (s *Server) handleServiceRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/redfish/v1/" && r.URL.Path != "/redfish/v1" {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":      "/redfish/v1/",
		"@odata.type":    "#ServiceRoot.v1_16_0.ServiceRoot",
		"Id":             "RootService",
		"Name":           "Ironic Redfish Proxy",
		"RedfishVersion": redfishVersion,
		"Systems":        odataLink("/redfish/v1/Systems"),
		"SessionService": odataLink("/redfish/v1/SessionService"),
		"Managers":       odataLink("/redfish/v1/Managers"),
		"Chassis":        odataLink("/redfish/v1/Chassis"),
	})
}

func (s *Server) handleSessionService(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":      "/redfish/v1/SessionService",
		"@odata.type":    "#SessionService.v1_2_0.SessionService",
		"Id":             "SessionService",
		"Name":           "Session Service",
		"ServiceEnabled": false,
		"Sessions":       odataLink("/redfish/v1/SessionService/Sessions"),
	})
}

func (s *Server) handleSessionCollection(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":           "/redfish/v1/SessionService/Sessions",
		"@odata.type":         "#SessionCollection.SessionCollection",
		"Name":                "Session Collection",
		"Members":             []map[string]string{},
		"Members@odata.count": 0,
	})
}

func (s *Server) handleSessionCreate(w http.ResponseWriter, _ *http.Request) {
	writeRedfishError(w, http.StatusBadRequest, "SessionService is disabled; use HTTP Basic authentication")
}

func (s *Server) handleSystemsCollection(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":   "/redfish/v1/Systems",
		"@odata.type": "#ComputerSystemCollection.ComputerSystemCollection",
		"Name":        "Computer System Collection",
		"Members": []map[string]string{
			odataLink(s.systemPath()),
		},
		"Members@odata.count": 1,
	})
}

func (s *Server) systemIDFrom(r *http.Request) (string, bool) {
	id := strings.TrimSuffix(r.PathValue("id"), "/")
	return id, id == s.systemID
}

func (s *Server) handleGetSystem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.systemIDFrom(r); !ok {
		writeRedfishError(w, http.StatusNotFound, "Resource not found")
		return
	}
	writeJSON(w, http.StatusOK, s.systemResource())
}

type bootPatch struct {
	Enabled *string `json:"BootSourceOverrideEnabled"`
	Mode    *string `json:"BootSourceOverrideMode"`
	Target  *string `json:"BootSourceOverrideTarget"`
}

type patchSystemBody struct {
	Boot *bootPatch `json:"Boot"`
}

func (s *Server) handlePatchSystem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.systemIDFrom(r); !ok {
		writeRedfishError(w, http.StatusNotFound, "Resource not found")
		return
	}
	var body patchSystemBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeRedfishError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	if body.Boot == nil || (body.Boot.Enabled == nil && body.Boot.Mode == nil && body.Boot.Target == nil) {
		writeRedfishError(w, http.StatusBadRequest, "Boot property is required")
		return
	}
	boot, err := s.machine.SetBoot(body.Boot.Enabled, body.Boot.Mode, body.Boot.Target)
	if err != nil {
		writeRedfishError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logger.Info("redfish boot override stored",
		"enabled", boot.Enabled,
		"mode", boot.Mode,
		"target", boot.Target,
	)
	writeJSON(w, http.StatusOK, s.systemResource())
}

func (s *Server) handleManagersCollection(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":   "/redfish/v1/Managers",
		"@odata.type": "#ManagerCollection.ManagerCollection",
		"Name":        "Manager Collection",
		"Members": []map[string]string{
			odataLink(fmt.Sprintf("/redfish/v1/Managers/%s", managerID)),
		},
		"Members@odata.count": 1,
	})
}

func (s *Server) handleGetManager(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("id") != managerID {
		writeRedfishError(w, http.StatusNotFound, "Resource not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":       fmt.Sprintf("/redfish/v1/Managers/%s", managerID),
		"@odata.type":     "#Manager.v1_20_0.Manager",
		"Id":              managerID,
		"Name":            "BMC",
		"ManagerType":     "BMC",
		"FirmwareVersion": s.version,
		"Status": map[string]string{
			"State":  "Enabled",
			"Health": "OK",
		},
	})
}

func (s *Server) handleChassisCollection(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":   "/redfish/v1/Chassis",
		"@odata.type": "#ChassisCollection.ChassisCollection",
		"Name":        "Chassis Collection",
		"Members": []map[string]string{
			odataLink(fmt.Sprintf("/redfish/v1/Chassis/%s", chassisID)),
		},
		"Members@odata.count": 1,
	})
}

func (s *Server) handleGetChassis(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("id") != chassisID {
		writeRedfishError(w, http.StatusNotFound, "Resource not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"@odata.id":   fmt.Sprintf("/redfish/v1/Chassis/%s", chassisID),
		"@odata.type": "#Chassis.v1_25_0.Chassis",
		"Id":          chassisID,
		"Name":        fmt.Sprintf("Chassis %s", s.machine.HostLabel()),
		"Status": map[string]string{
			"State":  "Enabled",
			"Health": "OK",
		},
	})
}

func (s *Server) systemResource() map[string]any {
	snap := s.machine.Snapshot()
	systemPath := s.systemPath()
	return map[string]any{
		"@odata.id":    systemPath,
		"@odata.type":  "#ComputerSystem.v1_22_0.ComputerSystem",
		"Id":           s.systemID,
		"Name":         fmt.Sprintf("Ironic Redfish %s", snap.HostLabel),
		"SystemType":   "Physical",
		"Manufacturer": Manufacturer,
		"Model":        Model,
		"PowerState":   snap.PowerState,
		"Boot": map[string]any{
			"BootSourceOverrideEnabled":                         snap.Boot.Enabled,
			"BootSourceOverrideMode":                            snap.Boot.Mode,
			"BootSourceOverrideTarget":                          snap.Boot.Target,
			"BootSourceOverrideEnabled@Redfish.AllowableValues": bootEnabled,
			"BootSourceOverrideMode@Redfish.AllowableValues":    bootModes,
			"BootSourceOverrideTarget@Redfish.AllowableValues":  bootTargets,
		},
		"Links": map[string]any{
			"Chassis": []map[string]string{
				odataLink(fmt.Sprintf("/redfish/v1/Chassis/%s", chassisID)),
			},
			"ManagedBy": []map[string]string{
				odataLink(fmt.Sprintf("/redfish/v1/Managers/%s", managerID)),
			},
		},
		"Status": map[string]string{
			"State":  "Enabled",
			"Health": "OK",
		},
		"Actions": map[string]any{
			"#ComputerSystem.Reset": map[string]any{
				"target":                            systemPath + "/Actions/ComputerSystem.Reset",
				"ResetType@Redfish.AllowableValues": resetTypes,
			},
		},
	}
}

// Manufacturer and Model are reported on the ComputerSystem so the resource
// identifies this proxy. They are the MQTT device manufacturer and model.
const (
	Manufacturer = identity.Manufacturer
	Model        = identity.Model
)

type resetBody struct {
	ResetType string `json:"ResetType"`
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.systemIDFrom(r); !ok {
		writeRedfishError(w, http.StatusNotFound, "Resource not found")
		return
	}
	var body resetBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeRedfishError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}
	body.ResetType = strings.TrimSpace(body.ResetType)
	if body.ResetType == "" {
		writeRedfishError(w, http.StatusBadRequest, "ResetType is required")
		return
	}
	result, err := s.machine.Apply(body.ResetType)
	if err != nil {
		writeRedfishError(w, http.StatusBadRequest, err.Error())
		return
	}
	snap := s.machine.Snapshot()
	s.logger.Info("redfish reset accepted",
		"reset_type", body.ResetType,
		"power_state", snap.PowerState,
		"plug_on", snap.PlugOn,
		"noop", result.NoOp,
		"in_progress", result.InProgress,
	)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dest); err != nil {
		return err
	}
	// A second value after the first object is rejected. Whitespace is io.EOF.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("OData-Version", "4.0")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRedfishError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    fmt.Sprintf("Base.1.0.%s", strings.ReplaceAll(http.StatusText(status), " ", "")),
			"message": message,
			"@Message.ExtendedInfo": []map[string]string{
				{"Message": message},
			},
		},
	})
}
