#!/bin/sh
# Read the ComputerSystem and send ResetType On.
# REDFISH_URL is the system resource, for example
# http://host-a.example/redfish/v1/Systems/1
set -eu

if [ -z "${REDFISH_URL:-}" ] || [ -z "${REDFISH_USERNAME:-}" ] || [ -z "${REDFISH_PASSWORD:-}" ]; then
  echo "Set REDFISH_URL, REDFISH_USERNAME, and REDFISH_PASSWORD" >&2
  exit 1
fi

echo "GET ${REDFISH_URL}"
curl -fsS -u "${REDFISH_USERNAME}:${REDFISH_PASSWORD}" "${REDFISH_URL}"
echo
echo "POST ${REDFISH_URL}/Actions/ComputerSystem.Reset"
curl -fsS -u "${REDFISH_USERNAME}:${REDFISH_PASSWORD}" \
  -o /dev/null -D - \
  -H 'Content-Type: application/json' \
  -d '{"ResetType":"On"}' \
  "${REDFISH_URL}/Actions/ComputerSystem.Reset"
