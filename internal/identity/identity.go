// Package identity is the device identity shared by Redfish and MQTT.
// The Home Assistant blueprint selects devices with these two strings.
package identity

const (
	// Manufacturer is the Redfish ComputerSystem manufacturer and the MQTT device manufacturer.
	Manufacturer = "ironic-redfish-proxy"
	// Model is the Redfish ComputerSystem model and the MQTT device model.
	Model = "ironic-redfish-proxy"
)
