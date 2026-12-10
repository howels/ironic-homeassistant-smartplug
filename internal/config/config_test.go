package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func envWith(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestLoadRequiresPasswordAndHostLabel(t *testing.T) {
	_, err := load(nil, envWith(nil), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "REDFISH_PASSWORD") {
		t.Fatalf("got %v", err)
	}

	_, err = load(nil, envWith(map[string]string{"REDFISH_PASSWORD": "secret"}), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "REDFISH_HOST_LABEL") {
		t.Fatalf("got %v", err)
	}
}

func TestLoadDefaultsAndFlagOverride(t *testing.T) {
	cfg, err := load(
		[]string{"--host-label", "host-b", "--listen-port", "9440"},
		envWith(map[string]string{
			"REDFISH_PASSWORD":   "secret",
			"REDFISH_HOST_LABEL": "host-a",
		}),
		io.Discard,
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HostLabel != "host-b" || cfg.ListenPort != 9440 {
		t.Fatalf("%+v", cfg)
	}
	if cfg.Username != "admin" || cfg.SystemID != "1" {
		t.Fatalf("%+v", cfg)
	}
	if cfg.PowerOnDelay != 4*time.Second || cfg.CycleOffDelay != 8*time.Second || cfg.GracefulShutdownDelay != 30*time.Second {
		t.Fatalf("timings = %+v", cfg)
	}
	if cfg.MQTTTopicPrefix != "ironic-redfish" || cfg.MQTTDiscoveryPrefix != "homeassistant" {
		t.Fatalf("mqtt prefixes = %s %s", cfg.MQTTTopicPrefix, cfg.MQTTDiscoveryPrefix)
	}
	if cfg.ListenAddr() != "0.0.0.0:9440" {
		t.Fatal(cfg.ListenAddr())
	}
	if cfg.HealthPort != 0 {
		t.Fatalf("health port = %d", cfg.HealthPort)
	}
}

func TestLoadTLSSelectsHealthPort(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "tls.crt")
	key := filepath.Join(dir, "tls.key")
	if err := os.WriteFile(cert, []byte("cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := map[string]string{
		"REDFISH_PASSWORD":   "secret",
		"REDFISH_HOST_LABEL": "host-a",
		"REDFISH_TLS_CERT":   cert,
		"REDFISH_TLS_KEY":    key,
	}
	cfg, err := load(nil, envWith(base), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HealthPort != 8441 || cfg.HealthAddr() != "0.0.0.0:8441" {
		t.Fatalf("%+v", cfg)
	}

	same := map[string]string{}
	for k, v := range base {
		same[k] = v
	}
	same["REDFISH_HEALTH_PORT"] = "8440"
	if _, err := load(nil, envWith(same), io.Discard); err == nil {
		t.Fatal("expected health port to differ from the listen port")
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	base := map[string]string{
		"REDFISH_PASSWORD":   "secret",
		"REDFISH_HOST_LABEL": "host-a",
	}
	cases := []map[string]string{
		{"REDFISH_HOST_LABEL": "Desktop-A"},
		{"REDFISH_HOST_LABEL": "host_a"},
		{"REDFISH_EXTERNAL_URL": "ftp://host-a.example"},
		{"REDFISH_POWER_ON_DELAY": "nope"},
		{"REDFISH_POWER_ON_DELAY": "11m"},
		{"MQTT_ENABLED": "true"},
		{"MANUAL_REDFISH_MQTT_PORT": "nope"},
		{"REDFISH_TLS_CERT": "/tmp/does-not-exist-cert"},
	}
	for _, extra := range cases {
		env := map[string]string{}
		for k, v := range base {
			env[k] = v
		}
		for k, v := range extra {
			env[k] = v
		}
		if _, err := load(nil, envWith(env), io.Discard); err == nil {
			t.Fatalf("expected error for %v", extra)
		}
	}
}

func TestLoadMQTTLegacyEnv(t *testing.T) {
	cfg, err := load(nil, envWith(map[string]string{
		"REDFISH_PASSWORD":         "secret",
		"REDFISH_HOST_LABEL":       "host-a",
		"MANUAL_REDFISH_MQTT":      "true",
		"MANUAL_REDFISH_MQTT_HOST": "broker.example",
		"MANUAL_REDFISH_MQTT_PORT": "1884",
		"REDFISH_EXTERNAL_URL":     "http://host-a.example/redfish/v1/Systems/1",
	}), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.MQTTEnabled || cfg.MQTTHost != "broker.example" || cfg.MQTTPort != 1884 {
		t.Fatalf("%+v", cfg)
	}
}

func TestLoadRejectsUnexpectedArgs(t *testing.T) {
	_, err := load(
		[]string{"extra"},
		envWith(map[string]string{"REDFISH_PASSWORD": "secret", "REDFISH_HOST_LABEL": "host-a"}),
		io.Discard,
	)
	if err == nil {
		t.Fatal("expected error")
	}
}
