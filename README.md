# Ironic Redfish proxy

This repository builds a Redfish power endpoint for a machine whose mains are a smart plug. Ironic, or a Metal3 BareMetalHost, sends `ComputerSystem.Reset` and a one-shot boot override to that endpoint. The process publishes one Home Assistant MQTT device per machine. The blueprint in this repository connects that device to the plug.

An Ironic user gets power control without a baseboard management controller. Inspect and deploy still PXE-boot the machine. The proxy stores the boot override Ironic sends and returns it on GET. The firmware boot order stays the order set on the board.

## Features

- One Redfish URL per machine, for the Ironic `redfish` power driver and for a BareMetalHost.
- Power on, force off, power cycle, graceful shutdown, and graceful restart, with delays the conductor can poll. See [power behaviour](docs/power.md).
- A Home Assistant device whose manufacturer and model are `ironic-redfish-proxy`, so the blueprint can list those devices and the outlet separately.
- A mains reading from the outlet. A change made on the plug, outside Ironic, updates `PowerState`.
- A Helm chart that runs one Deployment, one Service, and an optional Ingress per machine. MQTT and Redfish passwords come from Secrets the chart does not create.
- A container image for `linux/amd64` and `linux/arm64`. TLS stays at a Gateway or Ingress. The pod speaks HTTP.

## Install

1. Create an MQTT Secret and one Redfish password Secret per machine. [Install](docs/install.md) has the `kubectl` commands and the chart values.
2. Install the chart with one instance per machine. Set `externalURL` to the address Ironic will call. Use the in-cluster Service URL when Ironic runs in the same cluster, or an Ingress host when it does not.
3. Copy the blueprint into Home Assistant and create one automation per machine. Choose the proxy device and the outlet that feeds that machine. Leave debounce at 1 second and minimum off at 5 seconds unless the supply needs longer. [Home Assistant](docs/home-assistant.md).
4. Set the firmware to UEFI, PXE the provisioning NIC before the disk, and power on when mains return. [Firmware](docs/firmware.md).
5. Create the Ironic node and port, or apply the BareMetalHost, using that Redfish URL and the provisioning NIC. Use `agent` inspection. [Register the machine](docs/ironic.md).

[Build and run locally](docs/development.md) covers the binary, the image, and CI.

## Licence

Copyright (C) 2026 Stephen Howell. The program is released under the GNU Affero General Public License version 3. The text is [`LICENSE`](LICENSE).
