{{- define "ironic-redfish-proxy.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ironic-redfish-proxy.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "ironic-redfish-proxy.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ironic-redfish-proxy.labels" -}}
helm.sh/chart: {{ include "ironic-redfish-proxy.chart" . }}
app.kubernetes.io/name: {{ include "ironic-redfish-proxy.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/part-of: ironic-redfish-proxy
{{- end }}

{{- define "ironic-redfish-proxy.image" -}}
{{- $tag := .Values.image.tag | default .Chart.AppVersion -}}
{{- printf "%s:%s" .Values.image.repository $tag -}}
{{- end }}

{{- define "ironic-redfish-proxy.redfishURL" -}}
{{- $base := trimSuffix "/" .externalURL -}}
{{- $path := printf "/redfish/v1/Systems/%s" (.systemID | default "1") -}}
{{- if hasSuffix $path $base -}}
{{- $base -}}
{{- else -}}
{{- printf "%s%s" $base $path -}}
{{- end -}}
{{- end }}

{{- define "ironic-redfish-proxy.validate" -}}
{{- if .Values.instances }}
{{- if not .Values.mqtt.existingSecret }}
{{- fail "mqtt.existingSecret is required" }}
{{- end }}
{{- range $instance := .Values.instances }}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$" $instance.name) }}
{{- fail (printf "instance name %q must be a DNS label" $instance.name) }}
{{- end }}
{{- $label := $instance.hostLabel | default $instance.name }}
{{- if not (regexMatch "^[a-z0-9]([-a-z0-9]*[a-z0-9])?$" $label) }}
{{- fail (printf "hostLabel %q must be a DNS label" $label) }}
{{- end }}
{{- $external := required (printf "instance %q externalURL is required" $instance.name) $instance.externalURL }}
{{- $u := urlParse $external }}
{{- if or (not $u.scheme) (not $u.hostname) }}
{{- fail (printf "externalURL %q is not a valid absolute URL" $external) }}
{{- end }}
{{- if and (ne $u.scheme "http") (ne $u.scheme "https") }}
{{- fail (printf "externalURL %q must use http or https" $external) }}
{{- end }}
{{- $ingress := $instance.ingress | default dict }}
{{- $tls := $ingress.tls | default dict }}
{{- if and $ingress.enabled (contains ":" $u.host) }}
{{- $port := (split ":" $u.host)._1 }}
{{- if and (ne $port "80") (ne $port "443") }}
{{- fail (printf "instance %s ingress publishes %s; use port 80 or 443 in externalURL, or set ingress.enabled false" $instance.name $external) }}
{{- end }}
{{- end }}
{{- if and $ingress.enabled (eq $u.scheme "https") (not $tls.enabled) }}
{{- fail (printf "instance %s externalURL is https but ingress.tls.enabled is false" $instance.name) }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
