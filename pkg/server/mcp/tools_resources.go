package mcp

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

type getResourcesInput struct {
	Workspace     string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID     string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	ResourceType  string `json:"resourceType" jsonschema:"Kubernetes resource type (e.g. node, pod, virtualmachine, kubevirt.kubevirt.io, volumes.longhorn.io). Secrets are not allowed"`
	Name          string `json:"name,omitempty" jsonschema:"Optional resource name; omit to get all objects of the type"`
	Namespace     string `json:"namespace,omitempty" jsonschema:"Optional namespace; when both name and namespace are omitted, all namespaces are queried"`
	LabelSelector string `json:"labelSelector,omitempty" jsonschema:"Optional kubectl label selector (e.g. app=foo,tier!=db)"`
	JSONPath      string `json:"jsonpath,omitempty" jsonschema:"Optional kubectl jsonpath expression without the 'jsonpath=' prefix, e.g. {range .items[*]}{.metadata.name} {.status.nodeInfo.kernelVersion}{\"\\n\"}{end}"`
	LabelPrefix   string `json:"labelPrefix,omitempty" jsonschema:"Optional label key prefix (e.g. cpu-model.node.kubevirt.io/); returns only matching labels per object, grouped into labels common to all objects and per-object differences. Cannot be combined with jsonpath"`
}

func (h *handler) registerResourceTools(mcpServer *sdkmcp.Server) {
	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name: "sim_get",
		Description: "[Drill-down, read-only] kubectl get against one workspace version without exporting a kubeconfig. " +
			"Returns YAML by default (truncated at 60 KB), kubectl jsonpath output, or labels filtered by key prefix " +
			"(useful to compare node labels such as cpu-model.node.kubevirt.io/ or network.harvesterhci.io/). Secrets are rejected. " +
			"Use only when a diagnostics report points to a specific resource and you need its raw YAML or a field; do not use for initial triage.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in getResourcesInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		if wsName == "" || verID == "" || strings.TrimSpace(in.ResourceType) == "" {
			return nil, nil, fmt.Errorf("workspace, versionID, and resourceType are required")
		}
		if _, err := h.backend.GetVersion(wsName, verID); err != nil {
			return nil, nil, err
		}
		req := service.GetResourcesRequest{
			ResourceType:  strings.TrimSpace(in.ResourceType),
			Name:          strings.TrimSpace(in.Name),
			Namespace:     strings.TrimSpace(in.Namespace),
			LabelSelector: strings.TrimSpace(in.LabelSelector),
			JSONPath:      strings.TrimSpace(in.JSONPath),
			LabelPrefix:   strings.TrimSpace(in.LabelPrefix),
		}
		res, err := h.backend.GetResources(ctx, wsName, verID, req)
		if err != nil {
			return nil, nil, err
		}
		return textToolResult(formatGetResourcesMarkdown(wsName, verID, req, res)), nil, nil
	})
}

func formatGetResourcesMarkdown(wsName, verID string, req service.GetResourcesRequest, res *service.GetResourcesResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# sim_get: `%s` (%s / %s)\n\n", req.ResourceType, wsName, verID)
	fmt.Fprintf(&b, "- **Command**: `%s`\n", res.Command)

	if req.LabelPrefix != "" {
		writeLabelPrefixMarkdown(&b, req.LabelPrefix, res.Labels)
		return b.String()
	}

	if res.Truncated {
		fmt.Fprintf(&b, "- **Truncated**: showing %d of %d bytes; narrow the query with name, labelSelector, jsonpath, or labelPrefix\n",
			len(res.Output), res.TotalBytes)
	}
	lang := "yaml"
	if req.JSONPath != "" {
		lang = "text"
	}
	if strings.TrimSpace(res.Output) == "" {
		b.WriteString("\n_No output._\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\n```%s\n%s\n```\n", lang, strings.TrimRight(res.Output, "\n"))
	return b.String()
}

func writeLabelPrefixMarkdown(b *strings.Builder, prefix string, objects []service.ResourceLabels) {
	fmt.Fprintf(b, "- **Label Prefix**: `%s` | **Objects**: %d\n", prefix, len(objects))
	if len(objects) == 0 {
		b.WriteString("\n_No objects found._\n")
		return
	}

	// Labels with the same value on every object are listed once.
	common := map[string]string{}
	for k, v := range objects[0].Labels {
		common[k] = v
	}
	for _, obj := range objects[1:] {
		for k, v := range common {
			if got, ok := obj.Labels[k]; !ok || got != v {
				delete(common, k)
			}
		}
	}
	if len(objects) > 1 {
		fmt.Fprintf(b, "\n## Common to all %d objects (%d labels)\n\n", len(objects), len(common))
		b.WriteString(formatLabelList(common, nil))
	}

	b.WriteString("\n## Per object\n\n")
	for _, obj := range objects {
		name := obj.Name
		if obj.Namespace != "" {
			name = obj.Namespace + "/" + obj.Name
		}
		if len(objects) == 1 {
			fmt.Fprintf(b, "### `%s` (%d matching labels)\n\n", name, len(obj.Labels))
		} else {
			fmt.Fprintf(b, "### `%s` (%d matching labels, %d not common)\n\n", name, len(obj.Labels), len(obj.Labels)-len(common))
		}
		if len(objects) == 1 {
			b.WriteString(formatLabelList(obj.Labels, nil))
		} else {
			b.WriteString(formatLabelList(obj.Labels, common))
		}
		b.WriteString("\n")
	}
}

func formatLabelList(labels, skip map[string]string) string {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if _, ok := skip[k]; ok {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return "_None._\n"
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "- `%s=%s`\n", k, labels[k])
	}
	return b.String()
}
