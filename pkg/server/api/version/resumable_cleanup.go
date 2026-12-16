package version

// CleanupUploads expires inactive sessions and restarts interrupted imports.
func (h *Handler) CleanupUploads() error {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	sessions, err := h.CleanUploads(h.uploadStorage, h.uploadJobs)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if h.UploadStates == nil && s.State == "processing" && !h.uploadJobs[s.ID] {
			if err := h.startUploadJob(s); err != nil {
				return err
			}
		}
	}
	return nil
}
