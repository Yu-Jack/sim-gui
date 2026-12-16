package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func filesystemStorage(root string) (*Storage, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(root, &stat); err != nil {
		return nil, err
	}
	if stat.Bsize <= 0 {
		return nil, errors.New("filesystem reported an invalid block size")
	}
	blockSize := uint64(stat.Bsize)
	capacity := stat.Blocks * blockSize
	free := stat.Bfree * blockSize
	if free > capacity {
		return nil, errors.New("filesystem free space exceeds capacity")
	}
	return &Storage{
		UsedBytes:     capacity - free,
		CapacityBytes: capacity,
	}, nil
}

func scanUserStorage(root, user string, uploads service.UploadStateStore) (*userStorage, error) {
	storage := &userStorage{
		workspaceBytes:     make(map[string]uint64),
		pendingUploadBytes: make(map[string]uint64),
		versionBytes:       make(map[string]map[string]uint64),
	}
	userDir := filepath.Join(root, "users", user)
	if err := addStorageTree(storage, userDir, 1); err != nil {
		return nil, err
	}
	editorDir := filepath.Join(root, "code-server-project", user)
	if err := addStorageTree(storage, editorDir, 0); err != nil {
		return nil, err
	}
	if err := addUploadStorage(storage, filepath.Join(root, "uploads"), user, uploads); err != nil {
		return nil, err
	}
	return storage, nil
}

func addStorageTree(storage *userStorage, treeRoot string, workspaceOffset int) error {
	if _, err := os.Lstat(treeRoot); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(treeRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		size, err := allocatedFileBytes(info)
		if err != nil {
			return err
		}
		storage.userBytes += size
		if workspaceOffset < 0 {
			return nil
		}

		relative, err := filepath.Rel(treeRoot, path)
		if err != nil {
			return err
		}
		parts := strings.Split(relative, string(os.PathSeparator))
		if workspaceOffset == 1 {
			if len(parts) < 2 || parts[0] != "workspaces" {
				return nil
			}
			parts = parts[1:]
		}
		if len(parts) < 1 {
			return nil
		}
		workspace := parts[0]
		storage.workspaceBytes[workspace] += size
		if len(parts) < 3 {
			return nil
		}
		version := parts[1]
		if storage.versionBytes[workspace] == nil {
			storage.versionBytes[workspace] = make(map[string]uint64)
		}
		storage.versionBytes[workspace][version] += size
		return nil
	})
}

func addUploadStorage(storage *userStorage, uploadRoot, user string, uploads service.UploadStateStore) error {
	if uploads != nil {
		sessions, err := uploads.List(user)
		if err != nil {
			return fmt.Errorf("list upload sessions: %w", err)
		}
		for _, session := range sessions {
			if !service.ValidUploadDigest(session.ID) {
				return fmt.Errorf("invalid upload session ID %q", session.ID)
			}
			sessionDir := filepath.Join(uploadRoot, session.ID)
			before := storage.userBytes
			if err := addStorageTree(storage, sessionDir, -1); err != nil {
				return err
			}
			storage.pendingUploadBytes[session.Workspace] += storage.userBytes - before
		}
		return nil
	}

	// The JSON backend keeps upload ownership in each on-disk manifest.
	entries, err := os.ReadDir(uploadRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sessionDir := filepath.Join(uploadRoot, entry.Name())
		data, err := os.ReadFile(filepath.Join(sessionDir, "manifest.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var manifest struct {
			Owner     string `json:"owner"`
			Workspace string `json:"workspace"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			log.Printf("admin: unable to read upload manifest in %s: %v", entry.Name(), err)
			continue
		}
		if manifest.Owner == "" || manifest.Workspace == "" {
			log.Printf("admin: unable to identify upload owner in %s", entry.Name())
			continue
		}
		if manifest.Owner != user {
			continue
		}
		before := storage.userBytes
		if err := addStorageTree(storage, sessionDir, -1); err != nil {
			return err
		}
		storage.pendingUploadBytes[manifest.Workspace] += storage.userBytes - before
	}
	return nil
}

func allocatedFileBytes(info os.FileInfo) (uint64, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Blocks < 0 {
		return 0, fmt.Errorf("allocated blocks unavailable for %s", info.Name())
	}
	return uint64(stat.Blocks) * 512, nil
}

func storageDifference(total, included uint64) (uint64, bool) {
	if included > total {
		return 0, false
	}
	return total - included, true
}
