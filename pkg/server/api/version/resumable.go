package version

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

const uploadLifetime = service.UploadLifetime

type resumableFile = service.UploadFile
type uploadSession = service.UploadSession

func (h *Handler) registerUploadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces/{name}/uploads", h.listUploads)
	mux.HandleFunc("POST /api/workspaces/{name}/uploads", h.createUpload)
	mux.HandleFunc("GET /api/workspaces/{name}/uploads/{uploadID}", h.getUpload)
	mux.HandleFunc("PUT /api/workspaces/{name}/uploads/{uploadID}/files/{file}/chunks/{chunk}", h.putUploadChunk)
	mux.HandleFunc("POST /api/workspaces/{name}/uploads/{uploadID}/complete", h.completeUpload)
	mux.HandleFunc("DELETE /api/workspaces/{name}/uploads/{uploadID}", h.deleteUpload)
}

func (h *Handler) authorizedUpload(r *http.Request) (*uploadSession, error) {
	if _, err := h.Store.GetWorkspace(r.PathValue("name")); err != nil {
		return nil, err
	}
	s, err := h.uploadStorage.Load(r.PathValue("uploadID"))
	if err != nil {
		return nil, err
	}
	if s.Workspace != r.PathValue("name") {
		return nil, os.ErrNotExist
	}
	if time.Now().After(s.ExpiresAt) && !h.uploadJobs[s.ID] {
		return nil, os.ErrNotExist
	}
	return s, nil
}

func writeUploadJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write upload response: %v", err)
	}
}

func uploadError(w http.ResponseWriter, err error) {
	if errors.Is(err, os.ErrNotExist) {
		http.Error(w, "upload or workspace not found", http.StatusNotFound)
		return
	}
	log.Printf("resumable upload: %v", err)
	http.Error(w, "upload storage error", http.StatusInternalServerError)
}
