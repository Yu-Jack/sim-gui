package admin

import (
	"encoding/json"
	"fmt"
)

type cachedUserStorage struct {
	UserBytes          uint64                       `json:"userBytes"`
	WorkspaceBytes     map[string]uint64            `json:"workspaceBytes"`
	PendingUploadBytes map[string]uint64            `json:"pendingUploadBytes"`
	VersionBytes       map[string]map[string]uint64 `json:"versionBytes"`
}

type cachedStorageSnapshot struct {
	Filesystem *Storage                      `json:"filesystem"`
	Users      map[string]*cachedUserStorage `json:"users"`
}

func encodeStorageSnapshot(snapshot *storageSnapshot) ([]byte, error) {
	cached := cachedStorageSnapshot{Filesystem: snapshot.filesystem, Users: make(map[string]*cachedUserStorage, len(snapshot.users))}
	for user, storage := range snapshot.users {
		if storage != nil {
			cached.Users[user] = &cachedUserStorage{
				UserBytes: storage.userBytes, WorkspaceBytes: storage.workspaceBytes,
				PendingUploadBytes: storage.pendingUploadBytes, VersionBytes: storage.versionBytes,
			}
		} else {
			cached.Users[user] = nil
		}
	}
	return json.Marshal(cached)
}

func decodeStorageSnapshot(data []byte) (*storageSnapshot, error) {
	var cached cachedStorageSnapshot
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil, err
	}
	if cached.Users == nil {
		return nil, fmt.Errorf("missing cached users")
	}
	snapshot := &storageSnapshot{filesystem: cached.Filesystem, users: make(map[string]*userStorage, len(cached.Users))}
	for user, storage := range cached.Users {
		if storage != nil {
			snapshot.users[user] = &userStorage{
				userBytes: storage.UserBytes, workspaceBytes: storage.WorkspaceBytes,
				pendingUploadBytes: storage.PendingUploadBytes, versionBytes: storage.VersionBytes,
			}
		} else {
			snapshot.users[user] = nil
		}
	}
	return snapshot, nil
}
