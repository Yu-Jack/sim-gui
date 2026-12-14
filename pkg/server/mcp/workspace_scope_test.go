package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func TestWorkspaceScopedReadOnlyBackendRestrictsReadsAndMutations(t *testing.T) {
	backend := WorkspaceScopedReadOnlyBackend(&stubBackend{
		dataDir: "/private/user-data",
		workspaces: []model.Workspace{
			{Name: "shared"},
			{Name: "private"},
		},
	}, "shared")

	workspaces, err := backend.ListWorkspaces()
	if err != nil || len(workspaces) != 1 || workspaces[0].Name != "shared" {
		t.Fatalf("scoped workspaces = %+v, %v", workspaces, err)
	}
	if backend.GetDataDir() != "" {
		t.Fatalf("scoped data directory leaked: %q", backend.GetDataDir())
	}
	if _, err := backend.GetVersion("private", "v1"); !errors.Is(err, ErrOutsideWorkspaceScope) {
		t.Fatalf("out-of-scope version error = %v", err)
	}
	if _, err := backend.GetResources(context.Background(), "private", "v1", service.GetResourcesRequest{}); !errors.Is(err, ErrOutsideWorkspaceScope) {
		t.Fatalf("out-of-scope resource error = %v", err)
	}
	if _, err := backend.CollectResourceHistory(context.Background(), "shared", "default/secrets/example"); err == nil ||
		!strings.Contains(err.Error(), "Secret") {
		t.Fatalf("shared chat exposed Secret resource history: %v", err)
	}
	if _, _, err := backend.BuildWorkspaceKubeconfig("shared", "v1"); err == nil {
		t.Fatal("shared chat exposed kubeconfig access")
	}
	if _, err := backend.ImportBundles(context.Background(), service.ImportBundlesRequest{}); err == nil {
		t.Fatal("shared chat allowed bundle import")
	}
	if err := backend.StartVersionSimulator(context.Background(), "shared", "v1", false); err == nil {
		t.Fatal("shared chat allowed simulator action")
	}
}
