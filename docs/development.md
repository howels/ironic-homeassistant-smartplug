# Build and run locally

Go 1.27.5 is the toolchain in `go.mod`. Commands below are run from the repository root.

```bash
make test
make vet
make build
```

`make build` writes `bin/ironic-redfish-proxy`. `make check` runs the tests, `go vet`, the blueprint contract, and `helm lint`. The Helm version on `PATH` is the one `make check` uses. CI installs Helm 4.3.3. See below.

`make image` loads `ghcr.io/howels/ironic-homeassistant-smart-plug:<appVersion>` into the local engine. `make image-push` publishes that tag for `linux/amd64` and `linux/arm64`. Log in with `docker login ghcr.io` before the push. Set `VERSION` to publish a different tag.

## Run one process

`REDFISH_PASSWORD` and `REDFISH_HOST_LABEL` are required. The host label is a lowercase DNS label, and it is the `<host-label>` in the MQTT device identifier. There is no default password.

```bash
MQTT_HOST=broker.example \
MQTT_USERNAME=ironic-redfish \
MQTT_PASSWORD="$MQTT_PASSWORD" \
  ./bin/ironic-redfish-proxy \
  --listen-port 8440 \
  --username admin \
  --password "$REDFISH_PASSWORD" \
  --host-label host-a \
  --external-url http://localhost:8440 \
  --mqtt
```

`--tls-cert` and `--tls-key` switch the Redfish port to TLS. Plaintext `/healthz` is then served on `--health-port`, which defaults to 8441. The chart does not set those flags. See [install](install.md).

## CI

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs `make test`, `make vet`, `make build`, the blueprint contract test, `helm lint`, and a render of the two-instance example. The image job runs after those jobs. It builds `linux/amd64` and `linux/arm64`.

A push to `main` publishes `ghcr.io/<owner>/ironic-homeassistant-smart-plug:main` and a `sha-` tag. A git tag `v<appVersion>` publishes `:<appVersion>`, which is the tag an empty `image.tag` pulls. The image label `org.opencontainers.image.licenses` is `AGPL-3.0-only`.

[`renovate.json`](../renovate.json) opens updates for Go modules, the Dockerfile, and GitHub Actions.
