# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

FROM golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ironic-redfish-proxy ./cmd/ironic-redfish-proxy

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG VERSION=dev
LABEL org.opencontainers.image.title="ironic-redfish-proxy" \
      org.opencontainers.image.description="Redfish power endpoint for one smart-plug host" \
      org.opencontainers.image.source="https://github.com/howels/ironic-homeassistant-smart-plug" \
      org.opencontainers.image.licenses="AGPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=builder /out/ironic-redfish-proxy /ironic-redfish-proxy
COPY LICENSE /licenses/AGPL-3.0.txt
USER nonroot:nonroot
EXPOSE 8440
EXPOSE 8441
ENTRYPOINT ["/ironic-redfish-proxy"]
