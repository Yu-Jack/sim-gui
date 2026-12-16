package sharing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var ErrAlreadyShared = errors.New("workspace is already shared with this user")

type Grant struct {
	Owner     string    `json:"owner"`
	Workspace string    `json:"workspace"`
	Recipient string    `json:"recipient"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store records which users may read which workspaces.
type Store interface {
	// Add returns ErrAlreadyShared when the grant exists.
	Add(owner, workspace, recipient string) (Grant, error)
	Revoke(owner, workspace, recipient string) (bool, error)
	RevokeWorkspace(owner, workspace string) error
	ListForWorkspace(owner, workspace string) ([]Grant, error)
	ListForRecipient(recipient string) ([]Grant, error)
	HasAccess(owner, workspace, recipient string) (bool, error)
}

// FileStore keeps grants in one JSON file owned by a single server process.
type FileStore struct {
	path string
	mu   sync.Mutex
}

func NewStore(root string) *FileStore {
	return &FileStore{path: filepath.Join(root, "workspace-shares.json")}
}

func (s *FileStore) Add(owner, workspace, recipient string) (Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	grants, err := s.read()
	if err != nil {
		return Grant{}, err
	}
	for _, grant := range grants {
		if grant.Owner == owner && grant.Workspace == workspace && grant.Recipient == recipient {
			return Grant{}, ErrAlreadyShared
		}
	}
	grant := Grant{Owner: owner, Workspace: workspace, Recipient: recipient, CreatedAt: time.Now().UTC()}
	grants = append(grants, grant)
	if err := s.write(grants); err != nil {
		return Grant{}, err
	}
	return grant, nil
}

func (s *FileStore) Revoke(owner, workspace, recipient string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	grants, err := s.read()
	if err != nil {
		return false, err
	}
	next := make([]Grant, 0, len(grants))
	removed := false
	for _, grant := range grants {
		if grant.Owner == owner && grant.Workspace == workspace && grant.Recipient == recipient {
			removed = true
			continue
		}
		next = append(next, grant)
	}
	if removed {
		if err := s.write(next); err != nil {
			return false, err
		}
	}
	return removed, nil
}

func (s *FileStore) RevokeWorkspace(owner, workspace string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	grants, err := s.read()
	if err != nil {
		return err
	}
	next := make([]Grant, 0, len(grants))
	removed := false
	for _, grant := range grants {
		if grant.Owner == owner && grant.Workspace == workspace {
			removed = true
			continue
		}
		next = append(next, grant)
	}
	if removed {
		return s.write(next)
	}
	return nil
}

func (s *FileStore) ListForWorkspace(owner, workspace string) ([]Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	grants, err := s.read()
	if err != nil {
		return nil, err
	}
	result := make([]Grant, 0)
	for _, grant := range grants {
		if grant.Owner == owner && grant.Workspace == workspace {
			result = append(result, grant)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result, nil
}

func (s *FileStore) ListForRecipient(recipient string) ([]Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	grants, err := s.read()
	if err != nil {
		return nil, err
	}
	result := make([]Grant, 0)
	for _, grant := range grants {
		if grant.Recipient == recipient {
			result = append(result, grant)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result, nil
}

func (s *FileStore) HasAccess(owner, workspace, recipient string) (bool, error) {
	grants, err := s.ListForWorkspace(owner, workspace)
	if err != nil {
		return false, err
	}
	for _, grant := range grants {
		if grant.Recipient == recipient {
			return true, nil
		}
	}
	return false, nil
}

func (s *FileStore) read() ([]Grant, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Grant{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read workspace shares: %w", err)
	}
	var grants []Grant
	if err := json.Unmarshal(data, &grants); err != nil {
		return nil, fmt.Errorf("decode workspace shares: %w", err)
	}
	if grants == nil {
		return []Grant{}, nil
	}
	return grants, nil
}

func (s *FileStore) write(grants []Grant) error {
	data, err := json.MarshalIndent(grants, "", "  ")
	if err != nil {
		return fmt.Errorf("encode workspace shares: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create workspace share directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".workspace-shares-*.tmp")
	if err != nil {
		return fmt.Errorf("create workspace share file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("secure workspace share file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write workspace shares: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync workspace shares: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close workspace shares: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("persist workspace shares: %w", err)
	}
	cleanup = false
	return nil
}
