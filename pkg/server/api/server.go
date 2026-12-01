package api

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/codeserver"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/core"
	apidiag "github.com/Yu-Jack/sim-gui/pkg/server/api/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/migration"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/update"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/version"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/workspace"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

type (
	ResourceVersionResult    = workspace.ResourceVersionResult
	LiveMigrationCheckResult = migration.LiveMigrationCheckResult
)

type Server struct {
	deps        *core.Deps
	workspace   *workspace.Handler
	version     *version.Handler
	diagnostics *apidiag.Handler
	migration   *migration.Handler
	codeserver  *codeserver.Handler
	update      *update.Handler
}

func NewServer(store store.Storage, dataDir string, upd *updater.Updater) (*Server, error) {
	cli, err := docker.NewClient(context.Background())
	if err != nil {
		return nil, err
	}

	// Pull code-server image
	if err := cli.PullImage("codercom/code-server:latest"); err != nil {
		fmt.Printf("Failed to pull code-server image: %v\n", err)
	}

	if err := cli.PullImage("rancher/support-bundle-kit:master-head"); err != nil {
		fmt.Printf("Failed to pull support-bundle-kit image: %v\n", err)
	}

	deps := &core.Deps{
		Store:     store,
		DataDir:   dataDir,
		Docker:    cli,
		Cleaner:   docker.NewCleaner(cli),
		Updater:   upd,
		ExecCache: executor.NewExecCache(core.ParseExecCacheMaxBytes()),
	}

	return &Server{
		deps:        deps,
		workspace:   workspace.NewHandler(deps),
		version:     version.NewHandler(deps),
		diagnostics: apidiag.NewHandler(deps),
		migration:   migration.NewHandler(deps),
		codeserver:  codeserver.NewHandler(deps),
		update:      update.NewHandler(deps),
	}, nil
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	s.workspace.RegisterRoutes(mux)
	s.version.RegisterRoutes(mux)
	s.diagnostics.RegisterRoutes(mux)
	s.migration.RegisterRoutes(mux)
	s.codeserver.RegisterRoutes(mux)
	s.update.RegisterRoutes(mux)
}
