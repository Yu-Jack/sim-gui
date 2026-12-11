package version

import (
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func (h *Handler) listUploads(w http.ResponseWriter, r *http.Request) {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	if _, err := h.Store.GetWorkspace(r.PathValue("name")); err != nil {
		uploadError(w, err)
		return
	}
	sessions, err := h.CleanUploads(h.uploadStorage, h.uploadJobs)
	if err != nil {
		uploadError(w, err)
		return
	}
	result := make([]*uploadSession, 0)
	for _, s := range sessions {
		if s.Workspace != r.PathValue("name") {
			continue
		}
		if s.State == "processing" && !h.uploadJobs[s.ID] {
			h.startUploadJob(s)
		}
		if s.State != "complete" {
			result = append(result, s)
		}
	}
	writeUploadJSON(w, http.StatusOK, result)
}

func (h *Handler) createUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	if _, err := h.Store.GetWorkspace(r.PathValue("name")); err != nil {
		uploadError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)
	var req struct {
		Files []resumableFile `json:"files"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid upload manifest", http.StatusBadRequest)
		return
	}
	total, err := service.ValidateUploadFiles(req.Files)
	if err != nil {
		status := http.StatusBadRequest
		if err == service.ErrUploadSize || err == service.ErrUploadLimits {
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, err.Error(), status)
		return
	}
	sessions, err := h.CleanUploads(h.uploadStorage, h.uploadJobs)
	if err != nil {
		uploadError(w, err)
		return
	}
	if err := service.CheckUploadQuota(sessions, total); err != nil {
		http.Error(w, err.Error(), http.StatusTooManyRequests)
		return
	}
	s, err := h.uploadStorage.Create(r.PathValue("name"), req.Files, total)
	if err != nil {
		uploadError(w, err)
		return
	}
	writeUploadJSON(w, http.StatusCreated, s)
}

func (h *Handler) getUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	s, err := h.authorizedUpload(r)
	if err != nil {
		uploadError(w, err)
		return
	}
	if s.State == "processing" && !h.uploadJobs[s.ID] {
		h.startUploadJob(s)
	}
	writeUploadJSON(w, http.StatusOK, s)
}

func (h *Handler) deleteUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	if _, err := h.Store.GetWorkspace(r.PathValue("name")); err != nil {
		uploadError(w, err)
		return
	}
	s, err := h.uploadStorage.LoadMetadata(r.PathValue("uploadID"))
	if err != nil {
		uploadError(w, err)
		return
	}
	if s.Workspace != r.PathValue("name") {
		uploadError(w, os.ErrNotExist)
		return
	}
	if h.uploadJobs[s.ID] || s.State == "complete" {
		http.Error(w, "upload is processing or complete", http.StatusConflict)
		return
	}
	if err := h.RemoveUploadOrphans(s); err != nil {
		uploadError(w, err)
		return
	}
	if err := os.RemoveAll(h.uploadStorage.Dir(s.ID)); err != nil {
		uploadError(w, err)
		return
	}
	h.uploadStorage.Forget(s.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) completeUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadMu.Lock()
	defer h.uploadMu.Unlock()
	s, err := h.authorizedUpload(r)
	if err != nil {
		uploadError(w, err)
		return
	}
	if s.State == "complete" {
		writeUploadJSON(w, http.StatusOK, s)
		return
	}
	if s.SavedBytes != s.TotalBytes {
		http.Error(w, "upload is incomplete", http.StatusConflict)
		return
	}
	if s.State != "processing" {
		s.State = "processing"
		s.Error = ""
		s.ExpiresAt = time.Now().UTC().Add(uploadLifetime)
		if err := h.uploadStorage.Save(s); err != nil {
			uploadError(w, err)
			return
		}
	}
	if !h.uploadJobs[s.ID] {
		h.startUploadJob(s)
	}
	writeUploadJSON(w, http.StatusAccepted, s)
}
