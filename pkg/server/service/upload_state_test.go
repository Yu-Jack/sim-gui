package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type memState struct {
	mu       sync.Mutex
	sessions map[string]UploadState
}

func newMemState() *memState { return &memState{sessions: map[string]UploadState{}} }

func (m *memState) Create(st UploadState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[st.ID]; ok {
		return os.ErrExist
	}
	m.sessions[st.ID] = st
	return nil
}

func (m *memState) Get(owner, id string) (UploadState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.sessions[id]
	if !ok || st.Owner != owner {
		return UploadState{}, os.ErrNotExist
	}
	return st, nil
}

func (m *memState) Update(owner, id string, fn func(*UploadState) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.sessions[id]
	if !ok || st.Owner != owner {
		return os.ErrNotExist
	}
	if err := fn(&st); err != nil {
		return err
	}
	m.sessions[id] = st
	return nil
}

func (m *memState) List(owner string) ([]UploadState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []UploadState
	for _, st := range m.sessions {
		if st.Owner == owner {
			result = append(result, st)
		}
	}
	return result, nil
}

func (m *memState) Delete(owner, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if st, ok := m.sessions[id]; !ok || st.Owner != owner {
		return os.ErrNotExist
	}
	delete(m.sessions, id)
	return nil
}

// twoProcesses returns two storages that share one directory and one state,
// the way two server Pods share a volume and the cluster.
func twoProcesses(t *testing.T) (a, b *UploadStorage, state *memState) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "uploads"), 0o700); err != nil {
		t.Fatal(err)
	}
	state = newMemState()
	a = NewUploadStorage(dir, "user-a").WithState(state, "pod-a")
	b = NewUploadStorage(dir, "user-a").WithState(state, "pod-b")
	return a, b, state
}

func newSharedSession(t *testing.T, a *UploadStorage, data []byte) *UploadSession {
	t.Helper()
	sum := sha256.Sum256(data)
	files := []UploadFile{{Name: "bundle.zip", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}}
	s, err := a.Create("example", files, int64(len(data)), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func chunkDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestSharedUploadVisibleAcrossProcesses(t *testing.T) {
	a, b, _ := twoProcesses(t)
	data := []byte("example bundle content")
	s := newSharedSession(t, a, data)

	loaded, err := b.Load(s.ID)
	if err != nil {
		t.Fatalf("second process cannot load the session: %v", err)
	}
	if err := b.SaveChunk(loaded, 0, 0, int64(len(data)), chunkDigest(data), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	seen, err := a.Load(s.ID)
	if err != nil || seen.SavedBytes != int64(len(data)) {
		t.Fatalf("chunk from the other process: saved=%v err=%v", seen, err)
	}
	// The same chunk sent again, possibly to the other process, is accepted.
	if err := a.SaveChunk(seen, 0, 0, int64(len(data)), chunkDigest(data), bytes.NewReader(data)); err != nil {
		t.Fatalf("repeated chunk: %v", err)
	}
	other, err := NewUploadStorage(a.root[:len(a.root)-len("/uploads")], "user-b").WithState(a.state, "pod-c").Load(s.ID)
	if err == nil {
		t.Fatalf("another owner loaded the session: %+v", other)
	}
}

func TestSharedUploadVerificationCache(t *testing.T) {
	first, second, _ := twoProcesses(t)
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = clientA.Close(); _ = clientB.Close() })
	first.WithCache(clientA)
	second.WithCache(clientB)
	data := []byte("example")
	s := newSharedSession(t, first, data)
	loaded, err := first.Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	digest := chunkDigest(data)
	if err := first.SaveChunk(loaded, 0, 0, int64(len(data)), digest, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(first.Dir(s.ID), "chunk-0-0-"+digest)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !second.isVerified(s.ID, "0-0", digest, info) {
		t.Fatal("second process did not see verified fingerprint")
	}
	server.Close()
	if _, err := second.Load(s.ID); err != nil {
		t.Fatalf("cache outage should rehash the chunk: %v", err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Load(s.ID); err == nil {
		t.Fatal("damaged chunk was accepted when cache was unavailable")
	}
}

func TestChunkUploadPersistsMetadataWithoutManifest(t *testing.T) {
	a, _, state := twoProcesses(t)
	data := []byte("example bundle content")
	s := newSharedSession(t, a, data)
	manifest := filepath.Join(a.Dir(s.ID), "manifest.json")
	if _, err := os.Stat(manifest); !os.IsNotExist(err) {
		t.Fatalf("CRD-backed session wrote a manifest: %v", err)
	}
	loaded, err := a.Load(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SaveChunk(loaded, 0, 0, int64(len(data)), chunkDigest(data), bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Load(s.ID); err != nil {
		t.Fatal(err)
	}
	stored, err := state.Get("user-a", s.ID)
	if err != nil || stored.Chunks["0-0"] != chunkDigest(data) || stored.SavedBytes != int64(len(data)) {
		t.Fatalf("chunk metadata was not persisted: %+v, %v", stored, err)
	}
}

func TestStatePersistsSessionMetadataAndRemoveIsVisibleEverywhere(t *testing.T) {
	a, b, _ := twoProcesses(t)
	s := newSharedSession(t, a, []byte("example"))
	s.State = "processing"
	if err := a.Save(s); err != nil {
		t.Fatal(err)
	}
	got, err := b.LoadMetadata(s.ID)
	if err != nil || got.State != "processing" {
		t.Fatalf("state seen by other process = %v, %v", got, err)
	}
	if got.ChunkSize != UploadChunkSize || len(got.Files) != 1 || got.Files[0].Name != "bundle.zip" {
		t.Fatalf("upload metadata not shared through state: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(a.Dir(s.ID), "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("CRD-backed session kept a manifest: %v", err)
	}
	if err := b.Remove(s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.LoadMetadata(s.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed session still loads: %v", err)
	}
	if _, err := os.Stat(a.Dir(s.ID)); !os.IsNotExist(err) {
		t.Fatalf("session directory remains: %v", err)
	}
}

func TestImportClaimIsExclusiveUntilHeartbeatExpires(t *testing.T) {
	a, b, state := twoProcesses(t)
	s := newSharedSession(t, a, []byte("example"))

	if ok, err := a.ClaimImport(s.ID); err != nil || !ok {
		t.Fatalf("first claim = %v, %v", ok, err)
	}
	if ok, err := b.ClaimImport(s.ID); err != nil || ok {
		t.Fatalf("second process also claimed the import: %v, %v", ok, err)
	}
	if other, _ := b.ImportClaimedElsewhere(s.ID); !other {
		t.Fatal("claim is not visible to the other process")
	}
	if err := b.HeartbeatImport(s.ID); err == nil {
		t.Fatal("a process without the claim renewed it")
	}
	if err := a.HeartbeatImport(s.ID); err != nil {
		t.Fatal(err)
	}

	// A crashed holder stops sending heartbeats, so its claim expires.
	state.mu.Lock()
	st := state.sessions[s.ID]
	st.ImportHeartbeatAt = time.Now().Add(-2 * UploadClaimTTL)
	state.sessions[s.ID] = st
	state.mu.Unlock()
	if ok, err := b.ClaimImport(s.ID); err != nil || !ok {
		t.Fatalf("takeover of a stale claim = %v, %v", ok, err)
	}

	// Finishing the import releases the claim.
	s.State = "complete"
	if err := b.Save(s); err != nil {
		t.Fatal(err)
	}
	if st, _ := state.Get("user-a", s.ID); st.ImportHolder != "" {
		t.Fatalf("claim kept after completion: %+v", st)
	}
}

func TestSharedLoadKeepsFreshTempFilesOfOtherProcesses(t *testing.T) {
	a, b, _ := twoProcesses(t)
	s := newSharedSession(t, a, []byte("example"))
	fresh := filepath.Join(a.Dir(s.ID), ".chunk-fresh")
	stale := filepath.Join(a.Dir(s.ID), ".chunk-stale")
	for _, p := range []string{fresh, stale} {
		if err := os.WriteFile(p, []byte("partial"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * staleTempAge)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Load(s.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a chunk another process may still be writing was deleted: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale temporary file kept: %v", err)
	}
}

func TestCleanUploadsHandlesSharedStateLeftovers(t *testing.T) {
	a, _, state := twoProcesses(t)
	svc := &Service{}
	kept := newSharedSession(t, a, []byte("example"))

	orphanOld := filepath.Join(a.Root(), hex64('a'))
	orphanNew := filepath.Join(a.Root(), hex64('b'))
	for _, dir := range []string{orphanOld, orphanNew} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * staleTempAge)
	if err := os.Chtimes(orphanOld, old, old); err != nil {
		t.Fatal(err)
	}
	// A session whose files vanished, for example after an interrupted delete.
	if err := state.Create(UploadState{ID: hex64('c'), Owner: "user-a", Workspace: "example", State: "uploading", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	sessions, err := svc.CleanUploads(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != kept.ID {
		t.Fatalf("sessions = %+v, want only %s", sessions, kept.ID)
	}
	if _, err := os.Stat(orphanOld); !os.IsNotExist(err) {
		t.Fatal("old orphan directory was kept")
	}
	if _, err := os.Stat(orphanNew); err != nil {
		t.Fatal("a recent directory without state was removed; its creator may still be registering it")
	}
	if _, err := state.Get("user-a", hex64('c')); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("state without files was kept")
	}
}

func TestCleanUploadsKeepsExpiredProcessingSession(t *testing.T) {
	storage, _, state := twoProcesses(t)
	s := newSharedSession(t, storage, []byte("example"))
	if err := state.Update("user-a", s.ID, func(st *UploadState) error {
		st.State = "processing"
		st.ExpiresAt = time.Now().Add(-time.Hour)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sessions, err := (&Service{}).CleanUploads(storage, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != s.ID {
		t.Fatal("an expired session being imported by another process was removed")
	}
	if _, err := os.Stat(storage.Dir(s.ID)); err != nil {
		t.Fatalf("processing upload directory was removed: %v", err)
	}
}

func TestCleanUploadsKeepsDamagedProcessingSession(t *testing.T) {
	storage, _, state := twoProcesses(t)
	s := newSharedSession(t, storage, []byte("example"))
	if err := state.Update("user-a", s.ID, func(st *UploadState) error {
		st.State = "processing"
		st.ExpiresAt = time.Now().Add(-time.Hour)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage.Dir(s.ID), "chunk-0-0-invalid"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	sessions, err := (&Service{}).CleanUploads(storage, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].State != "processing" {
		t.Fatalf("processing session not preserved: %+v", sessions)
	}
}

func TestConcurrentUploadQuotaAcrossProcesses(t *testing.T) {
	firstStorage, secondStorage, _ := twoProcesses(t)
	for i := 0; i < UploadMaxSessions-1; i++ {
		newSharedSession(t, firstStorage, []byte("example"))
	}
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	type worker struct {
		svc     *Service
		storage *UploadStorage
	}
	workers := []worker{
		{&Service{workspaceRedis: clientA, UserKey: "user-a"}, firstStorage},
		{&Service{workspaceRedis: clientB, UserKey: "user-a"}, secondStorage},
	}
	results := make(chan error, len(workers))
	start := make(chan struct{})
	for _, w := range workers {
		go func() {
			<-start
			unlock, err := w.svc.LockUploads(context.Background())
			if err != nil {
				results <- err
				return
			}
			defer unlock()
			sessions, err := w.svc.CleanUploads(w.storage, nil)
			if err == nil {
				err = CheckUploadQuota(sessions, 1)
			}
			if err == nil {
				_, err = w.storage.Create("example", []UploadFile{{Name: "bundle.zip", Size: 1, SHA256: chunkDigest([]byte("x"))}}, 1, "", nil)
			}
			results <- err
		}()
	}
	close(start)
	succeeded, rejected := 0, 0
	for range workers {
		switch err := <-results; {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrUploadQuota):
			rejected++
		default:
			t.Fatalf("unexpected upload error: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("quota results: succeeded=%d rejected=%d", succeeded, rejected)
	}
}

func hex64(c byte) string { return string(bytes.Repeat([]byte{c}, 64)) }
