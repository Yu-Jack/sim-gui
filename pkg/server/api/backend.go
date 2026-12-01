package api

import (
	"context"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func (s *Server) ListWorkspaces() ([]model.Workspace, error) {
	return s.deps.Store.ListWorkspaces()
}

func (s *Server) DataDir() string {
	return s.deps.DataDir
}

func (s *Server) GetVersion(workspaceName, versionID string) (*model.Version, error) {
	return s.deps.GetVersion(workspaceName, versionID)
}

func (s *Server) IsVersionRunning(workspaceName string, v model.Version) bool {
	return s.deps.IsVersionRunning(workspaceName, v)
}

func (s *Server) GetExecutorContext(ctx context.Context, workspaceName, versionID string) (executor.Executor, error) {
	return s.deps.GetExecutorContext(ctx, workspaceName, versionID)
}

func (s *Server) GetCodeServerExecutorContext(ctx context.Context) executor.Executor {
	return s.deps.GetCodeServerExecutorContext(ctx)
}

func (s *Server) InvalidateVersionCache(workspaceName, versionID string) {
	s.deps.InvalidateVersionCache(workspaceName, versionID)
}

func (s *Server) BuildWorkspaceKubeconfig(workspaceName, versionIDFilter string) ([]byte, []string, error) {
	return s.version.BuildWorkspaceKubeconfig(workspaceName, versionIDFilter)
}

func (s *Server) CollectResourceHistory(workspaceName, resourceRef string) ([]ResourceVersionResult, error) {
	return s.workspace.CollectResourceHistory(workspaceName, resourceRef)
}

func (s *Server) CheckLiveMigration(workspaceName, versionID, namespace, podName string) LiveMigrationCheckResult {
	return s.migration.CheckLiveMigration(workspaceName, versionID, namespace, podName)
}
