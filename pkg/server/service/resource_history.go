package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type ResourceVersionResult struct {
	VersionID string `json:"versionID"`
	Content   string `json:"content"`
	Error     string `json:"error,omitempty"`
	Status    string `json:"status"` // "found", "not_found", "stopped", "error"
	// Labels holds metadata.labels of the found resource so clients can compare
	// label sets (e.g. node cpu-model labels) without parsing YAML.
	Labels map[string]string `json:"labels,omitempty"`
}

func (s *Service) CollectResourceHistory(ctx context.Context, name, resource string) ([]ResourceVersionResult, error) {
	ws, err := s.Store.GetWorkspace(name)
	if err != nil {
		return nil, err
	}

	var results []ResourceVersionResult

	for _, v := range ws.Versions {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if v.Type != model.VersionTypeRuntime {
			instanceName := fmt.Sprintf("%s-%s", name, v.ID)
			running, err := s.Runtime.Running(ctx, instanceName)
			if err != nil {
				results = append(results, ResourceVersionResult{
					VersionID: v.ID,
					Status:    "error",
					Error:     err.Error(),
				})
				continue
			}
			if !running {
				results = append(results, ResourceVersionResult{
					VersionID: v.ID,
					Status:    "stopped",
					Error:     "Container not running",
				})
				continue
			}
		}

		exec, err := s.GetExecutorContext(ctx, name, v.ID)
		if err != nil {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "error",
				Error:     err.Error(),
			})
			continue
		}

		// Execute kubectl get <resource> -o yaml
		// Support format: namespace/type/name or type/name
		parts := strings.Split(resource, "/")
		var args []string
		if len(parts) == 3 {
			namespace := parts[0]
			resourceType := parts[1]
			resourceName := parts[2]
			if err := utils.ValidateK8sName("namespace", namespace); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceName", resourceName); err != nil {
				return nil, err
			}
			args = []string{"get", "-n", namespace, "-o", "yaml", "--", resourceType, resourceName}
		} else if len(parts) == 2 {
			resourceType := parts[0]
			resourceName := parts[1]
			if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceName", resourceName); err != nil {
				return nil, err
			}
			args = []string{"get", "-o", "yaml", "--", resourceType, resourceName}
		} else {
			return nil, fmt.Errorf("invalid resource format %q: expected type/name or namespace/type/name", resource)
		}

		stdout, stderr, err := utils.ExecKubectl(exec, args...)

		if err != nil {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "error",
				Error:     err.Error(),
			})
			continue
		}

		if stderr != "" {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "not_found",
				Error:     stderr,
			})
			continue
		}

		found := ResourceVersionResult{
			VersionID: v.ID,
			Status:    "found",
			Content:   stdout,
		}
		if labels, err := labelsFromYAML(stdout); err != nil {
			found.Error = fmt.Sprintf("failed to parse metadata.labels: %v", err)
		} else {
			found.Labels = labels
		}
		results = append(results, found)
	}

	return results, nil
}

// GetResourceYAML fetches the YAML representation of a single Kubernetes resource
// in a specific workspace version using the cached, context-aware executor.
func (s *Service) GetResourceYAML(ctx context.Context, workspaceName, versionID, resourceType, resourceName, namespace string) (string, error) {
	if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
		return "", err
	}
	if err := utils.ValidateK8sName("resourceName", resourceName); err != nil {
		return "", err
	}
	if namespace != "" {
		if err := utils.ValidateK8sName("namespace", namespace); err != nil {
			return "", err
		}
	}

	exec, err := s.GetExecutorContext(ctx, workspaceName, versionID)
	if err != nil {
		return "", err
	}

	args := []string{"get"}
	if namespace != "" {
		args = append(args, "-n", namespace)
	}
	args = append(args, "-o", "yaml", "--", resourceType, resourceName)

	stdout, stderr, err := utils.ExecKubectl(exec, args...)
	if err != nil {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("failed to get %s/%s: %s", resourceType, resourceName, msg)
	}
	if strings.TrimSpace(stdout) == "" {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = "resource not found"
		}
		return "", fmt.Errorf("%s", msg)
	}
	return stdout, nil
}
