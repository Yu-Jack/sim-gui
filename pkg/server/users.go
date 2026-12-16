package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/api"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/chat"
	apisharing "github.com/Yu-Jack/sim-gui/pkg/server/api/sharing"
	simmcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type userHandlers struct {
	mu                sync.Mutex
	handlers          map[string]http.Handler
	uploadCleaners    map[string]func() error
	uploadReconcilers map[string]func(string) error
	root              string
	admin             *adminhandler.Handler
	base              *service.Service
	identity          *identityResolver
	runtime           string
	chat              *chat.Manager
	shares            sharestore.Store
	admins            map[string]bool
	// profiles resolves logins for sharing; nil selects the per-user profile files.
	profiles adminhandler.ProfileStore
	// openStore opens a user's workspace store; nil selects the per-user JSON file.
	openStore func(user string) (store.Storage, error)
}

func (u *userHandlers) handler(user string) (http.Handler, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if handler := u.handlers[user]; handler != nil {
		return handler, nil
	}
	svc, err := u.scopedService(user)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	apiServer := api.NewServer(svc, u.shares)
	apiServer.RegisterRoutes(mux)
	if u.identity.mode == "oauth" && u.shares != nil {
		shareHandler := apisharing.NewHandler(svc, u.shares, u.root)
		if u.openStore != nil {
			shareHandler.SetStoreOpener(u.openStore)
		}
		if u.profiles != nil {
			shareHandler.SetProfileStore(u.profiles)
		}
		shareHandler.RegisterRoutes(mux)
	}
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
	if u.uploadReconcilers == nil {
		u.uploadReconcilers = make(map[string]func(string) error)
	}
	u.uploadReconcilers[user] = apiServer.ReconcileUpload
	return mux, nil
}

func (u *userHandlers) reconcileUpload(ctx context.Context, user, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := u.handler(user); err != nil {
		return err
	}
	u.mu.Lock()
	reconcile := u.uploadReconcilers[user]
	u.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return reconcile(id)
}

func (u *userHandlers) scopedService(user string) (*service.Service, error) {
	dir := filepath.Join(u.root, "users", user)
	open := u.openStore
	if open == nil {
		open = func(user string) (store.Storage, error) {
			return jsonstore.NewJSONStore(filepath.Join(u.root, "users", user, "data.json"))
		}
	}
	st, err := open(user)
	if err != nil {
		return nil, fmt.Errorf("load user store: %w", err)
	}
	return u.base.Scoped(st, dir, user, u.identity.mode == "oauth"), nil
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
	if strings.HasPrefix(r.URL.Path, "/api/admin/users/") {
		u.serveAdminWorkspace(w, r, user)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/shared/users/") {
		u.serveSharedWorkspace(w, r, user)
		return
	}
	if r.URL.Path == "/api/admin/workspaces" {
		if !u.isAdmin(user) {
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

func (u *userHandlers) isAdmin(user string) bool {
	return u.identity.mode == "oauth" && u.admins[user]
}

func (u *userHandlers) serveAdminWorkspace(w http.ResponseWriter, r *http.Request, admin string) {
	if !u.isAdmin(admin) {
		http.Error(w, "administrator access required", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	const prefix = "/api/admin/users/"
	target, remainder, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if !ok || !validAdminTarget(target) || !strings.HasPrefix(remainder, "workspaces/") {
		http.NotFound(w, r)
		return
	}

	targetDir := filepath.Join(u.root, "users", target)
	info, err := os.Lstat(targetDir)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("admin workspace: inspect user directory: %v", err)
		http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		return
	}

	workspacePath := "/" + remainder
	if chatPath, ok := scopedChatRequest(r.Method, workspacePath); ok {
		parts := strings.Split(strings.Trim(workspacePath, "/"), "/")
		u.serveScopedChat(w, r, "admin:"+admin+":"+target, target, parts[1], chatPath)
		return
	}
	if !adminWorkspaceReadOnlyRequest(r.Method, workspacePath) {
		http.Error(w, "administrator workspace access is read-only", http.StatusForbidden)
		return
	}

	handler, err := u.handler(target)
	if err != nil {
		log.Printf("admin workspace: create user service: %v", err)
		http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		return
	}

	routedURL := *r.URL
	routedURL.Path = "/api" + workspacePath
	routedURL.RawPath = ""
	routedRequest := r.Clone(r.Context())
	routedRequest.URL = &routedURL
	handler.ServeHTTP(w, routedRequest)
}

func (u *userHandlers) serveSharedWorkspace(w http.ResponseWriter, r *http.Request, actor string) {
	w.Header().Set("Cache-Control", "no-store")
	if u.shares == nil {
		http.NotFound(w, r)
		return
	}
	const prefix = "/api/shared/users/"
	owner, remainder, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if !ok || !adminhandler.ValidGitHubUserKey(owner) || !strings.HasPrefix(remainder, "workspaces/") {
		http.NotFound(w, r)
		return
	}
	workspacePath := "/" + remainder
	parts := strings.Split(strings.Trim(workspacePath, "/"), "/")
	if len(parts) < 2 || parts[0] != "workspaces" || parts[1] == "" {
		http.NotFound(w, r)
		return
	}
	workspace := parts[1]
	chatPath, chatRequest := scopedChatRequest(r.Method, workspacePath)
	if !chatRequest && !adminWorkspaceReadOnlyRequest(r.Method, workspacePath) {
		http.Error(w, "shared workspace access is read-only", http.StatusForbidden)
		return
	}
	allowed, err := u.shares.HasAccess(owner, workspace, actor)
	if err != nil {
		log.Printf("shared workspace: check access: %v", err)
		http.Error(w, "workspace access unavailable", http.StatusInternalServerError)
		return
	}
	if !allowed {
		http.NotFound(w, r)
		return
	}
	secretResource, err := sharedSecretResourceRequest(r, parts)
	if err != nil {
		http.Error(w, "invalid resource request", http.StatusBadRequest)
		return
	}
	if secretResource {
		http.Error(w, "Kubernetes Secret resources are not available in shared workspaces", http.StatusForbidden)
		return
	}
	targetDir := filepath.Join(u.root, "users", owner)
	info, err := os.Lstat(targetDir)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("shared workspace: inspect owner directory: %v", err)
		http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		return
	}
	if chatRequest {
		u.serveScopedChat(w, r, "shared:"+actor+":"+owner, owner, workspace, chatPath)
		return
	}
	if r.Method == http.MethodGet && len(parts) == 2 {
		svc, err := u.scopedService(owner)
		if err != nil {
			log.Printf("shared workspace: create owner service: %v", err)
			http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
			return
		}
		sharedWorkspace, err := svc.Store.GetWorkspace(workspace)
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(apisharing.RedactWorkspacePaths(*sharedWorkspace)); err != nil {
			log.Printf("shared workspace: write workspace response: %v", err)
		}
		return
	}
	handler, err := u.handler(owner)
	if err != nil {
		log.Printf("shared workspace: create owner service: %v", err)
		http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		return
	}
	routedURL := *r.URL
	routedURL.Path = "/api" + workspacePath
	routedURL.RawPath = ""
	routedRequest := r.Clone(r.Context())
	routedRequest.URL = &routedURL
	handler.ServeHTTP(w, routedRequest)
}

func sharedSecretResourceRequest(r *http.Request, parts []string) (bool, error) {
	if r.Method == http.MethodGet && len(parts) == 5 && parts[2] == "versions" && parts[4] == "resource-yaml" {
		return service.IsBlockedResourceType(r.URL.Query().Get("type")), nil
	}
	if r.Method != http.MethodPost || len(parts) != 3 || parts[2] != "resource-history" {
		return false, nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil {
		return false, err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var request struct {
		Resource string `json:"resource"`
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&request); err != nil {
		return false, nil
	}
	resource := strings.Split(request.Resource, "/")
	return len(resource) == 2 && service.IsBlockedResourceType(resource[0]) ||
		len(resource) == 3 && service.IsBlockedResourceType(resource[1]), nil
}

func scopedChatRequest(method, workspacePath string) (string, bool) {
	parts := strings.Split(strings.Trim(workspacePath, "/"), "/")
	if len(parts) < 4 || parts[0] != "workspaces" || parts[1] == "" || parts[2] != "chat" {
		return "", false
	}
	chatPath := strings.Join(parts[3:], "/")
	chatParts := strings.Split(chatPath, "/")
	switch {
	case method == http.MethodPost && len(chatParts) == 1 && chatParts[0] == "sessions":
		return chatPath, true
	case method == http.MethodPost && len(chatParts) == 3 && chatParts[0] == "sessions" && chatParts[1] != "" && chatParts[2] == "messages":
		return chatPath, true
	case method == http.MethodDelete && len(chatParts) == 2 && chatParts[0] == "sessions" && chatParts[1] != "":
		return chatPath, true
	default:
		return "", false
	}
}

func (u *userHandlers) serveScopedChat(w http.ResponseWriter, r *http.Request, sessionOwner, owner, workspace, chatPath string) {
	if u.chat == nil {
		http.Error(w, "AI chat is unavailable", http.StatusNotFound)
		return
	}
	svc, err := u.scopedService(owner)
	if err != nil {
		log.Printf("scoped chat: create workspace service: %v", err)
		http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		return
	}
	if _, err := svc.Store.GetWorkspace(workspace); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
		} else {
			http.Error(w, "workspace data unavailable", http.StatusInternalServerError)
		}
		return
	}
	mux := http.NewServeMux()
	backend := simmcp.WorkspaceScopedReadOnlyBackend(svc, workspace)
	u.chat.Register(mux, sessionOwner+":"+workspace, backend)
	routedURL := *r.URL
	routedURL.Path = "/api/chat/" + chatPath
	routedURL.RawPath = ""
	routedRequest := r.Clone(r.Context())
	routedRequest.URL = &routedURL
	mux.ServeHTTP(w, routedRequest)
}

func validAdminTarget(user string) bool {
	if user == "local" {
		return true
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(user, "github-"), 10, 64)
	return strings.HasPrefix(user, "github-") && err == nil && id != 0
}

func adminWorkspaceReadOnlyRequest(method, path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "workspaces" || parts[1] == "" {
		return false
	}

	switch method {
	case http.MethodGet:
		if len(parts) == 2 {
			return true
		}
		if len(parts) == 3 {
			switch parts[2] {
			case "namespaces", "resource-types", "resources":
				return true
			}
		}
		if len(parts) == 5 && parts[2] == "diagnostics" && parts[3] == "overview" {
			return parts[4] == "compare"
		}
		if len(parts) == 5 && parts[2] == "versions" && parts[3] != "" {
			return parts[4] == "status" || parts[4] == "resource-yaml"
		}
		if len(parts) == 6 && parts[2] == "versions" && parts[3] != "" && parts[4] == "diagnostics" {
			switch parts[5] {
			case "overview", "vms", "migration-vms", "vm", "storage", "upgrade", "network", "drain", "logs":
				return true
			}
		}
		return len(parts) == 7 && parts[2] == "versions" && parts[3] != "" &&
			parts[4] == "diagnostics" && parts[5] == "logs" && parts[6] == "content"
	case http.MethodPost:
		if len(parts) != 3 {
			return false
		}
		switch parts[2] {
		case "resource-history", "vm-pods", "live-migration-check":
			return true
		}
	}
	return false
}
