package service

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

const DefaultExecCacheMaxMB = 128

// Service holds transport-neutral runtime dependencies and core business operations
// shared by both REST API handlers (pkg/server/api/*) and MCP tools (pkg/server/mcp).
type Service struct {
	Store     store.Storage
	DataDir   string
	Docker    *docker.Client
	Runtime   simruntime.Runtime
	Updater   *updater.Updater
	ExecCache *executor.ExecCache

	wsLockMu sync.Mutex
	wsLocks  map[string]*sync.Mutex
}

// LockWorkspace serializes multi-step workspace operations (such as version ID
// allocation + file extraction or version deletion) for a single workspace.
func (s *Service) LockWorkspace(name string) func() {
	s.wsLockMu.Lock()
	if s.wsLocks == nil {
		s.wsLocks = make(map[string]*sync.Mutex)
	}
	mu, ok := s.wsLocks[name]
	if !ok {
		mu = &sync.Mutex{}
		s.wsLocks[name] = mu
	}
	s.wsLockMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

func New(st store.Storage, dataDir string, upd *updater.Updater) (*Service, error) {
	cli, err := docker.NewClient(context.Background())
	if err != nil {
		return nil, err
	}

	if err := cli.PullImage("codercom/code-server:latest"); err != nil {
		fmt.Printf("Failed to pull code-server image: %v\n", err)
	}

	if err := cli.PullImage("rancher/support-bundle-kit:master-head"); err != nil {
		fmt.Printf("Failed to pull support-bundle-kit image: %v\n", err)
	}

	return &Service{
		Store:     st,
		DataDir:   dataDir,
		Docker:    cli,
		Runtime:   simruntime.NewDocker(cli),
		Updater:   upd,
		ExecCache: executor.NewExecCache(ParseExecCacheMaxBytes()),
	}, nil
}

func ParseExecCacheMaxBytes() int64 {
	raw := strings.TrimSpace(os.Getenv("SIM_GUI_CACHE_MAX_MB"))
	if raw == "" {
		return DefaultExecCacheMaxMB * 1024 * 1024
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb < 0 {
		return DefaultExecCacheMaxMB * 1024 * 1024
	}
	return mb * 1024 * 1024
}

func (s *Service) ListWorkspaces() ([]model.Workspace, error) {
	return s.Store.ListWorkspaces()
}

func (s *Service) GetDataDir() string {
	return s.DataDir
}

// Close releases underlying client resources owned by the service.
func (s *Service) Close() {
	if s.Docker != nil {
		s.Docker.Close()
	}
}
