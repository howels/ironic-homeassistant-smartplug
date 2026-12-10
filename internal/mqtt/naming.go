// Package mqtt publishes the proxy as a Home Assistant MQTT device.
package mqtt

import (
	"strings"

	"github.com/howels/ironic-homeassistant-smart-plug/internal/identity"
)

const (
	// Manufacturer is the Home Assistant device manufacturer.
	// Blueprints select devices with this value.
	Manufacturer = identity.Manufacturer
	// Model is the Home Assistant device model.
	// Blueprints select devices with this value.
	Model = identity.Model

	switchOn  = "ON"
	switchOff = "OFF"
	online    = "online"
	offline   = "offline"
)

// Names are the MQTT topics and Home Assistant identifiers for one host.
//
// Device identifier: ironic-redfish-proxy:<host-label>
// Device name: Ironic Redfish <host-label>
// Switch entity: switch.ironic_redfish_<host_label>_power
// Sensor entity: sensor.ironic_redfish_<host_label>_power_state
// Mains binary sensor: binary_sensor.ironic_redfish_<host_label>_mains
//
// Hyphens in the host label become underscores in the entity id.
type Names struct {
	HostLabel         string
	Slug              string
	DeviceID          string
	DeviceName        string
	SwitchObjectID    string
	SwitchEntityID    string
	SensorObjectID    string
	SensorEntityID    string
	MainsObjectID     string
	MainsEntityID     string
	DiscoverySwitch   string
	DiscoverySensor   string
	DiscoveryMains    string
	StateTopic        string
	CommandTopic      string
	MainsTopic        string
	AvailabilityTopic string
	AttributesTopic   string
	SensorStateTopic  string
	HAStatusTopic     string
	ClientID          string
}

// NamesFor builds the MQTT naming contract for a host label.
func NamesFor(host, topicPrefix, discoveryPrefix string) Names {
	if topicPrefix == "" {
		topicPrefix = "ironic-redfish"
	}
	if discoveryPrefix == "" {
		discoveryPrefix = "homeassistant"
	}
	topicPrefix = strings.Trim(topicPrefix, "/")
	discoveryPrefix = strings.Trim(discoveryPrefix, "/")
	slug := strings.ReplaceAll(host, "-", "_")
	switchObject := "ironic_redfish_" + slug + "_power"
	sensorObject := "ironic_redfish_" + slug + "_power_state"
	mainsObject := "ironic_redfish_" + slug + "_mains"
	switchBase := topicPrefix + "/switch/" + switchObject
	clientID := "ironic-redfish-" + slug
	if len(clientID) > 128 {
		clientID = clientID[:128]
	}
	return Names{
		HostLabel:         host,
		Slug:              slug,
		DeviceID:          "ironic-redfish-proxy:" + host,
		DeviceName:        "Ironic Redfish " + host,
		SwitchObjectID:    switchObject,
		SwitchEntityID:    "switch." + switchObject,
		SensorObjectID:    sensorObject,
		SensorEntityID:    "sensor." + sensorObject,
		MainsObjectID:     mainsObject,
		MainsEntityID:     "binary_sensor." + mainsObject,
		DiscoverySwitch:   discoveryPrefix + "/switch/" + switchObject + "/config",
		DiscoverySensor:   discoveryPrefix + "/sensor/" + sensorObject + "/config",
		DiscoveryMains:    discoveryPrefix + "/binary_sensor/" + mainsObject + "/config",
		StateTopic:        switchBase + "/state",
		CommandTopic:      switchBase + "/set",
		MainsTopic:        topicPrefix + "/binary_sensor/" + mainsObject + "/state",
		AvailabilityTopic: switchBase + "/availability",
		AttributesTopic:   switchBase + "/attributes",
		SensorStateTopic:  topicPrefix + "/sensor/" + sensorObject + "/state",
		HAStatusTopic:     discoveryPrefix + "/status",
		ClientID:          clientID,
	}
}

func (n Names) device(version, externalURL string) map[string]any {
	device := map[string]any{
		"identifiers":  []string{n.DeviceID},
		"name":         n.DeviceName,
		"manufacturer": Manufacturer,
		"model":        Model,
		"sw_version":   version,
	}
	if externalURL != "" {
		device["configuration_url"] = externalURL
	}
	return device
}

func origin(version string) map[string]string {
	return map[string]string{
		"name":        "ironic-redfish-proxy",
		"sw_version":  version,
		"support_url": "https://github.com/howels/ironic-homeassistant-smart-plug",
	}
}

// SwitchDiscovery is the MQTT discovery payload for the mains switch.
func (n Names) SwitchDiscovery(version, externalURL string) map[string]any {
	return map[string]any{
		"name":                  "Power",
		"unique_id":             n.SwitchObjectID,
		"default_entity_id":     n.SwitchEntityID,
		"state_topic":           n.StateTopic,
		"command_topic":         n.CommandTopic,
		"availability_topic":    n.AvailabilityTopic,
		"payload_available":     online,
		"payload_not_available": offline,
		"payload_on":            switchOn,
		"payload_off":           switchOff,
		"state_on":              switchOn,
		"state_off":             switchOff,
		"optimistic":            false,
		"retain":                true,
		"qos":                   1,
		"icon":                  "mdi:power",
		"json_attributes_topic": n.AttributesTopic,
		"device":                n.device(version, externalURL),
		"origin":                origin(version),
	}
}

// MainsDiscovery is the MQTT discovery payload for the observed plug contact.
// Home Assistant publishes ON or OFF to MainsTopic. The proxy subscribes to it.
func (n Names) MainsDiscovery(version, externalURL string) map[string]any {
	return map[string]any{
		"name":                  "Mains",
		"unique_id":             n.MainsObjectID,
		"default_entity_id":     n.MainsEntityID,
		"device_class":          "power",
		"state_topic":           n.MainsTopic,
		"payload_on":            switchOn,
		"payload_off":           switchOff,
		"availability_topic":    n.AvailabilityTopic,
		"payload_available":     online,
		"payload_not_available": offline,
		"qos":                   1,
		"icon":                  "mdi:power-plug",
		"device":                n.device(version, externalURL),
		"origin":                origin(version),
	}
}

// SensorDiscovery is the MQTT discovery payload for the Redfish PowerState.
func (n Names) SensorDiscovery(version, externalURL string) map[string]any {
	return map[string]any{
		"name":                  "Power state",
		"unique_id":             n.SensorObjectID,
		"default_entity_id":     n.SensorEntityID,
		"state_topic":           n.SensorStateTopic,
		"availability_topic":    n.AvailabilityTopic,
		"payload_available":     online,
		"payload_not_available": offline,
		"icon":                  "mdi:server",
		"device":                n.device(version, externalURL),
		"origin":                origin(version),
	}
}

func plugPayload(on bool) string {
	if on {
		return switchOn
	}
	return switchOff
}

func parseMains(payload string) (bool, bool) {
	switch strings.ToUpper(strings.TrimSpace(payload)) {
	case switchOn, "1", "TRUE":
		return true, true
	case switchOff, "0", "FALSE":
		return false, true
	default:
		return false, false
	}
}

func commandToReset(payload string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(payload)) {
	case switchOn, "1", "TRUE":
		return "On", true
	case switchOff, "0", "FALSE":
		return "ForceOff", true
	default:
		return "", false
	}
}
