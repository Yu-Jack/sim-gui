package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

const (
	maxImportUploadBytes = 4 << 30
	maxImportFiles       = 4096
	maxImportOptions     = 16 << 10
)

// handleImportUpload streams client-side files to private temporary storage,
// then reuses the same grouping and import logic as the server-path import.
func (h *Handler) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength > maxImportUploadBytes {
		http.Error(w, "upload exceeds 4 GiB limit", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, "expected multipart upload: "+err.Error(), http.StatusBadRequest)
		return
	}
	dir, err := os.MkdirTemp(h.DataDir, ".import-upload-")
	if err != nil {
		http.Error(w, "create upload staging directory: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintf(os.Stderr, "remove import staging directory: %v\n", err)
		}
	}()

	fail := func(err error) {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "upload exceeds 4 GiB limit", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}
	part, err := reader.NextPart()
	if err != nil {
		fail(fmt.Errorf("read import options: %w", err))
		return
	}
	if part.FormName() != "options" || part.FileName() != "" {
		fail(fmt.Errorf("first part must contain import options"))
		return
	}
	options, err := io.ReadAll(io.LimitReader(part, maxImportOptions+1))
	if err != nil {
		fail(err)
		return
	}
	if len(options) > maxImportOptions {
		fail(fmt.Errorf("import options exceed size limit"))
		return
	}
	var req service.ImportBundlesRequest
	if err := json.Unmarshal(options, &req); err != nil || len(req.Paths) != 0 {
		fail(fmt.Errorf("invalid import options"))
		return
	}
	for {
		part, err = reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			fail(err)
			return
		}
		if len(req.Paths) >= maxImportFiles {
			fail(fmt.Errorf("too many upload files (maximum %d)", maxImportFiles))
			return
		}
		name := part.FileName()
		group, groupErr := strconv.Atoi(part.Header.Get("X-Import-Group"))
		mtime, timeErr := time.Parse(time.RFC3339Nano, part.Header.Get("X-Import-Mtime"))
		if part.FormName() != "file" || name == "" || name == "." || name == ".." ||
			strings.ContainsAny(name, `/\`) || groupErr != nil || group < 0 || group >= maxImportFiles || timeErr != nil {
			fail(fmt.Errorf("invalid uploaded file metadata"))
			return
		}
		groupDir := filepath.Join(dir, fmt.Sprintf("%04d", group))
		if err := os.MkdirAll(groupDir, 0o700); err != nil {
			fail(err)
			return
		}
		path := filepath.Join(groupDir, name)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			fail(fmt.Errorf("create uploaded file %q: %w", name, err))
			return
		}
		_, copyErr := io.Copy(f, part)
		closeErr := f.Close()
		if copyErr != nil {
			fail(fmt.Errorf("upload %q: %w", name, copyErr))
			return
		}
		if closeErr != nil {
			fail(fmt.Errorf("save %q: %w", name, closeErr))
			return
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			fail(fmt.Errorf("set timestamp on %q: %w", name, err))
			return
		}
		req.Paths = append(req.Paths, path)
	}
	result, err := h.ImportBundles(r.Context(), req)
	if err != nil {
		fail(fmt.Errorf("%w; earlier versions may already have been imported; check the workspace before retrying", err))
		return
	}
	for i := range result.Versions {
		for j, path := range result.Versions[i].SourceFiles {
			result.Versions[i].SourceFiles[j] = filepath.Base(path)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if result.CreatedWorkspace {
		w.WriteHeader(http.StatusCreated)
	}
	if err := json.NewEncoder(w).Encode(result); err != nil {
		fmt.Fprintf(os.Stderr, "write upload import result: %v\n", err)
	}
}
