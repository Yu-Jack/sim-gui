package admin

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

const storageCacheTTL = 10 * time.Second

// Handler serves the administration endpoint after the server authorizes access.
type Handler struct {
	root      string
	base      *service.Service
	storageMu sync.Mutex
	storage   *storageSnapshot
	storageAt time.Time
}

// NewHandler creates an administration handler rooted at the shared data directory.
func NewHandler(root string, base *service.Service) *Handler {
	return &Handler{root: root, base: base}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	response := Response{Users: []User{}}
	entries, err := os.ReadDir(filepath.Join(h.root, "users"))
	if errors.Is(err, os.ErrNotExist) {
		entries = nil
	} else if err != nil {
		log.Printf("admin list users: %v", err)
		http.Error(w, "failed to list users", http.StatusInternalServerError)
		return
	}
	storageSnapshot := h.storageSnapshotFor(entries)
	response.Storage = storageSnapshot.filesystem
	response.Users = make([]User, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		user := User{User: entry.Name(), Login: ReadLogin(h.root, entry.Name()), Workspaces: []Workspace{}}
		storage := storageSnapshot.users[entry.Name()]
		if storage != nil {
			user.StorageBytes = &storage.userBytes
			userOtherBytes := storage.userBytes
			user.OtherStorageBytes = &userOtherBytes
		}
		data, err := os.ReadFile(filepath.Join(h.root, "users", entry.Name(), "data.json"))
		if errors.Is(err, os.ErrNotExist) {
			response.Users = append(response.Users, user)
			continue
		}
		var workspaces map[string]model.Workspace
		if err != nil || json.Unmarshal(data, &workspaces) != nil || workspaces == nil {
			log.Printf("admin: unable to read workspace store for %s", entry.Name())
			user.Error = true
			response.Users = append(response.Users, user)
			continue
		}
		scoped := &service.Service{UserKey: entry.Name()}
		for _, ws := range workspaces {
			summary := h.workspaceSummary(r.Context(), scoped, ws)
			if storage != nil {
				workspaceBytes := storage.workspaceBytes[summary.Name]
				var versionBytesTotal uint64
				for i := range summary.Versions {
					versionBytes := storage.versionBytes[summary.Name][summary.Versions[i].ID]
					summary.Versions[i].StorageBytes = &versionBytes
					versionBytesTotal += versionBytes
				}
				if otherBytes, ok := storageDifference(workspaceBytes, versionBytesTotal); ok {
					pendingBytes := storage.pendingUploadBytes[summary.Name]
					totalBytes := workspaceBytes + pendingBytes
					summary.StorageBytes = &totalBytes
					summary.PendingUploadBytes = &pendingBytes
					summary.OtherStorageBytes = &otherBytes
				} else {
					log.Printf("admin: inconsistent storage totals for %s/%s", entry.Name(), summary.Name)
				}
			}
			user.Workspaces = append(user.Workspaces, summary)
		}
		sort.Slice(user.Workspaces, func(i, j int) bool { return user.Workspaces[i].Name < user.Workspaces[j].Name })
		if storage != nil {
			workspaceBytesTotal := uint64(0)
			allWorkspaceStorageKnown := true
			for _, workspace := range user.Workspaces {
				if workspace.StorageBytes == nil {
					allWorkspaceStorageKnown = false
					break
				}
				workspaceBytesTotal += *workspace.StorageBytes
			}
			if allWorkspaceStorageKnown {
				if otherBytes, ok := storageDifference(storage.userBytes, workspaceBytesTotal); ok {
					user.OtherStorageBytes = &otherBytes
				} else {
					log.Printf("admin: inconsistent user storage total for %s", entry.Name())
				}
			}
		}
		response.Users = append(response.Users, user)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("admin response: %v", err)
	}
}

func (h *Handler) storageSnapshotFor(entries []os.DirEntry) *storageSnapshot {
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	if h.storage != nil && time.Since(h.storageAt) < storageCacheTTL && storageHasUsers(h.storage, entries) {
		return h.storage
	}

	snapshot := &storageSnapshot{users: make(map[string]*userStorage)}
	filesystem, err := filesystemStorage(h.root)
	if err != nil {
		log.Printf("admin: filesystem storage unavailable: %v", err)
	} else {
		snapshot.filesystem = filesystem
	}
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		snapshot.users[entry.Name()] = nil
		storage, err := scanUserStorage(h.root, entry.Name())
		if err != nil {
			log.Printf("admin: storage unavailable for %s: %v", entry.Name(), err)
			continue
		}
		snapshot.users[entry.Name()] = storage
	}
	h.storage = snapshot
	h.storageAt = time.Now()
	return snapshot
}

func storageHasUsers(snapshot *storageSnapshot, entries []os.DirEntry) bool {
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		if _, ok := snapshot.users[entry.Name()]; !ok {
			return false
		}
	}
	return true
}
