package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"github.com/redis/go-redis/v9"
)

// UploadStorage stores upload metadata and verifies chunks. Its mutable operations
// must be serialized by the upload coordinator.
type UploadStorage struct {
	root         string
	owner        string
	verified     map[string]map[string]bool
	cache        *redis.Client
	cacheRetryAt time.Time
	// state is shared between server processes; nil keeps everything in manifest.json.
	state  UploadStateStore
	holder string
}

// staleTempAge is how old a leftover temporary file must be before it is
// removed, so a file another process is still writing is never deleted.
const staleTempAge = 2 * time.Hour

func NewUploadStorage(dataDir, owner string) *UploadStorage {
	return &UploadStorage{root: filepath.Join(dataDir, "uploads"), owner: owner}
}

// WithCache shares verified chunk fingerprints between Kubernetes Pods.
func (u *UploadStorage) WithCache(cache *redis.Client) *UploadStorage {
	u.cache = cache
	return u
}

func (u *UploadStorage) Root() string         { return u.root }
func (u *UploadStorage) Dir(id string) string { return filepath.Join(u.root, id) }

func SyncUploadDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (u *UploadStorage) Save(s *UploadSession) error {
	if u.state == nil {
		return saveUploadAt(s, u.Dir(s.ID))
	}
	return u.saveState(s)
}

func (u *UploadStorage) Create(workspace string, files []UploadFile, total int64, mode string, options *UploadImportOptions) (*UploadSession, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	s := &UploadSession{
		ID: hex.EncodeToString(random[:]), Owner: u.owner, Workspace: workspace,
		Files: files, Chunks: map[string]string{}, State: "uploading",
		ExpiresAt: time.Now().UTC().Add(UploadLifetime), TotalBytes: total, ChunkSize: UploadChunkSize,
		Mode: mode, Import: options,
	}
	tempDir, err := os.MkdirTemp(u.Root(), ".new-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	if u.state == nil {
		if err := saveUploadAt(s, tempDir); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(tempDir, u.Dir(s.ID)); err != nil {
		return nil, err
	}
	if err := SyncUploadDir(u.Root()); err != nil {
		return nil, err
	}
	if u.state != nil {
		if err := u.state.Create(uploadStateOf(s)); err != nil {
			if rmErr := os.RemoveAll(u.Dir(s.ID)); rmErr != nil {
				log.Printf("remove upload directory after failed registration: %v", rmErr)
			}
			return nil, err
		}
	}
	return s, nil
}

func saveUploadAt(s *UploadSession, dir string) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".manifest-")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(path, filepath.Join(dir, "manifest.json")); err != nil {
		return err
	}
	return SyncUploadDir(dir)
}

func (u *UploadStorage) LoadMetadata(id string) (*UploadSession, error) {
	if !ValidUploadDigest(id) {
		return nil, os.ErrNotExist
	}
	if u.state != nil {
		state, err := u.state.Get(u.owner, id)
		if err != nil {
			return nil, err
		}
		session := uploadSessionFromState(state)
		if err := u.validateMetadata(session, id); err != nil {
			return nil, err
		}
		return session, nil
	}
	s, err := u.readManifest(id)
	if err != nil {
		return nil, err
	}
	if err := u.validateMetadata(s, id); err != nil {
		return nil, err
	}
	return s, nil
}

func (u *UploadStorage) readManifest(id string) (*UploadSession, error) {
	b, err := os.ReadFile(filepath.Join(u.Dir(id), "manifest.json"))
	if err != nil {
		return nil, err
	}
	var s UploadSession
	if err = json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (u *UploadStorage) validateMetadata(s *UploadSession, id string) error {
	if s.ID != id || s.Owner != u.owner {
		return os.ErrNotExist
	}
	if s.ChunkSize != UploadChunkSize {
		return fmt.Errorf("invalid upload metadata")
	}
	if err := utils.ValidateWorkspaceName(s.Workspace); err != nil {
		return fmt.Errorf("invalid upload workspace: %w", err)
	}
	return nil
}

func (u *UploadStorage) Load(id string) (*UploadSession, error) {
	metadata, err := u.LoadMetadata(id)
	if err != nil {
		return nil, err
	}
	s := *metadata
	dir := u.Dir(id)
	if s.State == "complete" {
		s.SavedBytes = s.TotalBytes
		return &s, nil
	}
	if s.Chunks == nil {
		s.Chunks = make(map[string]string)
	}
	if u.cache == nil && u.verified == nil {
		u.verified = make(map[string]map[string]bool)
	}
	if u.cache == nil && u.verified[id] == nil {
		u.verified[id] = make(map[string]bool)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	changed := false
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".chunk-") || strings.HasPrefix(name, ".manifest-") {
			if u.state != nil {
				// Another process may be writing this file right now.
				info, err := entry.Info()
				if err != nil || time.Since(info.ModTime()) < staleTempAge {
					continue
				}
			}
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			continue
		}
		var file, chunk int
		var digest string
		if _, err := fmt.Sscanf(name, "chunk-%d-%d-%s", &file, &chunk, &digest); err != nil {
			continue
		}
		size, ok := ExpectedUploadChunk(&s, file, chunk)
		if !ok || !ValidUploadDigest(digest) || name != fmt.Sprintf("chunk-%d-%d-%s", file, chunk, digest) {
			return nil, fmt.Errorf("invalid stored chunk")
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() != size {
			return nil, fmt.Errorf("stored chunk size mismatch")
		}
		key := UploadChunkKey(file, chunk)
		if old, exists := s.Chunks[key]; exists && old != digest {
			return nil, fmt.Errorf("conflicting stored chunk")
		}
		if !u.isVerified(id, key, digest, info) {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			hash := sha256.New()
			_, err = io.Copy(hash, f)
			closeErr := f.Close()
			if err != nil {
				return nil, err
			}
			if closeErr != nil {
				return nil, closeErr
			}
			if hex.EncodeToString(hash.Sum(nil)) != digest {
				return nil, fmt.Errorf("stored chunk checksum mismatch")
			}
			u.markVerified(id, key, digest, info)
		}
		if _, exists := s.Chunks[key]; !exists {
			s.Chunks[key] = digest
			changed = true
		}
	}
	s.SavedBytes = 0
	for key, digest := range s.Chunks {
		var file, chunk int
		if _, err := fmt.Sscanf(key, "%d-%d", &file, &chunk); err != nil || key != UploadChunkKey(file, chunk) || !ValidUploadDigest(digest) {
			return nil, fmt.Errorf("invalid chunk manifest")
		}
		size, ok := ExpectedUploadChunk(&s, file, chunk)
		if !ok {
			return nil, fmt.Errorf("invalid chunk manifest")
		}
		info, err := os.Stat(filepath.Join(dir, fmt.Sprintf("chunk-%d-%d-%s", file, chunk, digest)))
		if err != nil || !info.Mode().IsRegular() || info.Size() != size {
			return nil, fmt.Errorf("missing stored chunk %s", key)
		}
		s.SavedBytes += size
	}
	if changed {
		if u.state == nil {
			if err := u.Save(&s); err != nil {
				return nil, err
			}
		} else if err := u.touch(&s); err != nil {
			return nil, err
		}
	}
	return &s, nil
}

func (u *UploadStorage) verifiedKey(id, key, digest string, info os.FileInfo) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%d", u.owner, id, key, digest, info.Size(), info.ModTime().UnixNano())))
	return "sim-gui:upload-verified:" + hex.EncodeToString(sum[:])
}

func (u *UploadStorage) isVerified(id, key, digest string, info os.FileInfo) bool {
	if u.cache != nil {
		if time.Now().Before(u.cacheRetryAt) {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		result, err := u.cache.Get(ctx, u.verifiedKey(id, key, digest, info)).Result()
		if err != nil && err != redis.Nil {
			log.Printf("upload verification cache read: %v", err)
			u.cacheRetryAt = time.Now().Add(5 * time.Second)
		}
		return err == nil && result == "verified"
	}
	return u.verified[id][key]
}

func (u *UploadStorage) markVerified(id, key, digest string, info os.FileInfo) {
	if u.cache != nil {
		if time.Now().Before(u.cacheRetryAt) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := u.cache.Set(ctx, u.verifiedKey(id, key, digest, info), "verified", UploadLifetime).Err(); err != nil {
			log.Printf("upload verification cache write: %v", err)
			u.cacheRetryAt = time.Now().Add(5 * time.Second)
		}
		return
	}
	if u.verified == nil {
		u.verified = make(map[string]map[string]bool)
	}
	if u.verified[id] == nil {
		u.verified[id] = make(map[string]bool)
	}
	u.verified[id][key] = true
}

func (u *UploadStorage) Forget(id string) { delete(u.verified, id) }

func (u *UploadStorage) RemoveCompletedData(s *UploadSession) error {
	if s == nil || !ValidUploadDigest(s.ID) {
		return os.ErrNotExist
	}
	dir := u.Dir(s.ID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "chunk-") || strings.HasPrefix(name, ".chunk-") ||
			strings.HasPrefix(name, ".manifest-") || name == "prepared" {
			if err := os.RemoveAll(filepath.Join(dir, name)); err != nil {
				return err
			}
		}
	}
	return SyncUploadDir(dir)
}
