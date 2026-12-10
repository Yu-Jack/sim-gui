{{- define "sim-gui.domain" -}}
{{- required "domain is required" .Values.domain -}}
{{- end -}}

{{- define "sim-gui.host" -}}
{{- printf "sim-gui.%s" (include "sim-gui.domain" .) -}}
{{- end -}}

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

{{- define "sim-gui.oauthLabels" -}}
app.kubernetes.io/name: sim-gui-oauth
app.kubernetes.io/instance: {{ .Release.Name | quote }}
{{- end -}}

{{- define "sim-gui.ingressAnnotations" -}}
{{- $annotations := deepCopy .context.Values.ingress.annotations -}}
{{- $middlewares := list -}}
{{- if .context.Values.oauth.enabled -}}
{{- $_ := set $annotations "traefik.ingress.kubernetes.io/router.tls" "true" -}}
{{- if eq .auth "browser" -}}
{{- $middlewares = append $middlewares (printf "%s-%s-oauth-browser@kubernetescrd" .context.Release.Namespace (include "sim-gui.name" .context)) -}}
{{- else if eq .auth "api" -}}
{{- $middlewares = append $middlewares (printf "%s-%s-oauth-api@kubernetescrd" .context.Release.Namespace (include "sim-gui.name" .context)) -}}
{{- end -}}
{{- end -}}
{{- with index $annotations "traefik.ingress.kubernetes.io/router.middlewares" -}}
{{- $middlewares = append $middlewares . -}}
{{- end -}}
{{- if .editor -}}
{{- $middlewares = append $middlewares (printf "%s-%s-editor@kubernetescrd" .context.Release.Namespace (include "sim-gui.name" .context)) -}}
{{- end -}}
{{- if $middlewares -}}
{{- $_ := set $annotations "traefik.ingress.kubernetes.io/router.middlewares" (join "," $middlewares) -}}
{{- end -}}
{{- toYaml $annotations -}}
{{- end -}}
