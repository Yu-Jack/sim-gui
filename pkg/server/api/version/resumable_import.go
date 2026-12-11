package version

import (
	"log"
	"time"
)

func (h *Handler) startUploadJob(s *uploadSession) {
	if h.uploadJobs == nil {
		h.uploadJobs = make(map[string]bool)
	}
	h.uploadJobs[s.ID] = true
	go func() {
		versionID, err := h.ImportResumableUpload(s)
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
