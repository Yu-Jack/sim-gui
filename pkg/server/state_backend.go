package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"k8s.io/client-go/dynamic"
	coordination "k8s.io/client-go/kubernetes/typed/coordination/v1"
	"k8s.io/client-go/rest"

	"github.com/Yu-Jack/sim-gui/pkg/controller"
	"github.com/Yu-Jack/sim-gui/pkg/crd"
	"github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	crdstore "github.com/Yu-Jack/sim-gui/pkg/server/store/crd"
)

// stateBackend selects where workspace metadata lives. A nil opener means the
// per-user JSON file used by the Docker runtime and single-Pod installs.
type stateBackend struct {
	shares     sharestore.Store
	uploads    service.UploadStateStore
	profiles   admin.ProfileStore
	openStore  func(user string) (store.Storage, error)
	workspaces func(user string) ([]model.Workspace, error)
	controller func(context.Context, string, func(context.Context, string, string) error) error
}

func newStateBackend(dataDir, runtimeName string) (*stateBackend, error) {
	switch backend := strings.TrimSpace(os.Getenv("SIM_GUI_STATE_BACKEND")); backend {
	case "", "json":
		return &stateBackend{}, nil
	case "crd":
		if runtimeName != "kubernetes" {
			return nil, fmt.Errorf("SIM_GUI_STATE_BACKEND=crd requires the kubernetes runtime")
		}
		namespace, err := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
		if err != nil {
			return nil, fmt.Errorf("read Kubernetes namespace: %w", err)
		}
		config, err := rest.InClusterConfig()
		if err != nil {
			return nil, fmt.Errorf("load in-cluster configuration: %w", err)
		}
		// Metadata writes from every request share this client, so the default 5 QPS is too low.
		config.QPS, config.Burst = 50, 100
		if !strings.EqualFold(strings.TrimSpace(os.Getenv("SIM_GUI_INSTALL_CRDS")), "false") {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if err := crd.Create(ctx, config); err != nil {
				return nil, fmt.Errorf("install sim-gui CRDs: %w", err)
			}
		}
		client, err := dynamic.NewForConfig(config)
		if err != nil {
			return nil, fmt.Errorf("create Kubernetes dynamic client: %w", err)
		}
		ns := strings.TrimSpace(string(namespace))
		electionClient, err := coordination.NewForConfig(config)
		if err != nil {
			return nil, fmt.Errorf("create controller election client: %w", err)
		}
		claim := strings.TrimSpace(os.Getenv("SIM_GUI_PVC_NAME"))
		if claim == "" {
			return nil, fmt.Errorf("SIM_GUI_PVC_NAME is required for controller election")
		}
		sum := sha256.Sum256([]byte(claim))
		leaseName := "sim-gui-upload-" + hex.EncodeToString(sum[:8])
		backend := newCRDStateBackend(dataDir, client, ns)
		backend.controller = func(ctx context.Context, identity string, importJob func(context.Context, string, string) error) error {
			var controllerErr error
			leaderErr := controller.RunLeader(ctx, electionClient, ns, leaseName, identity, func(leaderCtx context.Context) {
				controllerErr = controller.Run(leaderCtx, config, ns, dataDir, importJob)
			})
			return errors.Join(leaderErr, controllerErr)
		}
		return backend, nil
	default:
		return nil, fmt.Errorf("unknown state backend %q (expected json or crd)", backend)
	}
}

func newCRDStateBackend(dataDir string, client dynamic.Interface, namespace string) *stateBackend {
	return &stateBackend{
		shares:   crdstore.NewShares(client, namespace),
		uploads:  crdstore.NewUploads(client, namespace),
		profiles: admin.NewCRDProfiles(client, namespace),
		openStore: func(user string) (store.Storage, error) {
			// The user directory still holds bundles and is how other handlers detect an existing user.
			if err := os.MkdirAll(filepath.Join(dataDir, "users", user), 0o755); err != nil {
				return nil, err
			}
			return crdstore.NewWorkspaces(client, namespace, user), nil
		},
		workspaces: func(user string) ([]model.Workspace, error) {
			return crdstore.NewWorkspaces(client, namespace, user).ListWorkspaces()
		},
	}
}

// uploadHolderID names this server process in upload import claims. The random
// part tells a restarted process apart from its earlier self.
func uploadHolderID() string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		panic(err)
	}
	name := strings.TrimSpace(os.Getenv("SIM_GUI_POD_NAME"))
	if name == "" {
		name = "sim-gui"
	}
	return name + "-" + hex.EncodeToString(random[:])
}
