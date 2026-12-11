package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
)

var userDirectory = regexp.MustCompile(`^github-[0-9]+$`)

type adminVersion struct {
	ID            string `json:"id"`
	Running       *bool  `json:"running"`
	CPUMillicores *int64 `json:"cpuMillicores,omitempty"`
	MemoryBytes   *int64 `json:"memoryBytes,omitempty"`
}

type adminWorkspace struct {
	Name         string         `json:"name"`
	RunningCount *int           `json:"runningCount"`
	Versions     []adminVersion `json:"versions"`
}

type adminUser struct {
	User       string           `json:"user"`
	Login      string           `json:"login,omitempty"`
	Workspaces []adminWorkspace `json:"workspaces"`
	Error      bool             `json:"error,omitempty"`
}

func (u *userHandlers) adminWorkspaces(w http.ResponseWriter, r *http.Request) {
	entries, err := os.ReadDir(filepath.Join(u.root, "users"))
	if errors.Is(err, os.ErrNotExist) {
		entries = nil
	} else if err != nil {
		log.Printf("admin list users: %v", err)
		http.Error(w, "failed to list users", http.StatusInternalServerError)
		return
	}
	users := make([]adminUser, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		user := adminUser{User: entry.Name(), Login: adminhandler.ReadLogin(u.root, entry.Name()), Workspaces: []adminWorkspace{}}
		data, err := os.ReadFile(filepath.Join(u.root, "users", entry.Name(), "data.json"))
		if errors.Is(err, os.ErrNotExist) {
			users = append(users, user)
			continue
		}
		var workspaces map[string]model.Workspace
		if err != nil || json.Unmarshal(data, &workspaces) != nil || workspaces == nil {
			log.Printf("admin: unable to read workspace store for %s", entry.Name())
			user.Error = true
			users = append(users, user)
			continue
		}
		scoped := &service.Service{UserKey: entry.Name()}
		for _, ws := range workspaces {
			user.Workspaces = append(user.Workspaces, u.adminWorkspace(r.Context(), scoped, ws))
		}
		sort.Slice(user.Workspaces, func(i, j int) bool { return user.Workspaces[i].Name < user.Workspaces[j].Name })
		users = append(users, user)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(users); err != nil {
		log.Printf("admin response: %v", err)
	}
}

// adminWorkspace lists a workspace's support-bundle simulators. External
// kubeconfig versions are not simulators and are omitted. Unknown state is nil.
func (u *userHandlers) adminWorkspace(ctx context.Context, scoped *service.Service, ws model.Workspace) adminWorkspace {
	summary := adminWorkspace{Name: ws.Name, Versions: []adminVersion{}}
	known := u.base != nil && u.base.Runtime != nil
	count := 0
	instances := make(map[string]int)
	for _, version := range ws.Versions {
		if version.Type == model.VersionTypeRuntime {
			continue
		}
		entry := adminVersion{ID: version.ID}
		if known {
			name := scoped.InstanceName(ws.Name, version.ID)
			running, err := u.base.Runtime.Running(ctx, name)
			if err != nil {
				log.Printf("admin: simulator status unavailable: %v", err)
				known = false
			} else {
				entry.Running = &running
				if running {
					count++
					instances[name] = len(summary.Versions)
				}
			}
		}
		summary.Versions = append(summary.Versions, entry)
	}
	if !known {
		// A failed lookup makes the count and any later states unreliable.
		for i := range summary.Versions {
			summary.Versions[i].Running = nil
		}
		return summary
	}
	summary.RunningCount = &count
	provider, ok := u.base.Runtime.(simruntime.UsageProvider)
	if !ok || len(instances) == 0 {
		return summary
	}
	names := make([]string, 0, len(instances))
	for name := range instances {
		names = append(names, name)
	}
	usage, err := provider.Usage(ctx, names)
	if err != nil {
		log.Printf("admin: resource usage unavailable: %v", err)
		return summary
	}
	for name, index := range instances {
		if sample, ok := usage[name]; ok {
			cpu, memory := sample.CPUMillicores, sample.MemoryBytes
			summary.Versions[index].CPUMillicores, summary.Versions[index].MemoryBytes = &cpu, &memory
		}
	}
	return summary
}
