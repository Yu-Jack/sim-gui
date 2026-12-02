package jsonstore

import (
	"encoding/json"

	"os"
	"path/filepath"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type JSONStore struct {
	filePath string
	mu       sync.RWMutex
	data     map[string]model.Workspace
}

func NewJSONStore(path string) (*JSONStore, error) {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	s := &JSONStore{
		filePath: path,
		data:     make(map[string]model.Workspace),
	}

	// Load existing data if file exists
	if _, err := os.Stat(path); err == nil {
		if err := s.load(); err != nil {
			return nil, err
		}
	}

	return s, nil
}

func (s *JSONStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	return json.Unmarshal(file, &s.data)
}

func (s *JSONStore) saveMap(snapshot map[string]model.Workspace) error {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.filePath)
	tmpFile, err := os.CreateTemp(dir, ".data-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func cloneWorkspace(ws model.Workspace) model.Workspace {
	cloned := ws
	if ws.Versions != nil {
		cloned.Versions = make([]model.Version, len(ws.Versions))
		copy(cloned.Versions, ws.Versions)
	}
	return cloned
}

func cloneDataMap(src map[string]model.Workspace) map[string]model.Workspace {
	dst := make(map[string]model.Workspace, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func (s *JSONStore) CreateWorkspace(ws model.Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.data[ws.Name]; exists {
		return os.ErrExist
	}
	next := cloneDataMap(s.data)
	next[ws.Name] = cloneWorkspace(ws)
	if err := s.saveMap(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *JSONStore) ListWorkspaces() ([]model.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]model.Workspace, 0, len(s.data))
	for _, ws := range s.data {
		list = append(list, cloneWorkspace(ws))
	}
	return list, nil
}

func (s *JSONStore) GetWorkspace(name string) (*model.Workspace, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ws, exists := s.data[name]
	if !exists {
		return nil, os.ErrNotExist
	}
	cloned := cloneWorkspace(ws)
	return &cloned, nil
}

func (s *JSONStore) UpdateWorkspace(ws model.Workspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.data[ws.Name]; !exists {
		return os.ErrNotExist
	}
	next := cloneDataMap(s.data)
	next[ws.Name] = cloneWorkspace(ws)
	if err := s.saveMap(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *JSONStore) MutateWorkspace(name string, fn func(*model.Workspace) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ws, exists := s.data[name]
	if !exists {
		return os.ErrNotExist
	}
	candidate := cloneWorkspace(ws)
	if err := fn(&candidate); err != nil {
		return err
	}
	candidate.Name = name
	next := cloneDataMap(s.data)
	next[name] = cloneWorkspace(candidate)
	if err := s.saveMap(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *JSONStore) DeleteWorkspace(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.data[name]; !exists {
		return os.ErrNotExist
	}
	next := cloneDataMap(s.data)
	delete(next, name)
	if err := s.saveMap(next); err != nil {
		return err
	}
	s.data = next
	return nil
}
