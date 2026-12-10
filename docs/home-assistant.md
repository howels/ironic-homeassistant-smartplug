# Home Assistant

The proxy publishes one MQTT device per machine. The blueprint selects that device and a smart-plug switch, then keeps the plug aligned with the proxy.

## Device names

Discovery uses fixed manufacturer and model strings so the blueprint can filter the device list.

| Field | Value |
|---|---|
| Manufacturer | `ironic-redfish-proxy` |
| Model | `ironic-redfish-proxy` |
| Identifier | `ironic-redfish-proxy:<host-label>` |
| Device name | `Ironic Redfish <host-label>` |
| Switch entity | `switch.ironic_redfish_<host_label>_power` |
| Power-state sensor | `sensor.ironic_redfish_<host_label>_power_state` |
| Mains binary sensor | `binary_sensor.ironic_redfish_<host_label>_mains` |

Hyphens in the host label become underscores in the entity id. For host label `host-a` the switch is `switch.ironic_redfish_host_a_power`.

The three entities belong to one device. The switch is the mains command. The power-state sensor is Redfish `PowerState`. The Mains binary sensor is the plug contact, written by the blueprint and read by the proxy.

| Topic | Payload |
|---|---|
| `homeassistant/switch/ironic_redfish_<host_label>_power/config` | Discovery for the switch |
| `ironic-redfish/switch/ironic_redfish_<host_label>_power/state` | `ON` or `OFF`, retained. This is the mains command. |
| `ironic-redfish/switch/ironic_redfish_<host_label>_power/set` | Commands from the Home Assistant switch UI |
| `ironic-redfish/sensor/ironic_redfish_<host_label>_power_state/state` | `Off`, `PoweringOn`, `On`, or `PoweringOff` |
| `homeassistant/binary_sensor/ironic_redfish_<host_label>_mains/config` | Discovery for the mains binary sensor |
| `ironic-redfish/binary_sensor/ironic_redfish_<host_label>_mains/state` | `ON` or `OFF`, retained. The blueprint publishes the plug contact here. The proxy subscribes. |

The mains topic is also the switch attribute `plug_state_topic`. The blueprint reads that attribute. It does not publish the switch command topic. Publishing that topic would turn the proxy switch into another command and loop.

Topic prefixes default to `homeassistant` for discovery and `ironic-redfish` for state. The chart sets both from `mqtt.discoveryPrefix` and `mqtt.topicPrefix`.

## Blueprint

Copy [`home-assistant/blueprints/ironic_redfish_smart_plug.yaml`](../home-assistant/blueprints/ironic_redfish_smart_plug.yaml) to the Home Assistant configuration directory:

`config/blueprints/automation/ironic-redfish-proxy/ironic_redfish_smart_plug.yaml`

Reload automations. Create an automation from the blueprint **Ironic Redfish smart plug**.

The device picker lists MQTT devices whose manufacturer and model are `ironic-redfish-proxy`, and only devices that have a switch. The plug picker lists switches whose device class is outlet. The proxy switch has no device class, so it is not in that list. A plug that Home Assistant has not classified as an outlet is absent until the entity is shown as Outlet.

The Mains binary sensor on the chosen device is filled by the automation. Leave debounce at 1 second and minimum off time at 5 seconds unless the supply needs a longer discharge. Keep the debounce shorter than the proxy cycle-off delay, which defaults to 8 seconds. The reason is in [power behaviour](power.md).

[`home-assistant/examples/host-a-automation.yaml`](../home-assistant/examples/host-a-automation.yaml) shows the instantiated automation. The device id in that file is a placeholder.
