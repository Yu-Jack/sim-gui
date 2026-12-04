package service

import (
	"context"
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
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
	if s.ExecCache != nil && s.Kubernetes == nil {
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
		if s.Runtime == nil {
			return nil, fmt.Errorf("simulator runtime is not initialized")
		}
		containerExec := &simruntime.Executor{Runtime: s.Runtime, Name: instanceName}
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
	if s.Kubernetes != nil {
		running, err := s.Kubernetes.CodeServerRunning(ctx)
		if err != nil {
			fmt.Printf("Failed to check code-server: %v\n", err)
			return nil
		}
		if !running {
			return nil
		}
		return executor.WithContext(ctx, &simruntime.CodeServerExecutor{Runtime: s.Kubernetes})
	}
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
	if v.Type == model.VersionTypeRuntime || s.Runtime == nil {
		return false
	}
	instanceName := fmt.Sprintf("%s-%s", workspaceName, v.ID)
	running, err := s.Runtime.Running(context.Background(), instanceName)
	if err != nil {
		fmt.Printf("Failed to check simulator %s: %v\n", instanceName, err)
	}
	return err == nil && running
}

// MonitorReadyState watches simulator logs asynchronously and marks the version ready once loaded.
func (s *Service) MonitorReadyState(workspaceName, versionID, instanceName string) {
	go func() {
		if err := s.Runtime.WaitReady(context.Background(), instanceName); err == nil {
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
	unlock := s.LockWorkspace(workspaceName)
	version, err := s.GetVersion(workspaceName, versionID)
	if err != nil {
		unlock()
		return err
	}
	if version.Type == model.VersionTypeRuntime {
		unlock()
		return nil
	}
	if s.Runtime == nil {
		unlock()
		return fmt.Errorf("simulator runtime is not initialized")
	}

	instanceName := fmt.Sprintf("%s-%s", workspaceName, versionID)

	finishStart := func() error {
		if version.Ready && s.Kubernetes == nil {
			return nil
		}
		if waitReady {
			if err := s.Runtime.WaitReady(ctx, instanceName); err != nil {
				return fmt.Errorf("waiting for simulator ready: %w", err)
			}
			return s.MarkVersionReady(workspaceName, versionID)
		}
		s.MonitorReadyState(workspaceName, versionID, instanceName)
		return nil
	}

	s.InvalidateVersionCache(workspaceName, versionID)
	if err := s.Runtime.Start(ctx, instanceName, version.BundlePath); err != nil {
		unlock()
		return err
	}
	unlock()
	return finishStart()
}
