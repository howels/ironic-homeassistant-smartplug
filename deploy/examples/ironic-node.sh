#!/bin/sh
# Enrol one host with the Ironic baremetal CLI.
# REDFISH_PASSWORD is the password in the proxy's Redfish Secret.
# The MAC is the documentation address from RFC 7042. Replace it with the
# provisioning NIC of the machine.
set -eu

HOST=host-a
BMC_URL="${BMC_URL:-http://host-a.example/redfish/v1/Systems/1}"
MAC="${MAC:-00:00:5e:00:53:01}"

if [ -z "${REDFISH_PASSWORD:-}" ]; then
  echo "Set REDFISH_PASSWORD" >&2
  exit 1
fi

baremetal node create \
  --driver redfish \
  --name "$HOST" \
  --driver-info "redfish_address=${BMC_URL}" \
  --driver-info "redfish_system_id=/redfish/v1/Systems/1" \
  --driver-info "redfish_username=admin" \
  --driver-info "redfish_password=${REDFISH_PASSWORD}" \
  --driver-info "redfish_verify_ca=False" \
  --property "capabilities=boot_mode:uefi"

baremetal port create \
  --node "$HOST" \
  "$MAC"
