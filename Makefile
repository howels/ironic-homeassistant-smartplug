.PHONY: build test vet fmt image image-push helm-lint blueprint check

export GO111MODULE := on

BINARY := ironic-redfish-proxy
IMAGE_REPO ?= ghcr.io/howels/ironic-homeassistant-smart-plug
# Empty image.tag in the chart selects Chart.appVersion. The default image
# tag is that value, so a local build matches the chart.
VERSION ?= $(shell awk -F'"' '/^appVersion:/ { print $$2 }' deploy/charts/ironic-redfish-proxy/Chart.yaml)
IMAGE := $(IMAGE_REPO):$(VERSION)
PLATFORMS ?= linux/amd64,linux/arm64

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/$(BINARY) ./cmd/$(BINARY)

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

# image loads the host-architecture image into the local engine.
# image-push publishes a multi-architecture manifest to GHCR.
# Log in first: docker login ghcr.io
image:
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE) .

image-push:
	docker buildx build --platform $(PLATFORMS) --push \
		--build-arg VERSION=$(VERSION) \
		-t $(IMAGE) .

helm-lint:
	helm lint deploy/charts/ironic-redfish-proxy
	helm template demo deploy/charts/ironic-redfish-proxy -f deploy/charts/ironic-redfish-proxy/values-example.yaml >/dev/null

blueprint:
	python3 home-assistant/tests/test_blueprint.py
	python3 scripts/check-anonymised.py

check: test vet blueprint helm-lint
