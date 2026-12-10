package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

const startupWarningAfter = 30 * time.Minute

type SimulatorStatus struct {
	Running     bool   `json:"running"`
	Ready       bool   `json:"ready"`
	Active      bool   `json:"active"`
	Phase       string `json:"phase"`
	SlowStartup bool   `json:"slowStartup"`
}

// SimulatorStatus reports observed state. Slow startup is a warning, not a failure.
func (s *Service) SimulatorStatus(ctx context.Context, workspaceName, versionID string) (SimulatorStatus, error) {
	version, err := s.GetVersion(workspaceName, versionID)
	if err != nil {
		return SimulatorStatus{}, err
	}
	if version.Type == model.VersionTypeRuntime {
		return SimulatorStatus{Running: true, Ready: true, Active: true, Phase: "ready"}, nil
	}
	if s.Runtime == nil {
		return SimulatorStatus{}, fmt.Errorf("simulator runtime is not initialized")
	}
	name := s.InstanceName(workspaceName, versionID)
	running, err := s.Runtime.Running(ctx, name)
	if err != nil {
		return SimulatorStatus{}, err
	}
	active := running
	ready := running && version.Ready
	if s.Kubernetes != nil {
		active, err = s.Kubernetes.Active(ctx, name)
		if err != nil {
			return SimulatorStatus{}, err
		}
		ready, err = s.Kubernetes.Ready(ctx, name)
		if err != nil {
			return SimulatorStatus{}, err
		}
		ready = running && ready
	}
	if s.Kubernetes == nil && running && !ready && version.StartTime == nil && version.StartPhase == "" {
		observed := time.Now().UTC()
		if err := s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
			for i := range ws.Versions {
				v := &ws.Versions[i]
				if v.ID == versionID && v.StartTime == nil && v.StartPhase == "" {
					v.StartTime = &observed
					v.StartPhase = "initializing"
				}
			}
			return nil
		}); err != nil {
			return SimulatorStatus{}, fmt.Errorf("record simulator observation: %w", err)
		}
		version, err = s.GetVersion(workspaceName, versionID)
		if err != nil {
			return SimulatorStatus{}, err
		}
	}
	status := SimulatorStatus{Running: running, Ready: ready, Active: active}
	switch {
	case ready:
		status.Phase = "ready"
	case running:
		status.Phase = "initializing"
	case version.StartPhase == "starting" && (active || s.startInProgress(workspaceName, versionID)):
		status.Phase = "starting"
		status.Active = true
	case active:
		status.Phase = "starting"
	case version.StartPhase == "failed":
		status.Phase = "failed"
	case version.StartPhase == "starting":
		status.Phase = "unknown"
	case version.StartPhase == "initializing" && s.Kubernetes == nil:
		status.Phase = "failed"
	default:
		status.Phase = "stopped"
	}
	if version.StartTime != nil && (status.Phase == "starting" || status.Phase == "initializing" || status.Phase == "unknown") {
		status.SlowStartup = time.Since(*version.StartTime) >= startupWarningAfter
	}
	if running && !ready && s.Kubernetes == nil && version.StartTime != nil {
		s.MonitorReadyState(workspaceName, versionID, name, *version.StartTime)
	}
	return status, nil
}

func (s *Service) ClearVersionStart(workspaceName, versionID string) error {
	err := s.Store.MutateWorkspace(workspaceName, func(ws *model.Workspace) error {
		for i := range ws.Versions {
			if ws.Versions[i].ID == versionID {
				ws.Versions[i].StartPhase = "stopped"
				ws.Versions[i].StartTime = nil
				return nil
			}
		}
		return fmt.Errorf("version %s not found", versionID)
	})
	if err == nil {
		s.cancelReadyMonitor(workspaceName, versionID)
	}
	return err
}
