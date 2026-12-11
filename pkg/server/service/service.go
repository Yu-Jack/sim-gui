package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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
	Store            store.Storage
	DataDir          string
	UserKey          string
	Docker           *docker.Client
	Runtime          simruntime.Runtime
	Kubernetes       *simruntime.Kubernetes
	CodeServerSecret string
	EditorProjectDir string
	Updater          *updater.Updater
	ExecCache        *executor.ExecCache

	wsLockMu            sync.Mutex
	wsLocks             map[string]*sync.Mutex
	readyMonitorMu      sync.Mutex
	readyMonitors       map[string]readyMonitor
	startMu             sync.Mutex
	starts              map[string]bool
	RestrictImportPaths bool
}

// Scoped creates a user's independent store, locks and executor cache while
// sharing the installation's runtime and updater.
func (s *Service) Scoped(st store.Storage, dataDir, userKey string, restrictImportPaths bool) *Service {
	scoped := &Service{
		Store: st, DataDir: dataDir, UserKey: userKey, Docker: s.Docker,
		Runtime: s.Runtime, Kubernetes: s.Kubernetes, CodeServerSecret: s.CodeServerSecret,
		EditorProjectDir: filepath.Join(s.DataDir, "code-server-project"),
		Updater:          s.Updater, RestrictImportPaths: restrictImportPaths,
	}
	if s.ExecCache != nil {
		scoped.ExecCache = executor.NewExecCache(ParseExecCacheMaxBytes())
	}
	return scoped
}

// InstanceName uniquely identifies a user's workspace version in either runtime.
func (s *Service) InstanceName(workspace, version string) string {
	sum := sha256.Sum256([]byte(s.UserKey + "\x00" + workspace + "\x00" + version))
	var slug strings.Builder
	for _, r := range strings.ToLower(workspace + "-" + version) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			slug.WriteRune(r)
		} else if slug.Len() > 0 && !strings.HasSuffix(slug.String(), "-") {
			slug.WriteByte('-')
		}
		if slug.Len() >= 24 {
			break
		}
	}
	readable := strings.Trim(slug.String(), "-")
	if readable == "" {
		readable = "instance"
	}
	return "sim-" + readable + "-" + hex.EncodeToString(sum[:16])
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

func NewWithRuntime(st store.Storage, dataDir string, upd *updater.Updater, runtimeName string) (*Service, error) {
	switch runtimeName {
	case "docker":
		return New(st, dataDir, upd)
	case "kubernetes":
		secret := strings.TrimSpace(os.Getenv("SIM_GUI_CODE_SERVER_SECRET"))
		if secret == "" {
			return nil, fmt.Errorf("SIM_GUI_CODE_SERVER_SECRET is required in Kubernetes mode")
		}
		rt, err := simruntime.NewInCluster(context.Background(), dataDir)
		if err != nil {
			return nil, err
		}
		return &Service{
			Store: st, DataDir: dataDir, Runtime: rt, Kubernetes: rt,
			CodeServerSecret: secret, Updater: upd,
			ExecCache: executor.NewExecCache(ParseExecCacheMaxBytes()),
		}, nil
	default:
		return nil, fmt.Errorf("unknown simulator runtime %q (expected docker or kubernetes)", runtimeName)
	}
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
	workspaces, err := s.Store.ListWorkspaces()
	if err != nil {
		return nil, err
	}
	if err := s.currentReadiness(context.Background(), workspaces); err != nil {
		return nil, err
	}
	return workspaces, nil
}

func (s *Service) WorkspaceView(ctx context.Context, name string) (*model.Workspace, error) {
	ws, err := s.Store.GetWorkspace(name)
	if err != nil {
		return nil, err
	}
	workspaces := []model.Workspace{*ws}
	if err := s.currentReadiness(ctx, workspaces); err != nil {
		return nil, err
	}
	return &workspaces[0], nil
}

func (s *Service) currentReadiness(ctx context.Context, workspaces []model.Workspace) error {
	if s.Kubernetes == nil {
		return nil
	}
	var names []string
	for _, ws := range workspaces {
		for _, v := range ws.Versions {
			if v.Type != model.VersionTypeRuntime {
				names = append(names, s.InstanceName(ws.Name, v.ID))
			}
		}
	}
	ready, err := s.Kubernetes.Readiness(ctx, names)
	if err != nil {
		return err
	}
	for wi := range workspaces {
		for vi := range workspaces[wi].Versions {
			v := &workspaces[wi].Versions[vi]
			if v.Type != model.VersionTypeRuntime {
				v.Ready = ready[s.InstanceName(workspaces[wi].Name, v.ID)]
			}
		}
	}
	return nil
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
