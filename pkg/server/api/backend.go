package api

import (
	"context"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func (s *Server) ListWorkspaces() ([]model.Workspace, error) {
	return s.store.ListWorkspaces()
}

func (s *Server) DataDir() string {
	return s.dataDir
}

func (s *Server) GetVersion(workspaceName, versionID string) (*model.Version, error) {
	return s.getVersion(workspaceName, versionID)
}

func (s *Server) IsVersionRunning(workspaceName string, v model.Version) bool {
	return s.isVersionRunning(workspaceName, v)
}

func (s *Server) GetCodeServerExecutorContext(ctx context.Context) executor.Executor {
	return s.getCodeServerExecutorContext(ctx)
}

func (s *Server) InvalidateVersionCache(workspaceName, versionID string) {
	s.invalidateVersionCache(workspaceName, versionID)
}

func (s *Server) BuildWorkspaceKubeconfig(workspaceName, versionIDFilter string) ([]byte, []string, error) {
	return s.buildWorkspaceKubeconfig(workspaceName, versionIDFilter)
}

func (s *Server) CollectResourceHistory(workspaceName, resourceRef string) ([]ResourceVersionResult, error) {
	return s.collectResourceHistory(workspaceName, resourceRef)
}

func (s *Server) CheckLiveMigration(workspaceName, versionID, namespace, podName string) LiveMigrationCheckResult {
	return s.checkLiveMigration(workspaceName, versionID, namespace, podName)
}
