package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

type unavailableAdminRuntime struct{ *scopedTestRuntime }

type usageAdminRuntime struct {
	*scopedTestRuntime
	usage map[string]simruntime.Usage
	err   error
}

func (r *usageAdminRuntime) Usage(context.Context, []string) (map[string]simruntime.Usage, error) {
	return r.usage, r.err
}

func (*unavailableAdminRuntime) Running(context.Context, string) (bool, error) {
	return false, errors.New("unavailable")
}

func TestAdminAuthorizationAndCounts(t *testing.T) {
	root := t.TempDir()
	users := testUsers(t, root, false)
	users.admins = map[string]bool{"github-101": true}
	users.identity.record = func(user, login string) { adminhandler.RecordLogin(root, user, login) }
	dir := filepath.Join(root, "users", "github-202")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"example":{"name":"example","versions":[{"id":"v1","type":"support-bundle"},{"id":"v2","type":"runtime"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	versionDir := filepath.Join(dir, "workspaces", "example", "v1")
	if err := os.MkdirAll(versionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	versionData := []byte("fictional version data")
	if err := os.WriteFile(filepath.Join(versionDir, "bundle.zip"), versionData, 0o600); err != nil {
		t.Fatal(err)
	}
	workspaceOtherData := []byte("fictional workspace note")
	if err := os.WriteFile(filepath.Join(filepath.Dir(versionDir), "README.txt"), workspaceOtherData, 0o600); err != nil {
		t.Fatal(err)
	}
	editorVersionDir := filepath.Join(root, "code-server-project", "github-202", "example", "v1")
	if err := os.MkdirAll(editorVersionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	editorData := []byte("fictional editor data")
	if err := os.WriteFile(filepath.Join(editorVersionDir, "project.txt"), editorData, 0o600); err != nil {
		t.Fatal(err)
	}
	uploadManifest := []byte(`{"owner":"github-202","workspace":"example"}`)
	uploadDir := filepath.Join(root, "uploads", "abcdef0123456789")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadDir, "manifest.json"), uploadManifest, 0o600); err != nil {
		t.Fatal(err)
	}
	uploadData := []byte("fictional pending chunk")
	if err := os.WriteFile(filepath.Join(uploadDir, "chunk-0-0"), uploadData, 0o600); err != nil {
		t.Fatal(err)
	}
	localDir := filepath.Join(root, "users", "local")
	if err := os.MkdirAll(localDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	versionStorage := allocatedTestFileBytes(t, filepath.Join(versionDir, "bundle.zip")) +
		allocatedTestFileBytes(t, filepath.Join(editorVersionDir, "project.txt"))
	pendingStorage := allocatedTestFileBytes(t, filepath.Join(uploadDir, "manifest.json")) +
		allocatedTestFileBytes(t, filepath.Join(uploadDir, "chunk-0-0"))
	workspaceOtherStorage := allocatedTestFileBytes(t, filepath.Join(filepath.Dir(versionDir), "README.txt"))
	workspaceStorage := versionStorage + pendingStorage + workspaceOtherStorage
	instance := (&service.Service{UserKey: "github-202"}).InstanceName("example", "v1")
	rt := users.base.Runtime.(*scopedTestRuntime)
	rt.running[instance] = true
	for _, tc := range []struct {
		cookie string
		status int
	}{
		{"", http.StatusUnauthorized},
		{"session=second", http.StatusForbidden},
		{"session=first", http.StatusOK},
	} {
		rec := requestUser(users, http.MethodGet, "/api/admin/workspaces", tc.cookie, nil, "")
		if rec.Code != tc.status {
			t.Fatalf("cookie %q: status %d, want %d", tc.cookie, rec.Code, tc.status)
		}
		if tc.status == http.StatusOK {
			var result adminhandler.Response
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Storage == nil || result.Storage.CapacityBytes == 0 || result.Storage.UsedBytes > result.Storage.CapacityBytes ||
				len(result.Users) != 3 || result.Users[0].User != "github-101" || result.Users[0].Login != "example-user" ||
				result.Users[1].User != "github-202" || result.Users[1].Login != "other-user" || result.Users[1].StorageBytes == nil || *result.Users[1].StorageBytes < uint64(len(versionData)) ||
				len(result.Users[1].Workspaces) != 1 || result.Users[1].Workspaces[0].RunningCount == nil || *result.Users[1].Workspaces[0].RunningCount != 1 ||
				result.Users[1].Workspaces[0].StorageBytes == nil || *result.Users[1].Workspaces[0].StorageBytes != workspaceStorage ||
				result.Users[1].Workspaces[0].PendingUploadBytes == nil || *result.Users[1].Workspaces[0].PendingUploadBytes != pendingStorage ||
				result.Users[1].Workspaces[0].OtherStorageBytes == nil || *result.Users[1].Workspaces[0].OtherStorageBytes != workspaceOtherStorage ||
				result.Users[2].User != "local" || result.Users[2].Login != "" || len(result.Users[2].Workspaces) != 1 || result.Users[2].Workspaces[0].RunningCount == nil || *result.Users[2].Workspaces[0].RunningCount != 0 {
				t.Fatalf("unexpected result: %+v", result)
			}
			userOther := result.Users[1].StorageBytes
			if userOther == nil || result.Users[1].OtherStorageBytes == nil || *userOther != workspaceStorage+*result.Users[1].OtherStorageBytes {
				t.Fatalf("user storage does not reconcile with workspace and other totals: %+v", result.Users[1])
			}
			if version := result.Users[1].Workspaces[0].Versions[0]; version.StorageBytes == nil || *version.StorageBytes != versionStorage {
				t.Fatalf("unexpected version storage: %+v", version)
			}
		}
	}
	users.base.Runtime = &usageAdminRuntime{scopedTestRuntime: rt, usage: map[string]simruntime.Usage{instance: {CPUMillicores: 250, MemoryBytes: 1 << 20}}}
	rec := requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var withUsage adminhandler.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &withUsage); err != nil {
		t.Fatal(err)
	}
	versions := withUsage.Users[1].Workspaces[0].Versions
	if len(versions) != 1 || versions[0].ID != "v1" || versions[0].Running == nil || !*versions[0].Running ||
		versions[0].CPUMillicores == nil || *versions[0].CPUMillicores != 250 || *versions[0].MemoryBytes != 1<<20 {
		t.Fatalf("unexpected versions (external kubeconfig must be omitted): %+v", versions)
	}
	users.base.Runtime = &usageAdminRuntime{scopedTestRuntime: rt, err: errors.New("metrics unavailable")}
	rec = requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var noUsage adminhandler.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &noUsage); err != nil {
		t.Fatal(err)
	}
	if v := noUsage.Users[1].Workspaces[0].Versions[0]; v.Running == nil || !*v.Running || v.CPUMillicores != nil || v.MemoryBytes != nil {
		t.Fatalf("failed usage query must be unknown, not zero: %+v", v)
	}
	users.base.Runtime = &unavailableAdminRuntime{rt}
	rec = requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var result adminhandler.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Users[1].Workspaces[0].RunningCount != nil || result.Users[1].Workspaces[0].Versions[0].Running != nil {
		t.Fatal("failed status query must produce unknown, not zero")
	}
}

func allocatedTestFileBytes(t *testing.T, path string) uint64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Blocks < 0 {
		t.Fatalf("allocated blocks unavailable for %s", path)
	}
	return uint64(stat.Blocks) * 512
}
