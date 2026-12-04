{{- define "sim-gui.name" -}}
{{- .Release.Name | replace "." "-" | trunc 53 | trimSuffix "-" -}}
{{- end -}}

{{- define "sim-gui.labels" -}}
app.kubernetes.io/name: sim-gui
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end -}}
