package admin

import (
	"encoding/json"
	"errors"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
)

type Handler struct {
	root string
	base *service.Service
}

func NewHandler(root string, base *service.Service) *Handler { return &Handler{root: root, base: base} }
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	entries, err := os.ReadDir(filepath.Join(h.root, "users"))
	if errors.Is(err, os.ErrNotExist) {
		entries = nil
	} else if err != nil {
		log.Printf("admin list users: %v", err)
		http.Error(w, "failed to list users", http.StatusInternalServerError)
		return
	}
	users := make([]User, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		user := User{User: entry.Name(), Login: ReadLogin(h.root, entry.Name()), Workspaces: []Workspace{}}
		data, err := os.ReadFile(filepath.Join(h.root, "users", entry.Name(), "data.json"))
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
			user.Workspaces = append(user.Workspaces, h.workspaceSummary(r.Context(), scoped, ws))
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
