{{/* Define namespace of chart, useful for multi-namespace deployments */}}
{{- define "video-dl-bot.namespace" -}}
  {{- if .Values.namespaceOverride }}
    {{- .Values.namespaceOverride }}
  {{- else }}
    {{- .Release.Namespace }}
  {{- end }}
{{- end }}

{{/* Expand the name of the chart */}}
{{- define "video-dl-bot.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
Truncated at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If the release name contains the chart name it will be used as a full name.
*/}}
{{- define "video-dl-bot.fullname" -}}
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

{{/* Create chart name and version as used by the chart label */}}
{{- define "video-dl-bot.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/* Selector labels */}}
{{- define "video-dl-bot.selectorLabels" -}}
app.kubernetes.io/name: {{ include "video-dl-bot.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/* Common labels */}}
{{- define "video-dl-bot.commonLabels" -}}
helm.sh/chart: {{ include "video-dl-bot.chart" . }}
{{ include "video-dl-bot.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Renders a value as a container EnvVar (core/v1.EnvVar) with the given name. If the value is a map (object),
it's rendered as-is, letting the caller use `valueFrom`, `secretKeyRef`, `configMapKeyRef`, etc. to fully
control the source; otherwise the value is stringified and always quoted. Only an unset (nil) value renders
nothing - false/0/"" are real values and render normally; the indent (3rd, optional arg) is applied only
when there's something to render.

Examples (value -> rendered entry):
  nil                                            -> (nothing)
  "foobar"                                       -> {name: NAME, value: "foobar"}
  false                                          -> {name: NAME, value: "false"}
  {value: "foobar"}                              -> {name: NAME, value: "foobar"}
  {valueFrom: {secretKeyRef: {name: s, key: k}}} -> {name: NAME, valueFrom: {secretKeyRef: {name: s, key: k}}}

Usage: {{ include "video-dl-bot.envVar" (list "ENV_VAR_NAME" $.Values.path.to.value) }}
*/}}
{{- define "video-dl-bot.envVar" -}}
{{- $name := index . 0 -}}
{{- $val := index . 1 -}}
{{- $indent := 12 -}}
{{- if gt (len .) 2 -}}
{{- $indent = index . 2 -}}
{{- end -}}
{{- if not (kindIs "invalid" $val) }}
{{- $body := "" -}}
{{- if kindIs "map" $val -}}
{{- $body = toYaml $val | trimSuffix "\n" | indent 2 -}}
{{- else if kindIs "float64" $val -}}
{{- /* plain numeric values decode as float64 - stringifying via toString/%v renders whole numbers
   >= 1e6 in scientific notation (e.g. "2e+06"); route through `int` first to avoid that. */ -}}
{{- $body = printf "  value: %s" ($val | int | toString | quote) -}}
{{- else -}}
{{- $body = printf "  value: %s" ($val | toString | quote) -}}
{{- end -}}
{{- printf "- name: %s\n%s" $name $body | nindent $indent -}}
{{- end -}}
{{- end -}}
