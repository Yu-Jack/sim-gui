package api

import (
	"context"
	"fmt"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

// CleanVersionResult represents the result of cleaning a single version
type CleanVersionResult struct {
	VersionID string
	Error     error
}

// ResetVersionReadyState resets the ready state for a version
func (s *Server) ResetVersionReadyState(workspaceName, versionID string) error {
	ws, err := s.store.GetWorkspace(workspaceName)
	if err != nil {
		return err
	}

	updated := false
	for i, v := range ws.Versions {
		if v.ID == versionID && v.Ready {
			ws.Versions[i].Ready = false
			updated = true
			break
		}
	}

	if updated {
		if err := s.store.UpdateWorkspace(*ws); err != nil {
			return err
		}
	}

	return nil
}

// MarkVersionReady marks a version as ready
func (s *Server) MarkVersionReady(workspaceName, versionID string) error {
	ws, err := s.store.GetWorkspace(workspaceName)
	if err != nil {
		return err
	}

	updated := false
	for i, v := range ws.Versions {
		if v.ID == versionID && !v.Ready {
			ws.Versions[i].Ready = true
			updated = true
			break
		}
	}

	if updated {
		if err := s.store.UpdateWorkspace(*ws); err != nil {
			return err
		}
	}

	return nil
}

// FormatCleanResults formats clean results into error messages
func FormatCleanResults(results []CleanVersionResult) []string {
	var errors []string
	for _, result := range results {
		if result.Error != nil {
			errors = append(errors, fmt.Sprintf("Version %s: %v", result.VersionID, result.Error))
		}
	}
	return errors
}

// HasVersionInWorkspace checks if a version exists in a workspace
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

func (s *Server) invalidateVersionCache(workspaceName, versionID string) {
	if s.execCache != nil {
		s.execCache.InvalidateScope(versionCacheScope(workspaceName, versionID))
	}
}

func (s *Server) invalidateWorkspaceCache(workspaceName string) {
	if s.execCache != nil {
		s.execCache.InvalidatePrefix(workspaceName + "/")
	}
}

func (s *Server) clearExecCache() {
	if s.execCache != nil {
		s.execCache.Clear()
	}
}

func (s *Server) GetExecutor(workspaceName, versionID string) (executor.Executor, error) {
	return s.GetExecutorContext(context.Background(), workspaceName, versionID)
}

func (s *Server) GetExecutorContext(ctx context.Context, workspaceName, versionID string) (executor.Executor, error) {
	ws, err := s.store.GetWorkspace(workspaceName)
	if err != nil {
		return nil, err
	}

	var targetVersion *model.Version
	for _, v := range ws.Versions {
		if v.ID == versionID {
			targetVersion = &v
			break
		}
	}

	if targetVersion == nil {
		return nil, fmt.Errorf("version %s not found in workspace %s", versionID, workspaceName)
	}

	var exec executor.Executor
	if targetVersion.Type == model.VersionTypeRuntime {
		exec = executor.NewRuntimeExecutor(targetVersion.KubeconfigPath)
	} else {
		// Default to support bundle (immutable snapshot, safe to cache read-only kubectl calls)
		instanceName := fmt.Sprintf("%s-%s", workspaceName, versionID)
		containerExec := executor.NewContainerExecutor(s.docker, instanceName)
		if s.execCache != nil {
			exec = executor.NewCachedExecutor(containerExec, s.execCache, versionCacheScope(workspaceName, versionID))
		} else {
			exec = containerExec
		}
	}

	return executor.WithContext(ctx, exec), nil
}

// isVersionRunning reports whether a version's simulator container is currently running.
// Runtime versions have no local simulator container and return false (handled separately by callers).
func (s *Server) isVersionRunning(workspaceName string, v model.Version) bool {
	if v.Type == model.VersionTypeRuntime || s.docker == nil {
		return false
	}
	instanceName := fmt.Sprintf("%s-%s", workspaceName, v.ID)
	containers, err := s.docker.FindRunningContainer(instanceName)
	return err == nil && len(containers) > 0
}
