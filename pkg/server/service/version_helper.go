package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

var errStartSuperseded = errors.New("simulator start was superseded or stopped")

type readyMonitor struct {
	token  string
	cancel context.CancelFunc
}

// ReadinessWaitError means the start request succeeded but readiness was not confirmed.
type ReadinessWaitError struct {
	Err error
}

func (e *ReadinessWaitError) Error() string {
	return fmt.Sprintf("waiting for simulator ready: %v (the simulator may still be running; check its status)", e.Err)
}

func (e *ReadinessWaitError) Unwrap() error { return e.Err }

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

func (s *Service) InvalidateVersionCache(workspaceName, versionID string) error {
	if s.redisExecCache != nil {
		return s.invalidateRedisExecCache()
	}
	if s.ExecCache != nil {
		s.ExecCache.InvalidateScope(versionCacheScope(workspaceName, versionID))
	}
	return nil
}

func (s *Service) InvalidateWorkspaceCache(workspaceName string) error {
	if s.redisExecCache != nil {
		return s.invalidateRedisExecCache()
	}
	if s.ExecCache != nil {
		s.ExecCache.InvalidatePrefix(workspaceName + "/")
	}
	return nil
}

func (s *Service) ClearExecCache() error {
	if s.redisExecCache != nil {
		return s.invalidateRedisExecCache()
	}
	if s.ExecCache != nil {
		s.ExecCache.Clear()
	}
	return nil
}

func (s *Service) invalidateRedisExecCache() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.redisExecCache.Invalidate(ctx)
}

func (s *Service) ResetVersionReadyState(workspaceName, versionID string) error {
	err := s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i, v := range ws.Versions {
			if v.ID == versionID {
				ws.Versions[i].Ready = false
				ws.Versions[i].StartPhase = "stopped"
				ws.Versions[i].StartTime = nil
				break
			}
		}
		return nil
	})
	if err == nil {
		s.cancelReadyMonitor(workspaceName, versionID)
	}
	return err
}

func (s *Service) updateStart(workspaceName, versionID string, started time.Time, phase string, ready bool) error {
	return s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i, v := range ws.Versions {
			if v.ID == versionID && v.StartTime != nil && v.StartTime.Equal(started) {
				if phase == "initializing" && v.StartPhase == "ready" {
					return nil
				}
				ws.Versions[i].StartPhase = phase
				if ready {
					ws.Versions[i].Ready = true
				}
				return nil
			}
		}
		return errStartSuperseded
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
		instanceName := s.InstanceName(workspaceName, versionID)
		if s.Runtime == nil {
			return nil, fmt.Errorf("simulator runtime is not initialized")
		}
		containerExec := &simruntime.Executor{Runtime: s.Runtime, Name: instanceName}
		if s.redisExecCache != nil {
			start := ""
			if targetVersion.StartTime != nil {
				start = targetVersion.StartTime.UTC().Format(time.RFC3339Nano)
			}
			scope := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t",
				versionCacheScope(workspaceName, versionID),
				targetVersion.CreatedAt.UTC().Format(time.RFC3339Nano), start, targetVersion.StartPhase, targetVersion.Ready)
			exec = executor.NewRedisCachedExecutor(containerExec, s.redisExecCache, scope)
		} else if s.ExecCache != nil {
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
	instanceName := s.InstanceName(workspaceName, v.ID)
	running, err := s.Runtime.Running(context.Background(), instanceName)
	if err != nil {
		fmt.Printf("Failed to check simulator %s: %v\n", instanceName, err)
	}
	return err == nil && running
}

// MonitorReadyState deduplicates readiness watchers and ignores superseded starts.
func (s *Service) MonitorReadyState(workspaceName, versionID, instanceName string, started time.Time) {
	key := versionCacheScope(workspaceName, versionID)
	token := started.Format(time.RFC3339Nano)
	s.readyMonitorMu.Lock()
	if s.readyMonitors == nil {
		s.readyMonitors = make(map[string]readyMonitor)
	}
	existing, exists := s.readyMonitors[key]
	if exists && existing.token == token {
		s.readyMonitorMu.Unlock()
		return
	}
	if exists {
		existing.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupWarningAfter)
	s.readyMonitors[key] = readyMonitor{token: token, cancel: cancel}
	s.readyMonitorMu.Unlock()
	go func() {
		defer cancel()
		defer func() {
			s.readyMonitorMu.Lock()
			if current, ok := s.readyMonitors[key]; ok && current.token == token {
				delete(s.readyMonitors, key)
			}
			s.readyMonitorMu.Unlock()
		}()
		if err := s.Runtime.WaitReady(ctx, instanceName); err == nil {
			if markErr := s.updateStart(workspaceName, versionID, started, "ready", true); markErr != nil && !errors.Is(markErr, errStartSuperseded) {
				log.Printf("Failed to mark version ready: %v", markErr)
			}
		} else if !errors.Is(ctx.Err(), context.Canceled) {
			log.Printf("Monitor ready state failed: %v", err)
		}
	}()
}

func (s *Service) cancelReadyMonitor(workspaceName, versionID string) {
	s.readyMonitorMu.Lock()
	defer s.readyMonitorMu.Unlock()
	key := versionCacheScope(workspaceName, versionID)
	if monitor, ok := s.readyMonitors[key]; ok {
		delete(s.readyMonitors, key)
		monitor.cancel()
	}
}

func (s *Service) setStartInProgress(workspaceName, versionID string, active bool) {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	key := versionCacheScope(workspaceName, versionID)
	if active {
		if s.starts == nil {
			s.starts = make(map[string]bool)
		}
		s.starts[key] = true
	} else {
		delete(s.starts, key)
	}
}

func (s *Service) startInProgress(workspaceName, versionID string) bool {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	return s.starts[versionCacheScope(workspaceName, versionID)]
}

// StartVersionSimulator starts (or builds and runs) the simulator container for a support bundle version.
// When waitReady is true, it blocks until resources finish loading and marks the version ready.
func (s *Service) StartVersionSimulator(ctx context.Context, workspaceName, versionID string, waitReady bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock, err := s.LockWorkspace(ctx, workspaceName)
	if err != nil {
		return err
	}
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

	instanceName := s.InstanceName(workspaceName, versionID)
	started := time.Now().UTC()
	if err := s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i := range ws.Versions {
			if ws.Versions[i].ID == versionID {
				ws.Versions[i].StartPhase = "starting"
				ws.Versions[i].StartTime = &started
				return nil
			}
		}
		return fmt.Errorf("version %s not found", versionID)
	}); err != nil {
		unlock()
		return err
	}
	s.cancelReadyMonitor(workspaceName, versionID)
	s.setStartInProgress(workspaceName, versionID, true)

	if err := s.InvalidateVersionCache(workspaceName, versionID); err != nil {
		stateErr := s.updateStart(workspaceName, versionID, started, "failed", false)
		s.setStartInProgress(workspaceName, versionID, false)
		unlock()
		return errors.Join(err, stateErr)
	}
	if err := s.Runtime.Start(ctx, instanceName, version.BundlePath); err != nil {
		stateErr := s.updateStart(workspaceName, versionID, started, "failed", false)
		s.setStartInProgress(workspaceName, versionID, false)
		unlock()
		return errors.Join(err, stateErr)
	}
	if err := s.updateStart(workspaceName, versionID, started, "initializing", false); err != nil {
		s.setStartInProgress(workspaceName, versionID, false)
		unlock()
		s.MonitorReadyState(workspaceName, versionID, instanceName, started)
		return &ReadinessWaitError{Err: fmt.Errorf("save startup state: %w", err)}
	}
	s.setStartInProgress(workspaceName, versionID, false)
	unlock()
	if version.Ready && s.Kubernetes == nil {
		return nil
	}
	if waitReady {
		if err := s.Runtime.WaitReady(ctx, instanceName); err != nil {
			current, lookupErr := s.GetVersion(workspaceName, versionID)
			if lookupErr == nil && current.StartTime != nil && current.StartTime.Equal(started) {
				s.MonitorReadyState(workspaceName, versionID, instanceName, started)
			}
			return &ReadinessWaitError{Err: err}
		}
		if err := s.updateStart(workspaceName, versionID, started, "ready", true); err != nil {
			return &ReadinessWaitError{Err: err}
		}
		return nil
	}
	s.MonitorReadyState(workspaceName, versionID, instanceName, started)
	return nil
}
