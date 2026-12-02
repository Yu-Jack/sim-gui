package service

import (
	"context"
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

// CleanVersionResult represents the result of cleaning a single version.
type CleanVersionResult struct {
	VersionID string
	Error     error
}

// FormatCleanResults formats clean results into error messages.
func FormatCleanResults(results []CleanVersionResult) []string {
	var errors []string
	for _, result := range results {
		if result.Error != nil {
			errors = append(errors, fmt.Sprintf("Version %s: %v", result.VersionID, result.Error))
		}
	}
	return errors
}

// HasVersionInWorkspace checks if a version exists in a workspace.
func HasVersionInWorkspace(ws *model.Workspace, versionID string) bool {
	for _, v := range ws.Versions {
		if v.ID == versionID {
			return true
		}
	}
	return false
}

func versionCacheScope(workspaceName, versionID string) string {
	return fmt.Sprintf("%s/%s", workspaceName, versionID)
}

func (s *Service) InvalidateVersionCache(workspaceName, versionID string) {
	if s.ExecCache != nil {
		s.ExecCache.InvalidateScope(versionCacheScope(workspaceName, versionID))
	}
}

func (s *Service) InvalidateWorkspaceCache(workspaceName string) {
	if s.ExecCache != nil {
		s.ExecCache.InvalidatePrefix(workspaceName + "/")
	}
}

func (s *Service) ClearExecCache() {
	if s.ExecCache != nil {
		s.ExecCache.Clear()
	}
}

func (s *Service) ResetVersionReadyState(workspaceName, versionID string) error {
	return s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i, v := range ws.Versions {
			if v.ID == versionID && v.Ready {
				ws.Versions[i].Ready = false
				break
			}
		}
		return nil
	})
}

func (s *Service) MarkVersionReady(workspaceName, versionID string) error {
	return s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i, v := range ws.Versions {
			if v.ID == versionID && !v.Ready {
				ws.Versions[i].Ready = true
				break
			}
		}
		return nil
	})
}

func (s *Service) GetVersion(workspaceName, versionID string) (*model.Version, error) {
	ws, err := s.Store.GetWorkspace(workspaceName)
	if err != nil {
		return nil, err
	}
	for i := range ws.Versions {
		if ws.Versions[i].ID == versionID {
			return &ws.Versions[i], nil
		}
	}
	return nil, fmt.Errorf("version %s not found in workspace %s", versionID, workspaceName)
}

func (s *Service) GetExecutorContext(ctx context.Context, workspaceName, versionID string) (executor.Executor, error) {
	targetVersion, err := s.GetVersion(workspaceName, versionID)
	if err != nil {
		return nil, err
	}

	var exec executor.Executor
	if targetVersion.Type == model.VersionTypeRuntime {
		exec = executor.NewRuntimeExecutor(targetVersion.KubeconfigPath)
	} else {
		// Default to support bundle (immutable snapshot, safe to cache read-only kubectl calls)
		instanceName := fmt.Sprintf("%s-%s", workspaceName, versionID)
		containerExec := executor.NewContainerExecutor(s.Docker, instanceName)
		if s.ExecCache != nil {
			exec = executor.NewCachedExecutor(containerExec, s.ExecCache, versionCacheScope(workspaceName, versionID))
		} else {
			exec = containerExec
		}
	}

	return executor.WithContext(ctx, exec), nil
}

// GetLatestAvailableExecutorContext returns a context-aware (and cached for
// support bundles) executor for the latest running or runtime version in a workspace.
func (s *Service) GetLatestAvailableExecutorContext(ctx context.Context, workspaceName string) (executor.Executor, error) {
	ws, err := s.Store.GetWorkspace(workspaceName)
	if err != nil {
		return nil, err
	}
	for i := len(ws.Versions) - 1; i >= 0; i-- {
		v := ws.Versions[i]
		if v.Type == model.VersionTypeRuntime || s.IsVersionRunning(workspaceName, v) {
			return s.GetExecutorContext(ctx, workspaceName, v.ID)
		}
	}
	return nil, fmt.Errorf("no running simulator or runtime cluster found")
}

func (s *Service) GetCodeServerExecutorContext(ctx context.Context) executor.Executor {
	if s.Docker == nil {
		return nil
	}
	const codeServerInstance = "sim-cli-code-server"
	containers, err := s.Docker.FindRunningContainer(codeServerInstance)
	if err != nil || len(containers) == 0 {
		return nil
	}
	return executor.WithContext(ctx, executor.NewContainerExecutor(s.Docker, codeServerInstance))
}

// IsVersionRunning reports whether a version's simulator container is currently running.
func (s *Service) IsVersionRunning(workspaceName string, v model.Version) bool {
	if v.Type == model.VersionTypeRuntime || s.Docker == nil {
		return false
	}
	instanceName := fmt.Sprintf("%s-%s", workspaceName, v.ID)
	containers, err := s.Docker.FindRunningContainer(instanceName)
	return err == nil && len(containers) > 0
}

// MonitorReadyState watches simulator logs asynchronously and marks the version ready once loaded.
func (s *Service) MonitorReadyState(workspaceName, versionID, instanceName string) {
	go func() {
		if err := s.Docker.WaitForLogMessage(instanceName, "All resources loaded successfully"); err == nil {
			if markErr := s.MarkVersionReady(workspaceName, versionID); markErr != nil {
				fmt.Printf("Failed to mark version ready: %v\n", markErr)
			}
		} else {
			fmt.Printf("Monitor ready state failed: %v\n", err)
		}
	}()
}

// StartVersionSimulator starts (or builds and runs) the simulator container for a support bundle version.
// When waitReady is true, it blocks until resources finish loading and marks the version ready.
func (s *Service) StartVersionSimulator(ctx context.Context, workspaceName, versionID string, waitReady bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	version, err := s.GetVersion(workspaceName, versionID)
	if err != nil {
		return err
	}
	if version.Type == model.VersionTypeRuntime {
		return nil
	}
	if s.Docker == nil {
		return fmt.Errorf("docker client is not initialized")
	}

	instanceName := fmt.Sprintf("%s-%s", workspaceName, versionID)

	containers, err := s.Docker.FindContainer(instanceName)
	if err != nil {
		return err
	}

	finishStart := func() error {
		if version.Ready {
			return nil
		}
		if waitReady {
			if err := s.Docker.WaitForLogMessage(instanceName, "All resources loaded successfully"); err != nil {
				return fmt.Errorf("waiting for simulator ready: %w", err)
			}
			return s.MarkVersionReady(workspaceName, versionID)
		}
		s.MonitorReadyState(workspaceName, versionID, instanceName)
		return nil
	}

	if len(containers) > 0 {
		container := containers[0]
		if container.State == "running" {
			return finishStart()
		}
		s.InvalidateVersionCache(workspaceName, versionID)
		if err := s.Docker.StartContainer(container.ID); err != nil {
			return fmt.Errorf("failed to start existing container: %w", err)
		}
		return finishStart()
	}

	s.InvalidateVersionCache(workspaceName, versionID)
	baseImage := "rancher/support-bundle-kit:master-head"
	if err := s.Docker.CreateImage(instanceName, version.BundlePath, baseImage); err != nil {
		return fmt.Errorf("failed to create image: %w", err)
	}
	if err := s.Docker.RunContainer(instanceName, version.BundlePath); err != nil {
		return fmt.Errorf("failed to run container: %w", err)
	}

	return finishStart()
}
