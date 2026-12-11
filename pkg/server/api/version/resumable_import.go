package version

import (
	"fmt"
	"log"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func (h *Handler) startUploadJob(s *uploadSession) {
	if h.uploadJobs == nil {
		h.uploadJobs = make(map[string]bool)
	}
	h.uploadJobs[s.ID] = true
	go func() {
		var versionID string
		var result *service.ImportBundlesResult
		var err error
		if s.Mode == "mcp" {
			result, err = h.ImportResumableBatch(s)
		} else {
			versionID, err = h.ImportResumableUpload(s)
		}
		h.uploadMu.Lock()
		defer h.uploadMu.Unlock()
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
}

func (h *Handler) recoverUploadJob(s *uploadSession) error {
	if s.State != "processing" || h.uploadJobs[s.ID] {
		return nil
	}
	if s.Mode == "mcp" {
		s.State = "failed"
		s.Error = "Server restarted during batch import; versions may have been imported. Check the workspace before retrying."
		if err := h.uploadStorage.Save(s); err != nil {
			return fmt.Errorf("save interrupted batch status: %w", err)
		}
	} else {
		h.startUploadJob(s)
	}
	return nil
}
