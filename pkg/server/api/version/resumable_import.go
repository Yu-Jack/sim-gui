package version

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func (h *Handler) startUploadJob(s *uploadSession) error {
	unlockImport, acquired, err := h.TryLockUploadImport(context.Background(), s.ID)
	if err != nil {
		return fmt.Errorf("coordinate upload import %s: %w", s.ID, err)
	}
	if !acquired {
		return nil
	}
	claimed, err := h.uploadStorage.ClaimImport(s.ID)
	if err != nil {
		unlockImport()
		return fmt.Errorf("claim upload import %s: %w", s.ID, err)
	}
	if !claimed {
		unlockImport()
		return nil
	}
	if h.uploadJobs == nil {
		h.uploadJobs = make(map[string]bool)
	}
	h.uploadJobs[s.ID] = true
	stopHeartbeat := h.keepImportClaim(s.ID)
	go func() {
		defer unlockImport()
		defer stopHeartbeat()
		var versionID string
		var result *service.ImportBundlesResult
		var err error
		if s.Mode == "mcp" {
			result, err = h.ImportResumableBatch(s)
		} else {
			versionID, err = h.ImportResumableUpload(s)
		}
		var unlock func()
		for {
			var lockErr error
			unlock, lockErr = h.lockUploads(context.Background())
			if lockErr == nil {
				break
			}
			log.Printf("coordinate completed upload %s: %v", s.ID, lockErr)
			time.Sleep(5 * time.Second)
		}
		defer unlock()
		defer delete(h.uploadJobs, s.ID)
		current, loadErr := h.uploadStorage.Load(s.ID)
		if loadErr != nil {
			log.Printf("load completed upload %s: %v", s.ID, loadErr)
			return
		}
		if err != nil {
			current.State = "failed"
			current.Error = err.Error()
		} else {
			current.State = "complete"
			current.VersionID = versionID
			current.Result = result
			current.Error = ""
		}

		current.ExpiresAt = time.Now().UTC().Add(uploadLifetime)
		if err := h.uploadStorage.Save(current); err != nil {
			log.Printf("save completed upload %s: %v", s.ID, err)
		} else if current.State == "complete" {
			if cleanupErr := h.uploadStorage.RemoveCompletedData(current); cleanupErr != nil {
				log.Printf("remove completed upload data %s: %v", s.ID, cleanupErr)
			}
		}
	}()
	return nil
}

// keepImportClaim renews the import claim until the returned function is called.
func (h *Handler) keepImportClaim(id string) func() {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(service.UploadHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := h.uploadStorage.HeartbeatImport(id); err != nil {
					log.Printf("renew upload import claim %s: %v", id, err)
				}
			}
		}
	}()
	return func() { close(done) }
}

func (h *Handler) recoverUploadJob(s *uploadSession) error {
	if h.UploadStates != nil {
		return nil
	}
	if s.State != "processing" || h.uploadJobs[s.ID] {
		return nil
	}
	if other, err := h.uploadStorage.ImportClaimedElsewhere(s.ID); err != nil {
		return err
	} else if other {
		return nil
	}
	if s.Mode == "mcp" {
		unlockImport, acquired, err := h.TryLockUploadImport(context.Background(), s.ID)
		if err != nil {
			return err
		}
		if !acquired {
			return nil
		}
		defer unlockImport()
		s.State = "failed"
		s.Error = "Server restarted during batch import; versions may have been imported. Check the workspace before retrying."
		if err := h.uploadStorage.Save(s); err != nil {
			return fmt.Errorf("save interrupted batch status: %w", err)
		}
	} else {
		return h.startUploadJob(s)
	}
	return nil
}

// ReconcileUpload handles a persisted import intent for the CRD backend.
func (h *Handler) ReconcileUpload(id string) error {
	unlock, err := h.lockUploads(context.Background())
	if err != nil {
		return err
	}
	defer unlock()
	if h.UploadStates == nil {
		return fmt.Errorf("upload state store is not configured")
	}
	if h.uploadJobs[id] {
		return nil
	}
	s, err := h.uploadStorage.LoadMetadata(id)
	if err != nil {
		return err
	}
	if s.State != "processing" {
		return nil
	}
	st, err := h.UploadStates.Get(h.UserKey, id)
	if err != nil {
		return err
	}
	if st.ImportHolder != "" && st.ImportHolder != h.UploadHolder {
		if time.Since(st.ImportHeartbeatAt) < service.UploadClaimTTL {
			return nil
		}
		unlockImport, acquired, err := h.TryLockUploadImport(context.Background(), id)
		if err != nil {
			return err
		}
		if !acquired {
			return nil
		}
		defer unlockImport()
		return h.UploadStates.Update(h.UserKey, id, func(current *service.UploadState) error {
			if current.State == "processing" && current.ImportHolder == st.ImportHolder &&
				time.Since(current.ImportHeartbeatAt) >= service.UploadClaimTTL {
				current.State = "failed"
				current.Error = "Server stopped during import; check the workspace before uploading again."
				current.ExpiresAt = time.Now().UTC().Add(uploadLifetime)
				current.ImportHolder = ""
				current.ImportHeartbeatAt = time.Time{}
			}
			return nil
		})
	}
	s, err = h.uploadStorage.Load(id)
	if err != nil {
		return err
	}
	return h.startUploadJob(s)
}
