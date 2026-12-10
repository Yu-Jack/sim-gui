package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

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
	users.identity.record = func(user, login string) { recordLogin(root, user, login) }
	dir := filepath.Join(root, "users", "github-202")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"example":{"name":"example","versions":[{"id":"v1","type":"support-bundle"},{"id":"v2","type":"runtime"}]}}`
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	localDir := filepath.Join(root, "users", "local")
	if err := os.MkdirAll(localDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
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
			var result []adminUser
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result) != 3 || result[0].User != "github-101" || result[0].Login != "example-user" ||
				result[1].User != "github-202" || result[1].Login != "other-user" || len(result[1].Workspaces) != 1 || result[1].Workspaces[0].RunningCount == nil || *result[1].Workspaces[0].RunningCount != 1 ||
				result[2].User != "local" || result[2].Login != "" || len(result[2].Workspaces) != 1 || result[2].Workspaces[0].RunningCount == nil || *result[2].Workspaces[0].RunningCount != 0 {
				t.Fatalf("unexpected result: %+v", result)
			}
		}
	}
	users.base.Runtime = &usageAdminRuntime{scopedTestRuntime: rt, usage: map[string]simruntime.Usage{instance: {CPUMillicores: 250, MemoryBytes: 1 << 20}}}
	rec := requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var withUsage []adminUser
	if err := json.Unmarshal(rec.Body.Bytes(), &withUsage); err != nil {
		t.Fatal(err)
	}
	versions := withUsage[1].Workspaces[0].Versions
	if len(versions) != 1 || versions[0].ID != "v1" || versions[0].Running == nil || !*versions[0].Running ||
		versions[0].CPUMillicores == nil || *versions[0].CPUMillicores != 250 || *versions[0].MemoryBytes != 1<<20 {
		t.Fatalf("unexpected versions (external kubeconfig must be omitted): %+v", versions)
	}
	users.base.Runtime = &usageAdminRuntime{scopedTestRuntime: rt, err: errors.New("metrics unavailable")}
	rec = requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var noUsage []adminUser
	if err := json.Unmarshal(rec.Body.Bytes(), &noUsage); err != nil {
		t.Fatal(err)
	}
	if v := noUsage[1].Workspaces[0].Versions[0]; v.Running == nil || !*v.Running || v.CPUMillicores != nil || v.MemoryBytes != nil {
		t.Fatalf("failed usage query must be unknown, not zero: %+v", v)
	}
	users.base.Runtime = &unavailableAdminRuntime{rt}
	rec = requestUser(users, http.MethodGet, "/api/admin/workspaces", "session=first", nil, "")
	var result []adminUser
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result[1].Workspaces[0].RunningCount != nil || result[1].Workspaces[0].Versions[0].Running != nil {
		t.Fatal("failed status query must produce unknown, not zero")
	}
}

func TestRecordLoginRejectsUnsafeValues(t *testing.T) {
	root := t.TempDir()
	for _, login := range []string{"", "../etc", "bad name", "-leading-ok-no"[:0], "<script>"} {
		recordLogin(root, "github-1", login)
	}
	if got := readLogin(root, "github-1"); got != "" {
		t.Fatalf("unsafe login stored: %q", got)
	}
	recordLogin(root, "../outside", "example-user")
	if _, err := os.Stat(filepath.Join(root, "outside")); !os.IsNotExist(err) {
		t.Fatal("login recorded for an invalid user directory")
	}
	recordLogin(root, "github-1", "example-user")
	recordLogin(root, "github-1", "renamed-user")
	if got := readLogin(root, "github-1"); got != "renamed-user" {
		t.Fatalf("login not updated: %q", got)
	}
}

func TestProfileContainsOnlyIDAndLogin(t *testing.T) {
	root := t.TempDir()
	recordLogin(root, "github-7", "example-user")
	data, err := os.ReadFile(profilePath(root, "github-7"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil || len(fields) != 2 || fields["id"] != float64(7) || fields["login"] != "example-user" {
		t.Fatalf("unexpected profile: %s, %v", data, err)
	}
	if err := os.WriteFile(profilePath(root, "github-7"), []byte(`{"id":8,"login":"example-user"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readLogin(root, "github-7"); got != "" {
		t.Fatalf("profile for a different ID was trusted: %q", got)
	}
}
