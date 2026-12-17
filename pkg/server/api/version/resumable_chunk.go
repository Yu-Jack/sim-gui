package version

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func (h *Handler) putUploadChunk(w http.ResponseWriter, r *http.Request) {
	if _, err := h.Store.GetWorkspace(r.PathValue("name")); err != nil {
		uploadError(w, err)
		return
	}
	metadata, err := h.uploadStorage.LoadMetadata(r.PathValue("uploadID"))
	if err != nil {
		uploadError(w, err)
		return
	}
	if metadata.Workspace != r.PathValue("name") {
		uploadError(w, os.ErrNotExist)
		return
	}
	select {
	case h.uploadSlots <- struct{}{}:
		defer func() { <-h.uploadSlots }()
	default:
		http.Error(w, "another chunk is being received", http.StatusTooManyRequests)
		return
	}
	unlock, locked := h.lockUploadsRequest(w, r)
	if !locked {
		return
	}
	defer unlock()
	s, err := h.authorizedUpload(r)
	if err != nil {
		uploadError(w, err)
		return
	}
	if s.State != "uploading" {
		http.Error(w, "upload is not accepting chunks", http.StatusConflict)
		return
	}
	file, e1 := strconv.Atoi(r.PathValue("file"))
	chunk, e2 := strconv.Atoi(r.PathValue("chunk"))
	size, ok := service.ExpectedUploadChunk(s, file, chunk)
	digest := r.Header.Get("X-Chunk-SHA256")
	if e1 != nil || e2 != nil || !ok || !service.ValidUploadDigest(digest) {
		http.Error(w, "invalid chunk metadata", http.StatusBadRequest)
		return
	}
	if r.ContentLength >= 0 && r.ContentLength != size {
		http.Error(w, "invalid chunk size", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, size)
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Minute)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		uploadError(w, err)
		return
	}
	defer func() {
		if err := http.NewResponseController(w).SetReadDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			log.Printf("reset upload read deadline: %v", err)
		}
	}()
	if err := h.uploadStorage.SaveChunk(s, file, chunk, size, digest, r.Body); err != nil {
		var tooLarge *http.MaxBytesError
		var readErr *service.UploadChunkReadError
		switch {
		case errors.As(err, &tooLarge):
			http.Error(w, "chunk exceeds expected size", http.StatusRequestEntityTooLarge)
		case errors.Is(err, service.ErrUploadChunkMismatch):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, service.ErrUploadChunkConflict):
			http.Error(w, err.Error(), http.StatusConflict)
		case errors.As(err, &readErr):
			log.Printf("read upload chunk: %v", err)
			http.Error(w, "failed to read upload chunk", http.StatusBadRequest)
		default:
			uploadError(w, err)
		}
		return
	}
	writeUploadJSON(w, http.StatusOK, s)
}
