package mqtt

import "testing"

func TestNamesForHostA(t *testing.T) {
	n := NamesFor("host-a", "", "")
	if n.DeviceID != "ironic-redfish-proxy:host-a" {
		t.Fatal(n.DeviceID)
	}
	if n.DeviceName != "Ironic Redfish host-a" {
		t.Fatal(n.DeviceName)
	}
	if n.SwitchEntityID != "switch.ironic_redfish_host_a_power" {
		t.Fatal(n.SwitchEntityID)
	}
	if n.SensorEntityID != "sensor.ironic_redfish_host_a_power_state" {
		t.Fatal(n.SensorEntityID)
	}
	if n.MainsEntityID != "binary_sensor.ironic_redfish_host_a_mains" {
		t.Fatal(n.MainsEntityID)
	}
	if n.MainsTopic != "ironic-redfish/binary_sensor/ironic_redfish_host_a_mains/state" {
		t.Fatal(n.MainsTopic)
	}
	if n.DiscoveryMains != "homeassistant/binary_sensor/ironic_redfish_host_a_mains/config" {
		t.Fatal(n.DiscoveryMains)
	}
	if n.StateTopic != "ironic-redfish/switch/ironic_redfish_host_a_power/state" {
		t.Fatal(n.StateTopic)
	}
	if n.CommandTopic != "ironic-redfish/switch/ironic_redfish_host_a_power/set" {
		t.Fatal(n.CommandTopic)
	}
	if n.DiscoverySwitch != "homeassistant/switch/ironic_redfish_host_a_power/config" {
		t.Fatal(n.DiscoverySwitch)
	}
	if n.DiscoverySensor != "homeassistant/sensor/ironic_redfish_host_a_power_state/config" {
		t.Fatal(n.DiscoverySensor)
	}
	if n.HAStatusTopic != "homeassistant/status" {
		t.Fatal(n.HAStatusTopic)
	}
	if n.ClientID != "ironic-redfish-host_a" {
		t.Fatal(n.ClientID)
	}

	disc := n.SwitchDiscovery("9.9.9", "http://host-a.example")
	device := disc["device"].(map[string]any)
	if device["manufacturer"] != Manufacturer || device["model"] != Model {
		t.Fatalf("device = %#v", device)
	}
	ids := device["identifiers"].([]string)
	if len(ids) != 1 || ids[0] != n.DeviceID {
		t.Fatal(ids)
	}
	if device["configuration_url"] != "http://host-a.example" {
		t.Fatal(device["configuration_url"])
	}
	if disc["command_topic"] != n.CommandTopic || disc["state_topic"] != n.StateTopic {
		t.Fatal(disc)
	}
	sensor := n.SensorDiscovery("9.9.9", "")
	if sensor["state_topic"] != n.SensorStateTopic {
		t.Fatal(sensor["state_topic"])
	}
	mains := n.MainsDiscovery("9.9.9", "http://host-a.example")
	if mains["state_topic"] != n.MainsTopic || mains["device_class"] != "power" {
		t.Fatalf("mains discovery = %#v", mains)
	}
	mainsDevice := mains["device"].(map[string]any)
	if mainsDevice["identifiers"].([]string)[0] != n.DeviceID {
		t.Fatal(mainsDevice["identifiers"])
	}
}

func TestParseMains(t *testing.T) {
	on, ok := parseMains(" on ")
	if !ok || !on {
		t.Fatalf("%v %v", on, ok)
	}
	on, ok = parseMains("OFF")
	if !ok || on {
		t.Fatalf("%v %v", on, ok)
	}
	if _, ok := parseMains("toggle"); ok {
		t.Fatal("toggle accepted")
	}
}

func TestCommandToReset(t *testing.T) {
	reset, ok := commandToReset(" on ")
	if !ok || reset != "On" {
		t.Fatalf("%q %v", reset, ok)
	}
	reset, ok = commandToReset("OFF")
	if !ok || reset != "ForceOff" {
		t.Fatalf("%q %v", reset, ok)
	}
	if _, ok := commandToReset("toggle"); ok {
		t.Fatal("toggle accepted")
	}
}

func TestPlugPayload(t *testing.T) {
	if plugPayload(true) != "ON" || plugPayload(false) != "OFF" {
		t.Fatal(plugPayload(true), plugPayload(false))
	}
}
