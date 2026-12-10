# Register the machine

The proxy serves the OpenStack Ironic Redfish power subset: service root, session service with sessions disabled, one computer system, a manager, a chassis, boot PATCH, and `ComputerSystem.Reset`. Virtual media, BIOS attribute writes, and firmware boot-order changes are outside that subset.

Use the `agent` inspect interface. The proxy has no CPU, memory, or disk inventory, so the `redfish` inspect interface returns an empty inventory. Inspection PXE-boots the Ironic ramdisk, which needs the [firmware setup](firmware.md).

## Ironic node

`REDFISH_PASSWORD` is the password in the host Secret. [`deploy/examples/ironic-node.sh`](../deploy/examples/ironic-node.sh) runs these commands. The MAC `00:00:5e:00:53:01` is a documentation address from RFC 7042. Replace it with the provisioning NIC.

```bash
export REDFISH_PASSWORD=...
baremetal node create \
  --driver redfish \
  --name host-a \
  --driver-info redfish_address=http://host-a.example/redfish/v1/Systems/1 \
  --driver-info redfish_system_id=/redfish/v1/Systems/1 \
  --driver-info redfish_username=admin \
  --driver-info redfish_password="$REDFISH_PASSWORD" \
  --driver-info redfish_verify_ca=False \
  --property capabilities=boot_mode:uefi

baremetal port create \
  --node host-a \
  00:00:5e:00:53:01
```

`redfish_address` may be the external URL or the in-cluster Service URL from [install](install.md). The path includes `/redfish/v1/Systems/1`.

Check the service from a host that can reach it:

```bash
REDFISH_URL=http://host-a.example/redfish/v1/Systems/1 \
REDFISH_USERNAME=admin \
REDFISH_PASSWORD="$REDFISH_PASSWORD" \
  ./scripts/smoke-redfish.sh
```

Run that from the repository root.

## BareMetalHost

[`deploy/examples/baremetalhost.yaml`](../deploy/examples/baremetalhost.yaml) is a host and its credentials Secret. `credentialsName` points at that Secret. The chart's `credentialsSecret` for the same host should be the same Secret when the Helm release and the BareMetalHost share a namespace. `online: true` makes the operator power the machine on and inspect it.

```yaml
apiVersion: metal3.io/v1alpha1
kind: BareMetalHost
metadata:
  name: host-a
  namespace: example
spec:
  online: true
  bootMode: UEFI
  bootMACAddress: "00:00:5e:00:53:01"
  automatedCleaningMode: disabled
  bmc:
    address: redfish+http://host-a.example/redfish/v1/Systems/1
    credentialsName: ironic-redfish-host-a
    disableCertificateVerification: true
```

`automatedCleaningMode: disabled` skips the cleaning ramdisk until PXE boot is proven. Add `spec.image` when the host should deploy an image.

```bash
kubectl apply -f deploy/examples/baremetalhost.yaml
```
