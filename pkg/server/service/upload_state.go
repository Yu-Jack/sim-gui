package service

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// UploadClaimTTL is how long an import claim stays valid without a heartbeat.
const UploadClaimTTL = 90 * time.Second

// UploadHeartbeatInterval is how often a running import renews its claim.
const UploadHeartbeatInterval = 20 * time.Second

var errUploadClaimed = errors.New("upload import is claimed by another process")

// UploadState is the complete upload-session metadata shared by server Pods.
type UploadState struct {
	ID, Owner, Workspace, Mode string
	TotalBytes                 int64
	State, Error, VersionID    string
	ExpiresAt                  time.Time
	ImportHolder               string
	ImportHeartbeatAt          time.Time
	Files                      []UploadFile
	Chunks                     map[string]string
	ChunkSize, SavedBytes      int64
	Import                     *UploadImportOptions
	Result                     *ImportBundlesResult
}

// UploadStateStore keeps UploadState in shared storage. Update applies fn with
// optimistic concurrency, so fn may run more than once. Missing sessions are
// reported as os.ErrNotExist and an existing one as os.ErrExist.
type UploadStateStore interface {
	Create(state UploadState) error
	Get(owner, id string) (UploadState, error)
	Update(owner, id string, fn func(*UploadState) error) error
	List(owner string) ([]UploadState, error)
	Delete(owner, id string) error
}

func (st UploadState) claimedByOther(holder string, now time.Time) bool {
	return st.ImportHolder != "" && st.ImportHolder != holder && now.Sub(st.ImportHeartbeatAt) < UploadClaimTTL
}

func uploadStateOf(s *UploadSession) UploadState {
	state := UploadState{
		ID: s.ID, Owner: s.Owner, Workspace: s.Workspace, Mode: s.Mode, TotalBytes: s.TotalBytes,
		State: s.State, Error: s.Error, VersionID: s.VersionID, ExpiresAt: s.ExpiresAt,
		Files: s.Files, Chunks: s.Chunks, ChunkSize: s.ChunkSize, SavedBytes: s.SavedBytes,
		Import: s.Import, Result: s.Result,
	}
	return cloneUploadState(state)
}

func uploadSessionFromState(state UploadState) *UploadSession {
	state = cloneUploadState(state)
	return &UploadSession{
		ID: state.ID, Owner: state.Owner, Workspace: state.Workspace, Files: state.Files,
		Chunks: state.Chunks, State: state.State, Error: state.Error, VersionID: state.VersionID,
		ExpiresAt: state.ExpiresAt, SavedBytes: state.SavedBytes, TotalBytes: state.TotalBytes,
		ChunkSize: state.ChunkSize, Mode: state.Mode, Import: state.Import, Result: state.Result,
	}
}

func cloneUploadState(state UploadState) UploadState {
	state.Files = append([]UploadFile(nil), state.Files...)
	if state.Chunks != nil {
		chunks := make(map[string]string, len(state.Chunks))
		for key, digest := range state.Chunks {
			chunks[key] = digest
		}
		state.Chunks = chunks
	}
	if state.Import != nil {
		options := *state.Import
		state.Import = &options
	}
	if state.Result != nil {
		result := *state.Result
		result.Versions = append([]ImportedVersionResult(nil), state.Result.Versions...)
		for i := range result.Versions {
			result.Versions[i].SourceFiles = append([]string(nil), result.Versions[i].SourceFiles...)
		}
		state.Result = &result
	}
	return state
}

func mergeUploadChunks(state *UploadState, session *UploadSession) error {
	if state.Chunks == nil {
		state.Chunks = make(map[string]string)
	}
	for key, digest := range session.Chunks {
		if old, exists := state.Chunks[key]; exists && old != digest {
			return fmt.Errorf("conflicting stored chunk %s", key)
		}
		state.Chunks[key] = digest
	}
	state.SavedBytes = 0
	for key, digest := range state.Chunks {
		var file, chunk int
		if _, err := fmt.Sscanf(key, "%d-%d", &file, &chunk); err != nil ||
			key != UploadChunkKey(file, chunk) || !ValidUploadDigest(digest) {
			return fmt.Errorf("invalid chunk metadata %q", key)
		}
		size, ok := ExpectedUploadChunk(&UploadSession{Files: state.Files}, file, chunk)
		if !ok {
			return fmt.Errorf("invalid chunk metadata %q", key)
		}
		state.SavedBytes += size
	}
	return nil
}

// WithState makes the storage keep session state in shared storage so several
// server processes can use one upload directory. holder identifies this process.
func (u *UploadStorage) WithState(state UploadStateStore, holder string) *UploadStorage {
	u.state, u.holder = state, holder
	return u
}

func (u *UploadStorage) saveState(s *UploadSession) error {
	if u.state == nil {
		return nil
	}
	return u.state.Update(u.owner, s.ID, func(st *UploadState) error {
		if err := mergeUploadChunks(st, s); err != nil {
			return err
		}
		st.State, st.Error, st.VersionID, st.ExpiresAt = s.State, s.Error, s.VersionID, s.ExpiresAt
		st.Result = cloneUploadState(UploadState{Result: s.Result}).Result
		if s.State != "processing" {
			st.ImportHolder, st.ImportHeartbeatAt = "", time.Time{}
		}
		return nil
	})
}

// touch persists chunk metadata and expiry after a chunk arrives.
func (u *UploadStorage) touch(s *UploadSession) error {
	if u.state == nil {
		return u.Save(s)
	}
	return u.state.Update(u.owner, s.ID, func(st *UploadState) error {
		if err := mergeUploadChunks(st, s); err != nil {
			return err
		}
		st.ExpiresAt = s.ExpiresAt
		return nil
	})
}

// ClaimImport reports whether this process may run the import for a session.
// Without shared state there is only one process, so the claim always succeeds.
func (u *UploadStorage) ClaimImport(id string) (bool, error) {
	if u.state == nil {
		return true, nil
	}
	err := u.state.Update(u.owner, id, func(st *UploadState) error {
		now := time.Now()
		if st.claimedByOther(u.holder, now) {
			return errUploadClaimed
		}
		st.ImportHolder, st.ImportHeartbeatAt = u.holder, now
		return nil
	})
	if errors.Is(err, errUploadClaimed) {
		return false, nil
	}
	return err == nil, err
}

// HeartbeatImport renews this process's claim; it fails once another process took over.
func (u *UploadStorage) HeartbeatImport(id string) error {
	if u.state == nil {
		return nil
	}
	return u.state.Update(u.owner, id, func(st *UploadState) error {
		if st.ImportHolder != u.holder {
			return errUploadClaimed
		}
		st.ImportHeartbeatAt = time.Now()
		return nil
	})
}

// ImportClaimedElsewhere reports whether another live process is importing the session.
func (u *UploadStorage) ImportClaimedElsewhere(id string) (bool, error) {
	if u.state == nil {
		return false, nil
	}
	st, err := u.state.Get(u.owner, id)
	if err != nil {
		return false, err
	}
	return st.claimedByOther(u.holder, time.Now()), nil
}

// Remove deletes a session. The shared state goes first so the session stops
// existing for every process before its files disappear.
func (u *UploadStorage) Remove(id string) error {
	if !ValidUploadDigest(id) {
		return errors.New("invalid upload id")
	}
	if u.state != nil {
		if err := u.state.Delete(u.owner, id); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.RemoveAll(u.Dir(id)); err != nil {
		return err
	}
	u.Forget(id)
	return nil
}

// removeStatesWithoutDirectory drops sessions whose files are gone, which only
// happens when a process stopped between deleting state and files.
func (u *UploadStorage) removeStatesWithoutDirectory() error {
	if u.state == nil {
		return nil
	}
	states, err := u.state.List(u.owner)
	if err != nil {
		return err
	}
	for _, st := range states {
		if _, err := os.Stat(u.Dir(st.ID)); errors.Is(err, os.ErrNotExist) {
			if err := u.state.Delete(u.owner, st.ID); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}
