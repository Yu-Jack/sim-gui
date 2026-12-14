package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"k8s.io/apimachinery/pkg/labels"
)

// MaxGetResourcesOutputBytes caps the YAML/jsonpath text returned by GetResources.
const MaxGetResourcesOutputBytes = 60000

const maxJSONPathLen = 1000

var labelPrefixRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9./_-]{0,252}$`)

// isBlockedResourceType reports whether resourceType refers to core Secrets, which may hold
// credentials. kubectl accepts resource[.version][.group] with an empty core group, so
// "secret", "secrets.v1", and "secrets.v1." all resolve to core Secrets.
func isBlockedResourceType(resourceType string) bool {
	name, rest, _ := strings.Cut(strings.ToLower(strings.TrimRight(resourceType, ".")), ".")
	if name != "secret" && name != "secrets" {
		return false
	}
	return rest == "" || rest == "v1"
}

// IsBlockedResourceType reports whether a resource type can expose Kubernetes Secret data.
func IsBlockedResourceType(resourceType string) bool {
	return isBlockedResourceType(resourceType)
}

// GetResourcesRequest describes a read-only `kubectl get` against one workspace version.
type GetResourcesRequest struct {
	ResourceType string
	// Name is optional; when empty all objects of ResourceType are returned.
	Name string
	// Namespace is optional; when empty and Name is empty, all namespaces are queried.
	Namespace     string
	LabelSelector string
	// JSONPath and LabelPrefix are mutually exclusive output modes; the default is YAML.
	JSONPath    string
	LabelPrefix string
}

// ResourceLabels lists the labels of one object whose keys start with the requested prefix.
type ResourceLabels struct {
	Namespace string            `json:"namespace,omitempty"`
	Name      string            `json:"name"`
	Labels    map[string]string `json:"labels"`
}

// GetResourcesResult holds the output of GetResources.
type GetResourcesResult struct {
	// Command is the equivalent kubectl command, for transparency.
	Command string `json:"command"`
	// Output is YAML or jsonpath text; empty in label-prefix mode.
	Output string `json:"output,omitempty"`
	// Labels is set in label-prefix mode.
	Labels     []ResourceLabels `json:"labels,omitempty"`
	Truncated  bool             `json:"truncated,omitempty"`
	TotalBytes int              `json:"totalBytes,omitempty"`
}

// GetResources runs a read-only `kubectl get` and returns YAML, jsonpath output, or labels filtered by key prefix.
func (s *Service) GetResources(ctx context.Context, workspaceName, versionID string, req GetResourcesRequest) (*GetResourcesResult, error) {
	args, err := buildGetResourcesArgs(req)
	if err != nil {
		return nil, err
	}

	exec, err := s.GetExecutorContext(ctx, workspaceName, versionID)
	if err != nil {
		return nil, err
	}

	stdout, stderr, err := utils.ExecKubectl(exec, args...)
	if err != nil {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		if req.Name != "" && req.Namespace == "" && strings.Contains(msg, "NotFound") {
			msg += " (if this is a namespaced resource, pass namespace)"
		}
		return nil, fmt.Errorf("%s failed: %s", formatKubectlCommand(args), msg)
	}

	res := &GetResourcesResult{Command: formatKubectlCommand(args)}
	if req.LabelPrefix != "" {
		res.Labels, err = filterLabelsByPrefix(stdout, req.LabelPrefix)
		if err != nil {
			return nil, fmt.Errorf("parse kubectl output: %w", err)
		}
		return res, nil
	}

	res.TotalBytes = len(stdout)
	res.Output = stdout
	if len(stdout) > MaxGetResourcesOutputBytes {
		cut := stdout[:MaxGetResourcesOutputBytes]
		if i := strings.LastIndexByte(cut, '\n'); i > 0 {
			cut = cut[:i+1]
		}
		res.Output = cut
		res.Truncated = true
	}
	return res, nil
}

// formatKubectlCommand renders args as a copy-pasteable shell command, single-quoting
// arguments that contain shell metacharacters.
func formatKubectlCommand(args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "kubectl")
	for _, a := range args {
		if a != "" && strings.Trim(a, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,") == "" {
			parts = append(parts, a)
			continue
		}
		parts = append(parts, "'"+strings.ReplaceAll(a, "'", `'\''`)+"'")
	}
	return strings.Join(parts, " ")
}

func buildGetResourcesArgs(req GetResourcesRequest) ([]string, error) {
	if err := utils.ValidateK8sName("resourceType", req.ResourceType); err != nil {
		return nil, err
	}
	if isBlockedResourceType(req.ResourceType) {
		return nil, fmt.Errorf("resourceType %q is not allowed because it may contain credentials", req.ResourceType)
	}
	if req.Name != "" {
		if err := utils.ValidateK8sName("name", req.Name); err != nil {
			return nil, err
		}
	}
	if req.Namespace != "" {
		if err := utils.ValidateK8sName("namespace", req.Namespace); err != nil {
			return nil, err
		}
	}
	if req.LabelSelector != "" {
		if strings.HasPrefix(req.LabelSelector, "-") {
			return nil, fmt.Errorf("invalid labelSelector %q", req.LabelSelector)
		}
		if _, err := labels.Parse(req.LabelSelector); err != nil {
			return nil, fmt.Errorf("invalid labelSelector %q: %v", req.LabelSelector, err)
		}
	}
	req.JSONPath = strings.TrimPrefix(req.JSONPath, "jsonpath=")
	if req.JSONPath != "" && req.LabelPrefix != "" {
		return nil, fmt.Errorf("jsonpath and labelPrefix cannot be used together")
	}
	if req.JSONPath != "" && (len(req.JSONPath) > maxJSONPathLen || strings.ContainsAny(req.JSONPath, "\n\r")) {
		return nil, fmt.Errorf("jsonpath must be a single line of at most %d characters", maxJSONPathLen)
	}
	if req.LabelPrefix != "" && !labelPrefixRe.MatchString(req.LabelPrefix) {
		return nil, fmt.Errorf("invalid labelPrefix %q", req.LabelPrefix)
	}

	args := []string{"get"}
	switch {
	case req.Namespace != "":
		args = append(args, "-n", req.Namespace)
	case req.Name == "":
		args = append(args, "-A")
	}
	if req.LabelSelector != "" {
		args = append(args, "-l", req.LabelSelector)
	}
	switch {
	case req.JSONPath != "":
		args = append(args, "-o", "jsonpath="+req.JSONPath)
	case req.LabelPrefix != "":
		args = append(args, "-o", "json")
	default:
		args = append(args, "-o", "yaml")
	}
	args = append(args, "--", req.ResourceType)
	if req.Name != "" {
		args = append(args, req.Name)
	}
	return args, nil
}

type labeledObject struct {
	Metadata struct {
		Name      string            `json:"name"`
		Namespace string            `json:"namespace"`
		Labels    map[string]string `json:"labels"`
	} `json:"metadata"`
}

func filterLabelsByPrefix(raw, prefix string) ([]ResourceLabels, error) {
	var doc struct {
		labeledObject
		Items []labeledObject `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, err
	}
	objects := doc.Items
	if doc.Items == nil && doc.Metadata.Name != "" {
		objects = []labeledObject{doc.labeledObject}
	}

	out := make([]ResourceLabels, 0, len(objects))
	for _, obj := range objects {
		matched := map[string]string{}
		for k, v := range obj.Metadata.Labels {
			if strings.HasPrefix(k, prefix) {
				matched[k] = v
			}
		}
		out = append(out, ResourceLabels{Namespace: obj.Metadata.Namespace, Name: obj.Metadata.Name, Labels: matched})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}
