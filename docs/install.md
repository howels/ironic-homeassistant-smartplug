# Install the proxy

The chart deploys one process per machine. It does not create Secrets.

**Prerequisites:** a cluster that can pull the image, a Secret for the MQTT broker, and one Secret per host for the Redfish password.

1. From the repository root, create the Secrets. Replace the password values. [`deploy/examples/mqtt-secret.yaml`](../deploy/examples/mqtt-secret.yaml) and [`deploy/examples/redfish-secret.yaml`](../deploy/examples/redfish-secret.yaml) are the same objects.

```bash
kubectl create namespace example
kubectl -n example create secret generic ironic-redfish-mqtt \
  --from-literal=host=broker.example \
  --from-literal=username=ironic-redfish \
  --from-literal=password="$MQTT_PASSWORD"
kubectl -n example create secret generic ironic-redfish-host-a \
  --from-literal=username=admin \
  --from-literal=password="$REDFISH_PASSWORD"
```

2. Copy [`deploy/charts/ironic-redfish-proxy/values-example.yaml`](../deploy/charts/ironic-redfish-proxy/values-example.yaml). Set `externalURL` for each host. `externalURL` is the base URL Ironic uses. The chart appends `/redfish/v1/Systems/1` when the URL does not already end in that path. `ingress.enabled` publishes that host. An `https` URL requires `ingress.tls.enabled`.

When Ironic runs in the same cluster, set `externalURL` to the Service DNS name and leave the Ingress off:

```yaml
externalURL: http://ironic-redfish-host-a.example.svc:8440
ingress:
  enabled: false
```

3. Install. `fullnameOverride: ironic-redfish` in the example file makes the Service name `ironic-redfish-host-a`.

```bash
helm upgrade --install ironic-redfish deploy/charts/ironic-redfish-proxy \
  --namespace example \
  -f my-values.yaml
```

## What the pod runs

The container listens on port 8440 and speaks HTTP. The Service port defaults to 8440. The kubelet probes `GET /healthz` on that port. The handler takes the power-state lock and returns `ok`. The pod runs as uid 65532, with a read-only root filesystem, and it does not mount a service-account token.

MQTT username, MQTT password, and the MQTT host come from `mqtt.existingSecret`. The Redfish username and password come from `credentialsSecret`.

The chart does not mount a certificate or set TLS flags. Terminate TLS at a Gateway, or with `ingress.tls` on the chart Ingress. A lab network can set `externalURL` to `http` and leave the Ingress off. The process still accepts `--tls-cert` and `--tls-key` when it is run outside the chart. With those flags it listens for TLS on the Redfish port and serves plaintext `/healthz` on `--health-port`, which defaults to 8441.

## Image

The chart pulls `ghcr.io/howels/ironic-homeassistant-smart-plug:<appVersion>` when `image.tag` is empty. `appVersion` in [`deploy/charts/ironic-redfish-proxy/Chart.yaml`](../deploy/charts/ironic-redfish-proxy/Chart.yaml) is that tag. A git tag `v<appVersion>` publishes it. The image is a distroless static binary, uid 65532, for `linux/amd64` and `linux/arm64`. The licence text is at `/licenses/AGPL-3.0.txt` in the image.

`image.repository` and `image.tag` point the chart at a different registry. A private GHCR package needs `imagePullSecrets`.

Building that image locally is in [development](development.md).

Next: [Home Assistant](home-assistant.md), then [firmware](firmware.md) and [Ironic](ironic.md).
