{{/*
Expand the name of the chart.
*/}}
{{- define "fluxibri.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "fluxibri.fullname" -}}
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

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "fluxibri.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "fluxibri.labels" -}}
helm.sh/chart: {{ include "fluxibri.chart" . }}
{{ include "fluxibri.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "fluxibri.selectorLabels" -}}
app.kubernetes.io/name: {{ include "fluxibri.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Image tag
*/}}
{{- define "fluxibri.imageTag" -}}
{{- .Values.global.imageTag | default .Chart.AppVersion }}
{{- end }}

{{/*
Image name for a component
Usage: {{ include "fluxibri.image" (dict "root" . "repository" "fluxibri-orchestrator" "tag" "v1.0.0") }}
*/}}
{{- define "fluxibri.image" -}}
{{- $registry := .root.Values.global.imageRegistry | default "localhost:5000" }}
{{- $repository := .repository }}
{{- $tag := .tag | default (include "fluxibri.imageTag" .root) }}
{{- printf "%s/%s:%s" $registry $repository $tag }}
{{- end }}

{{/*
====================================================================================
llm-d Template Helpers
====================================================================================
*/}}

{{/*
Generate full name for llm-d InferencePool
Usage: {{ include "llmd.fullname" (dict "tier" "micro" "root" .) }}
*/}}
{{- define "llmd.fullname" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
{{- $tierConfig := index $root.Values.llmd (printf "%sTier" $tier) -}}
{{- $tierConfig.name | default (printf "fluxibri-%s" $tier) }}
{{- end }}

{{/*
Common labels for llm-d InferencePools
Usage: {{ include "llmd.labels" (dict "tier" "micro" "root" .) | nindent 4 }}
*/}}
{{- define "llmd.labels" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
app.kubernetes.io/name: fluxibri-{{ $tier }}-tier
app.kubernetes.io/component: inference-pool
app.kubernetes.io/part-of: {{ include "fluxibri.name" $root }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
fluxibri.io/tier: {{ $tier }}
{{- end }}

{{/*
Health probes (startup/liveness/readiness) for vLLM containers
Usage: {{ include "llmd.probes" (dict "tier" $tierConfig "root" .) | nindent 2 }}
*/}}
{{- define "llmd.probes" -}}
{{- $tier := .tier -}}
startupProbe:
  httpGet:
    path: /v1/models
    port: 8200
  initialDelaySeconds: {{ $tier.probes.startup.initialDelaySeconds }}
  periodSeconds: {{ $tier.probes.startup.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.startup.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.startup.failureThreshold }}
livenessProbe:
  httpGet:
    path: /health
    port: 8200
  periodSeconds: {{ $tier.probes.liveness.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.liveness.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.liveness.failureThreshold }}
readinessProbe:
  httpGet:
    path: /v1/models
    port: 8200
  periodSeconds: {{ $tier.probes.readiness.periodSeconds }}
  timeoutSeconds: {{ $tier.probes.readiness.timeoutSeconds }}
  failureThreshold: {{ $tier.probes.readiness.failureThreshold }}
{{- end }}

{{/*
Generate vLLM container spec
Usage: {{ include "llmd.vllmContainer" (dict "tier" $tierConfig "root" .) | nindent 6 }}
*/}}
{{- define "llmd.vllmContainer" -}}
{{- $tier := .tier -}}
{{- $root := .root -}}
- name: vllm
  image: {{ $root.Values.llmd.vllmImage }}
  modelCommand: vllmServe
  args:
    - "--max-model-len"
    - "{{ $tier.maxModelLen }}"
    - "--max-num-seqs"
    - "{{ $tier.maxNumSeqs }}"
    {{- if $tier.cpuOnly }}
    - "--device"
    - "cpu"
    {{- else if $tier.gpuEnabled }}
    {{- if $tier.flashAttention }}
    - "--use-v2-block-manager"
    {{- end }}
    - "--enable-prefix-caching"
    {{- if eq $tier.name "fluxibri-big" }}
    - "--enable-chunked-prefill"
    - "--gpu-memory-utilization"
    - "{{ $tier.gpuMemoryUtilization }}"
    {{- end }}
    {{- end }}
  env:
    - name: VLLM_LOGGING_LEVEL
      value: {{ $root.Values.llmd.vllmLogLevel | quote }}
    - name: HF_TOKEN
      valueFrom:
        secretKeyRef:
          name: {{ $root.Values.llmd.authSecretName }}
          key: token
    {{- if $tier.gpuEnabled }}
    - name: CUDA_VISIBLE_DEVICES
      value: "0"
    {{- end }}
  ports:
    - containerPort: 8200
      name: http
      protocol: TCP
    - containerPort: 8201
      name: metrics
      protocol: TCP
  resources:
    {{- toYaml $tier.resources | nindent 4 }}
  mountModelVolume: true
  volumeMounts:
    - name: cache-volume
      mountPath: /.cache
    {{- if and (eq $tier.name "fluxibri-big") $tier.persistence.enabled }}
    - name: model-cache
      mountPath: /root/.cache/huggingface
    {{- end }}
  {{- include "llmd.probes" (dict "tier" $tier "root" $root) | nindent 2 }}
{{- end }}
