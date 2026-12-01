package core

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

func (d *Deps) InvalidateVersionCache(workspaceName, versionID string) {
	if d.ExecCache != nil {
		d.ExecCache.InvalidateScope(versionCacheScope(workspaceName, versionID))
	}
}

func (d *Deps) InvalidateWorkspaceCache(workspaceName string) {
	if d.ExecCache != nil {
		d.ExecCache.InvalidatePrefix(workspaceName + "/")
	}
}

func (d *Deps) ClearExecCache() {
	if d.ExecCache != nil {
		d.ExecCache.Clear()
	}
}

func (d *Deps) ResetVersionReadyState(workspaceName, versionID string) error {
	ws, err := d.Store.GetWorkspace(workspaceName)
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
		if err := d.Store.UpdateWorkspace(*ws); err != nil {
			return err
		}
	}

	return nil
}

func (d *Deps) MarkVersionReady(workspaceName, versionID string) error {
	ws, err := d.Store.GetWorkspace(workspaceName)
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
		if err := d.Store.UpdateWorkspace(*ws); err != nil {
			return err
		}
	}

	return nil
}

func (d *Deps) GetVersion(workspaceName, versionID string) (*model.Version, error) {
	ws, err := d.Store.GetWorkspace(workspaceName)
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

func (d *Deps) GetExecutor(workspaceName, versionID string) (executor.Executor, error) {
	return d.GetExecutorContext(context.Background(), workspaceName, versionID)
}

func (d *Deps) GetExecutorContext(ctx context.Context, workspaceName, versionID string) (executor.Executor, error) {
	targetVersion, err := d.GetVersion(workspaceName, versionID)
	if err != nil {
		return nil, err
	}

	var exec executor.Executor
	if targetVersion.Type == model.VersionTypeRuntime {
		exec = executor.NewRuntimeExecutor(targetVersion.KubeconfigPath)
	} else {
		// Default to support bundle (immutable snapshot, safe to cache read-only kubectl calls)
		instanceName := fmt.Sprintf("%s-%s", workspaceName, versionID)
		containerExec := executor.NewContainerExecutor(d.Docker, instanceName)
		if d.ExecCache != nil {
			exec = executor.NewCachedExecutor(containerExec, d.ExecCache, versionCacheScope(workspaceName, versionID))
		} else {
			exec = containerExec
		}
	}

	return executor.WithContext(ctx, exec), nil
}

func (d *Deps) GetCodeServerExecutorContext(ctx context.Context) executor.Executor {
	if d.Docker == nil {
		return nil
	}
	const codeServerInstance = "sim-cli-code-server"
	containers, err := d.Docker.FindRunningContainer(codeServerInstance)
	if err != nil || len(containers) == 0 {
		return nil
	}
	return executor.WithContext(ctx, executor.NewContainerExecutor(d.Docker, codeServerInstance))
}

// IsVersionRunning reports whether a version's simulator container is currently running.
func (d *Deps) IsVersionRunning(workspaceName string, v model.Version) bool {
	if v.Type == model.VersionTypeRuntime || d.Docker == nil {
		return false
	}
	instanceName := fmt.Sprintf("%s-%s", workspaceName, v.ID)
	containers, err := d.Docker.FindRunningContainer(instanceName)
	return err == nil && len(containers) > 0
}
