package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

var ErrOutsideWorkspaceScope = errors.New("workspace is outside the authorized chat scope")

type workspaceScopedBackend struct {
	Backend
	workspace string
}

func WorkspaceScopedReadOnlyBackend(backend Backend, workspace string) Backend {
	return workspaceScopedBackend{Backend: backend, workspace: workspace}
}

func (b workspaceScopedBackend) inScope(workspace string) bool {
	return workspace == b.workspace
}

func (b workspaceScopedBackend) ListWorkspaces() ([]model.Workspace, error) {
	workspaces, err := b.Backend.ListWorkspaces()
	if err != nil {
		return nil, err
	}
	for _, workspace := range workspaces {
		if workspace.Name == b.workspace {
			return []model.Workspace{redactWorkspacePaths(workspace)}, nil
		}
	}
	return []model.Workspace{}, nil
}

func (b workspaceScopedBackend) GetDataDir() string {
	return ""
}

func (b workspaceScopedBackend) GetVersion(workspace, versionID string) (*model.Version, error) {
	if !b.inScope(workspace) {
		return nil, ErrOutsideWorkspaceScope
	}
	version, err := b.Backend.GetVersion(workspace, versionID)
	if err != nil {
		return nil, err
	}
	redacted := redactVersionPaths(*version)
	return &redacted, nil
}

func (b workspaceScopedBackend) IsVersionRunning(workspace string, version model.Version) bool {
	return b.inScope(workspace) && b.Backend.IsVersionRunning(workspace, version)
}

func (b workspaceScopedBackend) GetExecutorContext(ctx context.Context, workspace, versionID string) (executor.Executor, error) {
	if !b.inScope(workspace) {
		return nil, ErrOutsideWorkspaceScope
	}
	return b.Backend.GetExecutorContext(ctx, workspace, versionID)
}

func (b workspaceScopedBackend) CodeServerPath(workspace, versionID string) string {
	if !b.inScope(workspace) {
		return ""
	}
	return b.Backend.CodeServerPath(workspace, versionID)
}

func (b workspaceScopedBackend) InvalidateVersionCache(workspace, versionID string) error {
	if b.inScope(workspace) {
		return b.Backend.InvalidateVersionCache(workspace, versionID)
	}
	return nil
}

func (b workspaceScopedBackend) BuildWorkspaceKubeconfig(string, string) ([]byte, []string, error) {
	return nil, nil, fmt.Errorf("kubeconfig access is not available in shared chat")
}

func (b workspaceScopedBackend) CollectResourceHistory(ctx context.Context, workspace, resourceRef string) ([]service.ResourceVersionResult, error) {
	if !b.inScope(workspace) {
		return nil, ErrOutsideWorkspaceScope
	}
	parts := strings.Split(resourceRef, "/")
	if len(parts) == 2 && service.IsBlockedResourceType(parts[0]) ||
		len(parts) == 3 && service.IsBlockedResourceType(parts[1]) {
		return nil, fmt.Errorf("Kubernetes Secret resources are not available in shared chat")
	}
	return b.Backend.CollectResourceHistory(ctx, workspace, resourceRef)
}

func (b workspaceScopedBackend) CheckLiveMigration(ctx context.Context, workspace, versionID, namespace, podName string) service.LiveMigrationCheckResult {
	if !b.inScope(workspace) {
		return service.LiveMigrationCheckResult{Error: ErrOutsideWorkspaceScope.Error()}
	}
	return b.Backend.CheckLiveMigration(ctx, workspace, versionID, namespace, podName)
}

func (b workspaceScopedBackend) GetResources(ctx context.Context, workspace, versionID string, req service.GetResourcesRequest) (*service.GetResourcesResult, error) {
	if !b.inScope(workspace) {
		return nil, ErrOutsideWorkspaceScope
	}
	return b.Backend.GetResources(ctx, workspace, versionID, req)
}

func (b workspaceScopedBackend) GetVMPods(ctx context.Context, workspace, versionID, namespace, vmName string) service.VirtualMachinePodsResult {
	if !b.inScope(workspace) {
		return service.VirtualMachinePodsResult{VMName: vmName, Error: ErrOutsideWorkspaceScope.Error()}
	}
	return b.Backend.GetVMPods(ctx, workspace, versionID, namespace, vmName)
}

func (b workspaceScopedBackend) ImportBundles(context.Context, service.ImportBundlesRequest) (*service.ImportBundlesResult, error) {
	return nil, fmt.Errorf("bundle import is not available in shared chat")
}

func (b workspaceScopedBackend) StartVersionSimulator(context.Context, string, string, bool) error {
	return fmt.Errorf("simulator actions are not available in shared chat")
}

func redactWorkspacePaths(workspace model.Workspace) model.Workspace {
	for i := range workspace.Versions {
		workspace.Versions[i] = redactVersionPaths(workspace.Versions[i])
	}
	return workspace
}

func redactVersionPaths(version model.Version) model.Version {
	version.Path = ""
	version.BundlePath = ""
	version.KubeconfigPath = ""
	return version
}
