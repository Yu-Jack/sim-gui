{{- define "sim-gui.name" -}}
{{- .Release.Name | replace "." "-" | trunc 53 | trimSuffix "-" -}}
{{- end -}}

{{- define "sim-gui.editorService" -}}
{{- $claim := printf "%s-data" (include "sim-gui.name" .) -}}
{{- $hash := printf "%s%c%s" $claim 0 "sim-cli-code-server" | sha256sum | trunc 16 -}}
{{- printf "sim-gui-sim-cli-code-server-%s" $hash -}}
{{- end -}}

{{- define "sim-gui.labels" -}}
app.kubernetes.io/name: sim-gui
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end -}}
