package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/api"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/chat"
	simmcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type userHandlers struct {
	mu             sync.Mutex
	handlers       map[string]http.Handler
	uploadCleaners map[string]func() error
	root           string
	admin          *adminhandler.Handler
	base           *service.Service
	identity       *identityResolver
	runtime        string
	chat           *chat.Manager
	admins         map[string]bool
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
	apiServer := api.NewServer(svc)
	apiServer.RegisterRoutes(mux)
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
	if u.uploadCleaners == nil {
		u.uploadCleaners = make(map[string]func() error)
	}
	u.uploadCleaners[user] = apiServer.CleanupUploads
	return mux, nil
}

func (u *userHandlers) cleanupUploads() {
	entries, err := os.ReadDir(filepath.Join(u.root, "users"))
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		log.Printf("list user uploads: %v", err)
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := u.handler(entry.Name()); err != nil {
			log.Printf("initialize upload cleanup: %v", err)
			continue
		}
		u.mu.Lock()
		clean := u.uploadCleaners[entry.Name()]
		u.mu.Unlock()
		if err := clean(); err != nil {
			log.Printf("clean user uploads: %v", err)
		}
	}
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
		u.admin.ServeHTTP(w, r)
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
