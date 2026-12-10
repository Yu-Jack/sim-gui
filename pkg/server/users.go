package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/server/api"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/chat"
	simmcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type userHandlers struct {
	mu       sync.Mutex
	handlers map[string]http.Handler
	root     string
	base     *service.Service
	identity *identityResolver
	runtime  string
	chat     *chat.Manager
	admins   map[string]bool
}

func (u *userHandlers) handler(user string) (http.Handler, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if handler := u.handlers[user]; handler != nil {
		return handler, nil
	}
	dir := filepath.Join(u.root, "users", user)
	st, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		return nil, fmt.Errorf("load user store: %w", err)
	}
	svc := u.base.Scoped(st, dir, user, u.identity.mode == "oauth")
	mux := http.NewServeMux()
	api.NewServer(svc).RegisterRoutes(mux)
	if u.chat != nil {
		u.chat.Register(mux, user, svc)
	}
	mux.Handle("/mcp", simmcp.NewHandler(svc))
	mux.HandleFunc("GET /api/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"authMode": u.identity.mode, "runtime": u.runtime, "aiChat": u.chat != nil,
			"copyKubeconfigCommands": u.identity.mode == "local" && u.runtime == "docker",
			"simulatorTLSInsecure":   u.runtime == "kubernetes",
		}); err != nil {
			log.Printf("write capabilities: %v", err)
		}
	})
	u.handlers[user] = mux
	return mux, nil
}

func (u *userHandlers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, err := u.identity.user(r)
	if errors.Is(err, errUnauthenticated) {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	if err != nil {
		log.Printf("identity resolution failed: %v", err)
		http.Error(w, "identity service unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.URL.Path == "/api/admin/workspaces" {
		if u.identity.mode != "oauth" || !u.admins[user] {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		u.adminWorkspaces(w, r)
		return
	}
	handler, err := u.handler(user)
	if err != nil {
		log.Printf("create user service: %v", err)
		http.Error(w, "user service unavailable", http.StatusInternalServerError)
		return
	}
	handler.ServeHTTP(w, r)
}
