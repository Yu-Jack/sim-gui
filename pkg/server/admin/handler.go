package admin

import (
	"context"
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
	"github.com/redis/go-redis/v9"
)

const storageCacheTTL = 10 * time.Second

// Handler serves the administration endpoint after the server authorizes access.
type Handler struct {
	root      string
	base      *service.Service
	storageMu sync.Mutex
	storage   *storageSnapshot
	storageAt time.Time
	cache     *redis.Client
	// workspaces returns a user's stored workspaces; it defaults to reading data.json.
	workspaces func(user string) ([]model.Workspace, error)
	profiles   ProfileStore
}

// NewHandler creates an administration handler rooted at the shared data directory.
func NewHandler(root string, base *service.Service) *Handler {
	h := &Handler{root: root, base: base, profiles: NewFileProfiles(root)}
	if base != nil {
		h.cache = base.CacheRedis()
	}
	h.workspaces = h.readWorkspaceFile
	return h
}

// SetProfileStore replaces where user logins are read from.
func (h *Handler) SetProfileStore(profiles ProfileStore) { h.profiles = profiles }

// SetWorkspaceSource replaces where workspace metadata is read from. The
// source returns os.ErrNotExist for a user without a workspace store.
func (h *Handler) SetWorkspaceSource(source func(user string) ([]model.Workspace, error)) {
	h.workspaces = source
}

func (h *Handler) readWorkspaceFile(user string) ([]model.Workspace, error) {
	data, err := os.ReadFile(filepath.Join(h.root, "users", user, "data.json"))
	if err != nil {
		return nil, err
	}
	var stored map[string]model.Workspace
	if err := json.Unmarshal(data, &stored); err != nil || stored == nil {
		return nil, errors.New("invalid workspace store")
	}
	result := make([]model.Workspace, 0, len(stored))
	for _, ws := range stored {
		result = append(result, ws)
	}
	return result, nil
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
	storageSnapshot := h.storageSnapshotFor(r.Context(), entries)
	response.Storage = storageSnapshot.filesystem
	response.Users = make([]User, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || (entry.Name() != "local" && !userDirectory.MatchString(entry.Name())) {
			continue
		}
		user := User{User: entry.Name(), Login: h.profiles.Login(entry.Name()), Workspaces: []Workspace{}}
		storage := storageSnapshot.users[entry.Name()]
		if storage != nil {
			user.StorageBytes = &storage.userBytes
			userOtherBytes := storage.userBytes
			user.OtherStorageBytes = &userOtherBytes
		}
		workspaces, err := h.workspaces(entry.Name())
		if errors.Is(err, os.ErrNotExist) {
			response.Users = append(response.Users, user)
			continue
		}
		if err != nil {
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

func (h *Handler) storageSnapshotFor(ctx context.Context, entries []os.DirEntry) *storageSnapshot {
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	shared := h.cache
	if shared != nil {
		data, err := shared.Get(ctx, "sim-gui:admin:storage").Bytes()
		if err == nil {
			snapshot, decodeErr := decodeStorageSnapshot(data)
			if decodeErr == nil && storageHasUsers(snapshot, entries) {
				return snapshot
			}
			if decodeErr != nil {
				log.Printf("admin storage cache decode: %v", decodeErr)
			}
		} else if !errors.Is(err, redis.Nil) && ctx.Err() == nil {
			log.Printf("admin storage cache read: %v", err)
		}
	} else if h.storage != nil && time.Since(h.storageAt) < storageCacheTTL && storageHasUsers(h.storage, entries) {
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
		var uploads service.UploadStateStore
		if h.base != nil {
			uploads = h.base.UploadStates
		}
		storage, err := scanUserStorage(h.root, entry.Name(), uploads)
		if err != nil {
			log.Printf("admin: storage unavailable for %s: %v", entry.Name(), err)
			continue
		}
		snapshot.users[entry.Name()] = storage
	}
	if shared != nil {
		data, err := encodeStorageSnapshot(snapshot)
		if err != nil {
			log.Printf("admin storage cache encode: %v", err)
		} else if err := shared.Set(ctx, "sim-gui:admin:storage", data, storageCacheTTL).Err(); err != nil && ctx.Err() == nil {
			log.Printf("admin storage cache write: %v", err)
		}
	} else {
		h.storage = snapshot
		h.storageAt = time.Now()
	}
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
