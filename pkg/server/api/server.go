package api

import (
	"net/http"

	"github.com/Yu-Jack/sim-gui/pkg/server/api/codeserver"
	apidiag "github.com/Yu-Jack/sim-gui/pkg/server/api/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/migration"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/update"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/version"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/workspace"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
)

type Server struct {
	workspace   *workspace.Handler
	version     *version.Handler
	diagnostics *apidiag.Handler
	migration   *migration.Handler
	codeserver  *codeserver.Handler
	update      *update.Handler
}

func NewServer(svc *service.Service, stores ...*sharestore.Store) *Server {
	var shares *sharestore.Store
	if len(stores) > 0 {
		shares = stores[0]
	}
	return &Server{
		workspace:   workspace.NewHandler(svc, shares),
		version:     version.NewHandler(svc),
		diagnostics: apidiag.NewHandler(svc),
		migration:   migration.NewHandler(svc),
		codeserver:  codeserver.NewHandler(svc),
		update:      update.NewHandler(svc),
	}
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	s.workspace.RegisterRoutes(mux)
	s.version.RegisterRoutes(mux)
	s.diagnostics.RegisterRoutes(mux)
	s.migration.RegisterRoutes(mux)
	s.codeserver.RegisterRoutes(mux)
	s.update.RegisterRoutes(mux)
}

func (s *Server) CleanupUploads() error {
	return s.version.CleanupUploads()
}
