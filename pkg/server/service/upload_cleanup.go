package service

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CleanUploads is called under the upload coordinator's lock.
func (svc *Service) CleanUploads(storage *UploadStorage, active map[string]bool) ([]*UploadSession, error) {
	if err := os.MkdirAll(storage.Root(), 0700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(storage.Root())
	if err != nil {
		return nil, err
	}
	var sessions []*UploadSession
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), ".new-") {
			if err := os.RemoveAll(filepath.Join(storage.Root(), entry.Name())); err != nil {
				return nil, err
			}
			continue
		}
		if !entry.IsDir() || !ValidUploadDigest(entry.Name()) {
			continue
		}
		s, err := storage.Load(entry.Name())
		if err != nil && storage.state != nil && errors.Is(err, os.ErrNotExist) {
			// No registered session: a create that failed halfway, or a delete on another process.
			if info, infoErr := entry.Info(); infoErr == nil && time.Since(info.ModTime()) > staleTempAge {
				if err := os.RemoveAll(filepath.Join(storage.Root(), entry.Name())); err != nil {
					return nil, err
				}
			}
			continue
		}
		if err != nil {
			log.Printf("verify upload %s: %v", entry.Name(), err)
			s, err = storage.LoadMetadata(entry.Name())
			if err != nil {
				return nil, fmt.Errorf("load upload %s: %w", entry.Name(), err)
			}
			if s.State != "processing" {
				s.State = "failed"
				s.Error = "Saved upload data is damaged. Cancel this session and select the files again."
			}
		}
		// Processing sessions may be actively imported by another Pod.
		// Their reconciler must finish or mark them failed before cleanup.
		if time.Now().After(s.ExpiresAt) && !active[s.ID] && s.State != "processing" {
			if err := svc.RemoveUploadOrphans(s); err != nil {
				return nil, err
			}
			if err := storage.Remove(s.ID); err != nil {
				return nil, err
			}
			continue
		}
		if s.State == "complete" && !active[s.ID] {
			if err := storage.RemoveCompletedData(s); err != nil {
				return nil, err
			}
			storage.Forget(s.ID)
		}
		sessions = append(sessions, s)
	}
	if err := storage.removeStatesWithoutDirectory(); err != nil {
		return nil, err
	}
	return sessions, nil
}
