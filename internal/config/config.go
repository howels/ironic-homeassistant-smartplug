// Package config loads ironic-redfish-proxy settings from flags and the environment.
// A flag overrides the environment variable of the same setting.
package config

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxDelay = 10 * time.Minute

// Config is the process configuration.
type Config struct {
	ListenHost  string
	ListenPort  int
	Username    string
	Password    string
	SystemID    string
	HostLabel   string
	ExternalURL string
	TLSCertFile string
	TLSKeyFile  string
	// HealthPort is the plaintext /healthz port used when the process terminates TLS.
	// Zero selects 8441.
	HealthPort int

	PowerOnDelay          time.Duration
	ForceOffDelay         time.Duration
	GracefulShutdownDelay time.Duration
	CycleOffDelay         time.Duration
	GracefulRestartDelay  time.Duration

	MQTTEnabled         bool
	MQTTHost            string
	MQTTPort            int
	MQTTUsername        string
	MQTTPassword        string
	MQTTTopicPrefix     string
	MQTTDiscoveryPrefix string
}

var hostLabelPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
var systemIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// Load reads os.Args and the process environment.
func Load() (Config, error) {
	return load(os.Args[1:], os.Getenv, os.Stderr)
}

func load(args []string, getenv func(string) string, usage io.Writer) (Config, error) {
	lookup := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}

	listenPort, err := envInt(getenv, "REDFISH_LISTEN_PORT", 8440)
	if err != nil {
		return Config{}, err
	}
	mqttPort, err := envIntKeys(getenv, 1883, "MQTT_PORT", "MANUAL_REDFISH_MQTT_PORT")
	if err != nil {
		return Config{}, err
	}
	powerOn, err := envDuration(getenv, "REDFISH_POWER_ON_DELAY", 4*time.Second)
	if err != nil {
		return Config{}, err
	}
	forceOff, err := envDuration(getenv, "REDFISH_FORCE_OFF_DELAY", 2*time.Second)
	if err != nil {
		return Config{}, err
	}
	gracefulOff, err := envDuration(getenv, "REDFISH_GRACEFUL_SHUTDOWN_DELAY", 30*time.Second)
	if err != nil {
		return Config{}, err
	}
	cycleOff, err := envDuration(getenv, "REDFISH_CYCLE_OFF_DELAY", 8*time.Second)
	if err != nil {
		return Config{}, err
	}
	gracefulRestart, err := envDuration(getenv, "REDFISH_GRACEFUL_RESTART_DELAY", 20*time.Second)
	if err != nil {
		return Config{}, err
	}
	healthPort, err := envInt(getenv, "REDFISH_HEALTH_PORT", 0)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		ListenHost:            lookup("REDFISH_LISTEN_HOST", "0.0.0.0"),
		ListenPort:            listenPort,
		Username:              lookup("REDFISH_USERNAME", "admin"),
		Password:              lookup("REDFISH_PASSWORD", ""),
		SystemID:              lookup("REDFISH_SYSTEM_ID", "1"),
		HostLabel:             lookup("REDFISH_HOST_LABEL", ""),
		ExternalURL:           lookup("REDFISH_EXTERNAL_URL", ""),
		TLSCertFile:           lookup("REDFISH_TLS_CERT", ""),
		TLSKeyFile:            lookup("REDFISH_TLS_KEY", ""),
		HealthPort:            healthPort,
		PowerOnDelay:          powerOn,
		ForceOffDelay:         forceOff,
		GracefulShutdownDelay: gracefulOff,
		CycleOffDelay:         cycleOff,
		GracefulRestartDelay:  gracefulRestart,
		MQTTEnabled:           envBool(getenv, "MQTT_ENABLED") || envBool(getenv, "MANUAL_REDFISH_MQTT"),
		MQTTHost:              lookup("MQTT_HOST", lookup("MANUAL_REDFISH_MQTT_HOST", "")),
		MQTTPort:              mqttPort,
		MQTTUsername:          lookup("MQTT_USERNAME", lookup("MANUAL_REDFISH_MQTT_USERNAME", "")),
		MQTTPassword:          lookup("MQTT_PASSWORD", lookup("MANUAL_REDFISH_MQTT_PASSWORD", "")),
		MQTTTopicPrefix:       lookup("MQTT_TOPIC_PREFIX", lookup("MANUAL_REDFISH_MQTT_TOPIC_PREFIX", "ironic-redfish")),
		MQTTDiscoveryPrefix:   lookup("MQTT_DISCOVERY_PREFIX", lookup("MANUAL_REDFISH_MQTT_DISCOVERY_PREFIX", "homeassistant")),
	}

	fs := flag.NewFlagSet("ironic-redfish-proxy", flag.ContinueOnError)
	fs.SetOutput(usage)
	fs.StringVar(&cfg.ListenHost, "listen-host", cfg.ListenHost, "HTTP listen address (REDFISH_LISTEN_HOST)")
	fs.IntVar(&cfg.ListenPort, "listen-port", cfg.ListenPort, "HTTP listen port (REDFISH_LISTEN_PORT)")
	fs.StringVar(&cfg.Username, "username", cfg.Username, "Redfish basic-auth username (REDFISH_USERNAME)")
	fs.StringVar(&cfg.Password, "password", cfg.Password, "Redfish basic-auth password (REDFISH_PASSWORD)")
	fs.StringVar(&cfg.SystemID, "system-id", cfg.SystemID, "ComputerSystem ID (REDFISH_SYSTEM_ID)")
	fs.StringVar(&cfg.HostLabel, "host-label", cfg.HostLabel, "DNS label for this host (REDFISH_HOST_LABEL)")
	fs.StringVar(&cfg.ExternalURL, "external-url", cfg.ExternalURL, "Base URL Ironic uses for this proxy (REDFISH_EXTERNAL_URL)")
	fs.StringVar(&cfg.TLSCertFile, "tls-cert", cfg.TLSCertFile, "TLS certificate file (REDFISH_TLS_CERT)")
	fs.StringVar(&cfg.TLSKeyFile, "tls-key", cfg.TLSKeyFile, "TLS private key file (REDFISH_TLS_KEY)")
	fs.IntVar(&cfg.HealthPort, "health-port", cfg.HealthPort, "Plaintext /healthz port used when TLS is enabled (REDFISH_HEALTH_PORT). 0 selects 8441.")
	fs.DurationVar(&cfg.PowerOnDelay, "power-on-delay", cfg.PowerOnDelay, "PoweringOn duration (REDFISH_POWER_ON_DELAY)")
	fs.DurationVar(&cfg.ForceOffDelay, "force-off-delay", cfg.ForceOffDelay, "PoweringOff duration (REDFISH_FORCE_OFF_DELAY)")
	fs.DurationVar(&cfg.GracefulShutdownDelay, "graceful-shutdown-delay", cfg.GracefulShutdownDelay, "Delay before GracefulShutdown removes mains (REDFISH_GRACEFUL_SHUTDOWN_DELAY)")
	fs.DurationVar(&cfg.CycleOffDelay, "cycle-off-delay", cfg.CycleOffDelay, "Off dwell during a power cycle (REDFISH_CYCLE_OFF_DELAY)")
	fs.DurationVar(&cfg.GracefulRestartDelay, "graceful-restart-delay", cfg.GracefulRestartDelay, "Delay before GracefulRestart removes mains (REDFISH_GRACEFUL_RESTART_DELAY)")
	fs.BoolVar(&cfg.MQTTEnabled, "mqtt", cfg.MQTTEnabled, "Enable the Home Assistant MQTT bridge (MQTT_ENABLED)")
	fs.StringVar(&cfg.MQTTHost, "mqtt-host", cfg.MQTTHost, "MQTT broker host (MQTT_HOST)")
	fs.IntVar(&cfg.MQTTPort, "mqtt-port", cfg.MQTTPort, "MQTT broker port (MQTT_PORT)")
	fs.StringVar(&cfg.MQTTUsername, "mqtt-username", cfg.MQTTUsername, "MQTT username (MQTT_USERNAME)")
	fs.StringVar(&cfg.MQTTPassword, "mqtt-password", cfg.MQTTPassword, "MQTT password (MQTT_PASSWORD)")
	fs.StringVar(&cfg.MQTTTopicPrefix, "mqtt-topic-prefix", cfg.MQTTTopicPrefix, "MQTT topic prefix (MQTT_TOPIC_PREFIX)")
	fs.StringVar(&cfg.MQTTDiscoveryPrefix, "mqtt-discovery-prefix", cfg.MQTTDiscoveryPrefix, "Home Assistant discovery prefix (MQTT_DISCOVERY_PREFIX)")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if fs.NArg() != 0 {
		return Config{}, fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	if cfg.TLSCertFile != "" && cfg.HealthPort == 0 {
		cfg.HealthPort = 8441
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.Username == "" {
		return fmt.Errorf("REDFISH_USERNAME is required")
	}
	if strings.ContainsAny(c.Username, ":\r\n") {
		return fmt.Errorf("REDFISH_USERNAME must not contain a colon or a newline")
	}
	if c.Password == "" {
		return fmt.Errorf("REDFISH_PASSWORD is required")
	}
	if strings.ContainsAny(c.Password, "\r\n") {
		return fmt.Errorf("REDFISH_PASSWORD must not contain a newline")
	}
	if !hostLabelPattern.MatchString(c.HostLabel) {
		return fmt.Errorf("REDFISH_HOST_LABEL %q must be a lowercase DNS label", c.HostLabel)
	}
	if !systemIDPattern.MatchString(c.SystemID) {
		return fmt.Errorf("REDFISH_SYSTEM_ID %q must be a single path segment", c.SystemID)
	}
	if c.ListenPort < 1 || c.ListenPort > 65535 {
		return fmt.Errorf("REDFISH_LISTEN_PORT %d is outside 1-65535", c.ListenPort)
	}
	if c.ExternalURL != "" {
		u, err := url.Parse(c.ExternalURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("REDFISH_EXTERNAL_URL %q must be an absolute http or https URL", c.ExternalURL)
		}
	}
	for _, item := range []struct {
		name string
		d    time.Duration
	}{
		{"REDFISH_POWER_ON_DELAY", c.PowerOnDelay},
		{"REDFISH_FORCE_OFF_DELAY", c.ForceOffDelay},
		{"REDFISH_GRACEFUL_SHUTDOWN_DELAY", c.GracefulShutdownDelay},
		{"REDFISH_CYCLE_OFF_DELAY", c.CycleOffDelay},
		{"REDFISH_GRACEFUL_RESTART_DELAY", c.GracefulRestartDelay},
	} {
		if item.d < 0 || item.d > maxDelay {
			return fmt.Errorf("%s must be between 0 and 10m", item.name)
		}
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return fmt.Errorf("REDFISH_TLS_CERT and REDFISH_TLS_KEY must be set together")
	}
	if c.TLSCertFile != "" {
		if _, err := os.Stat(c.TLSCertFile); err != nil {
			return fmt.Errorf("REDFISH_TLS_CERT: %w", err)
		}
		if _, err := os.Stat(c.TLSKeyFile); err != nil {
			return fmt.Errorf("REDFISH_TLS_KEY: %w", err)
		}
		if c.HealthPort < 1 || c.HealthPort > 65535 {
			return fmt.Errorf("REDFISH_HEALTH_PORT %d is outside 1-65535", c.HealthPort)
		}
		if c.HealthPort == c.ListenPort {
			return fmt.Errorf("REDFISH_HEALTH_PORT must differ from REDFISH_LISTEN_PORT")
		}
	}
	if c.MQTTEnabled {
		if c.MQTTHost == "" {
			return fmt.Errorf("MQTT_HOST is required when MQTT is enabled")
		}
		if c.MQTTPort < 1 || c.MQTTPort > 65535 {
			return fmt.Errorf("MQTT_PORT %d is outside 1-65535", c.MQTTPort)
		}
	}
	return nil
}

// ListenAddr is the address passed to the Redfish http.Server.
func (c Config) ListenAddr() string {
	return net.JoinHostPort(c.ListenHost, strconv.Itoa(c.ListenPort))
}

// HealthAddr is the plaintext /healthz address used when the process terminates TLS.
func (c Config) HealthAddr() string {
	return net.JoinHostPort(c.ListenHost, strconv.Itoa(c.HealthPort))
}

func envInt(getenv func(string) string, key string, fallback int) (int, error) {
	v := getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func envIntKeys(getenv func(string) string, fallback int, keys ...string) (int, error) {
	for _, key := range keys {
		if getenv(key) != "" {
			return envInt(getenv, key, fallback)
		}
	}
	return fallback, nil
}

func envDuration(getenv func(string) string, key string, fallback time.Duration) (time.Duration, error) {
	v := getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		seconds, err2 := strconv.Atoi(v)
		if err2 != nil {
			return 0, fmt.Errorf("%s: %w", key, err)
		}
		return time.Duration(seconds) * time.Second, nil
	}
	return d, nil
}

func envBool(getenv func(string) string, key string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
