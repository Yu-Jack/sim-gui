package sharing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type Handler struct {
	service  *service.Service
	shares   sharestore.Store
	root     string
	profiles admin.ProfileStore
	// openStore opens an owner's workspace store; it defaults to the JSON file.
	openStore func(owner string) (store.Storage, error)
}

type ShareRecipient struct {
	User      string    `json:"user"`
	Login     string    `json:"login,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type SharedWorkspace struct {
	Owner      string          `json:"owner"`
	OwnerLogin string          `json:"ownerLogin,omitempty"`
	Workspace  model.Workspace `json:"workspace"`
	SharedAt   time.Time       `json:"sharedAt"`
}

type createShareRequest struct {
	RecipientLogin string `json:"recipientLogin"`
}

func NewHandler(svc *service.Service, shares sharestore.Store, root string) *Handler {
	h := &Handler{service: svc, shares: shares, root: root, profiles: admin.NewFileProfiles(root)}
	h.openStore = func(owner string) (store.Storage, error) {
		return jsonstore.NewJSONStore(filepath.Join(root, "users", owner, "data.json"))
	}
	return h
}

// SetProfileStore replaces where user logins are resolved.
func (h *Handler) SetProfileStore(profiles admin.ProfileStore) { h.profiles = profiles }

// SetStoreOpener replaces how an owner's workspace store is opened.
func (h *Handler) SetStoreOpener(open func(owner string) (store.Storage, error)) {
	h.openStore = open
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces/{name}/shares", h.handleList)
	mux.HandleFunc("POST /api/workspaces/{name}/shares", h.handleCreate)
	mux.HandleFunc("DELETE /api/workspaces/{name}/shares/{recipient}", h.handleRevoke)
	mux.HandleFunc("GET /api/shared/workspaces", h.handleSharedWithMe)
}

func (h *Handler) handleList(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)
	name := r.PathValue("name")
	if !h.workspaceExists(w, name) {
		return
	}
	grants, err := h.shares.ListForWorkspace(h.service.UserKey, name)
	if err != nil {
		http.Error(w, "failed to load workspace shares", http.StatusInternalServerError)
		return
	}
	result := make([]ShareRecipient, 0, len(grants))
	for _, grant := range grants {
		result = append(result, ShareRecipient{
			User:      grant.Recipient,
			Login:     h.profiles.Login(grant.Recipient),
			CreatedAt: grant.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)
	name := r.PathValue("name")
	if !h.workspaceExists(w, name) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var request createShareRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid share request", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid share request", http.StatusBadRequest)
		return
	}
	login := strings.TrimSpace(request.RecipientLogin)
	recipient, ok, err := h.profiles.FindByLogin(login)
	if err != nil {
		http.Error(w, "failed to resolve GitHub user", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "GitHub user must sign in to sim-gui before they can be added", http.StatusUnprocessableEntity)
		return
	}
	if recipient == h.service.UserKey {
		http.Error(w, "cannot share a workspace with yourself", http.StatusBadRequest)
		return
	}
	grant, err := h.shares.Add(h.service.UserKey, name, recipient)
	if errors.Is(err, sharestore.ErrAlreadyShared) {
		http.Error(w, "workspace is already shared with this user", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "failed to share workspace", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, ShareRecipient{
		User:      grant.Recipient,
		Login:     h.profiles.Login(grant.Recipient),
		CreatedAt: grant.CreatedAt,
	})
}

func (h *Handler) handleRevoke(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)
	name, recipient := r.PathValue("name"), r.PathValue("recipient")
	if !h.workspaceExists(w, name) {
		return
	}
	if !admin.ValidGitHubUserKey(recipient) {
		http.Error(w, "invalid shared user", http.StatusBadRequest)
		return
	}
	removed, err := h.shares.Revoke(h.service.UserKey, name, recipient)
	if err != nil {
		http.Error(w, "failed to revoke workspace access", http.StatusInternalServerError)
		return
	}
	if !removed {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleSharedWithMe(w http.ResponseWriter, r *http.Request) {
	h.noStore(w)
	grants, err := h.shares.ListForRecipient(h.service.UserKey)
	if err != nil {
		http.Error(w, "failed to load shared workspaces", http.StatusInternalServerError)
		return
	}
	result := make([]SharedWorkspace, 0, len(grants))
	for _, grant := range grants {
		workspace, err := h.loadSharedWorkspace(grant)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			http.Error(w, "failed to load shared workspace", http.StatusInternalServerError)
			return
		}
		result = append(result, SharedWorkspace{
			Owner:      grant.Owner,
			OwnerLogin: h.profiles.Login(grant.Owner),
			Workspace:  RedactWorkspacePaths(workspace),
			SharedAt:   grant.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func RedactWorkspacePaths(workspace model.Workspace) model.Workspace {
	for i := range workspace.Versions {
		workspace.Versions[i].Path = ""
		workspace.Versions[i].BundlePath = ""
		workspace.Versions[i].KubeconfigPath = ""
	}
	return workspace
}

func (h *Handler) loadSharedWorkspace(grant sharestore.Grant) (model.Workspace, error) {
	if !admin.ValidGitHubUserKey(grant.Owner) {
		return model.Workspace{}, fmt.Errorf("invalid workspace owner %q", grant.Owner)
	}
	ownerDir := filepath.Join(h.root, "users", grant.Owner)
	info, err := os.Lstat(ownerDir)
	if errors.Is(err, os.ErrNotExist) {
		return model.Workspace{}, os.ErrNotExist
	}
	if err != nil {
		return model.Workspace{}, fmt.Errorf("inspect workspace owner: %w", err)
	}
	if !info.IsDir() {
		return model.Workspace{}, fmt.Errorf("workspace owner path is not a directory")
	}
	store, err := h.openStore(grant.Owner)
	if err != nil {
		return model.Workspace{}, fmt.Errorf("open workspace store: %w", err)
	}
	workspace, err := store.GetWorkspace(grant.Workspace)
	if err != nil {
		return model.Workspace{}, err
	}
	return *workspace, nil
}

func (h *Handler) noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func (h *Handler) workspaceExists(w http.ResponseWriter, name string) bool {
	if _, err := h.service.Store.GetWorkspace(name); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, "workspace not found", http.StatusNotFound)
		} else {
			http.Error(w, "failed to load workspace", http.StatusInternalServerError)
		}
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write workspace sharing response: %v", err)
	}
}
