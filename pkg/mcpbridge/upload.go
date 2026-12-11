package mcpbridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

const (
	uploadAttempts       = 8
	uploadRequestTimeout = 5 * time.Minute
)

type uploadHTTPError struct {
	status int
	body   string
}

func (e *uploadHTTPError) Error() string {
	return fmt.Sprintf("upload request failed (HTTP %d): %s", e.status, e.body)
}

func retryableUploadError(err error) bool {
	var httpErr *uploadHTTPError
	if errors.As(err, &httpErr) {
		return httpErr.status == http.StatusTooManyRequests || httpErr.status == http.StatusRequestTimeout || httpErr.status >= 500
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func uploadWait(ctx context.Context, attempt int) error {
	delay := time.Duration(1<<min(attempt, 5)) * 100 * time.Millisecond
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func uploadRequest(ctx context.Context, client *http.Client, method, endpoint string, body io.Reader, length int64, digest string, result any) error {
	requestCtx, cancel := context.WithTimeout(ctx, uploadRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, method, endpoint, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.ContentLength = length
	}
	if digest != "" {
		req.Header.Set("X-Chunk-SHA256", digest)
	} else if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if readErr != nil {
			return fmt.Errorf("read upload error response: %w", readErr)
		}
		return &uploadHTTPError{status: resp.StatusCode, body: strings.TrimSpace(string(data))}
	}
	if result != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(result); err != nil {
			return fmt.Errorf("decode upload response: %w", err)
		}
	}
	return nil
}

func uploadGet(ctx context.Context, client *http.Client, endpoint string, result any) error {
	var err error
	for attempt := 0; attempt < uploadAttempts; attempt++ {
		err = uploadRequest(ctx, client, http.MethodGet, endpoint, nil, 0, "", result)
		if err == nil || !retryableUploadError(err) || ctx.Err() != nil {
			return err
		}
		if err = uploadWait(ctx, attempt); err != nil {
			return err
		}
	}
	return fmt.Errorf("upload status retries exhausted: %w", err)
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func uploadManifest(ctx context.Context, paths []string) ([]service.UploadFile, error) {
	groups := make(map[string]int)
	files := make([]service.UploadFile, 0, len(paths))
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open %q: %w", path, err)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("stat %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			f.Close()
			return nil, fmt.Errorf("%q is not a regular file", path)
		}
		hash := sha256.New()
		n, readErr := io.Copy(hash, contextReader{ctx, f})
		closeErr := f.Close()
		if readErr != nil {
			return nil, fmt.Errorf("hash %q: %w", path, readErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("close %q: %w", path, closeErr)
		}
		if n != info.Size() {
			return nil, fmt.Errorf("file %q changed while hashing", path)
		}
		parent := filepath.Dir(path)
		group, ok := groups[parent]
		if !ok {
			group = len(groups)
			groups[parent] = group
		}
		files = append(files, service.UploadFile{
			Name: filepath.Base(path), Size: info.Size(), SHA256: hex.EncodeToString(hash.Sum(nil)),
			Group: group, Mtime: info.ModTime().UTC().Format(time.RFC3339Nano),
		})
	}
	if _, err := service.ValidateBatchUploadFiles(files); err != nil {
		return nil, err
	}
	return files, nil
}

func matchingUpload(s *service.UploadSession, workspace string, files []service.UploadFile, options service.UploadImportOptions) bool {
	return s.Workspace == workspace && s.Mode == "mcp" && s.Import != nil &&
		(s.State == "uploading" || s.State == "processing" || s.State == "failed") &&
		reflect.DeepEqual(s.Files, files) && *s.Import == options
}

func upload(ctx context.Context, client *http.Client, base *url.URL, in service.ImportBundlesRequest) (*service.ImportBundlesResult, error) {
	workspace := strings.TrimSpace(in.Workspace)
	if workspace == "" {
		return nil, fmt.Errorf("workspace is required")
	}
	if err := utils.ValidateWorkspaceName(workspace); err != nil {
		return nil, err
	}
	endpoint := *base
	endpoint.Path += "/api/workspaces/" + workspace + "/uploads"
	collectionURL := endpoint.String()
	listURL := collectionURL + "?mode=mcp"
	var sessions []*service.UploadSession
	if err := uploadGet(ctx, client, listURL, &sessions); err != nil {
		return nil, fmt.Errorf("validate workspace and list uploads: %w", err)
	}
	paths, err := service.ExpandImportPaths(in.Paths)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no supported files found in local paths")
	}
	files, err := uploadManifest(ctx, paths)
	if err != nil {
		return nil, err
	}
	options := service.UploadImportOptions{AutoStart: true, WaitReady: in.WaitReady}
	if in.AutoStart != nil {
		options.AutoStart = *in.AutoStart
	}
	manifest, err := json.Marshal(struct {
		Files  []service.UploadFile        `json:"files"`
		Mode   string                      `json:"mode"`
		Import service.UploadImportOptions `json:"import"`
	}{files, "mcp", options})
	if err != nil {
		return nil, err
	}
	if err := uploadGet(ctx, client, listURL, &sessions); err != nil {
		return nil, fmt.Errorf("refresh upload sessions: %w", err)
	}
	var session *service.UploadSession
	for attempt := 0; attempt < uploadAttempts; attempt++ {
		for _, candidate := range sessions {
			if matchingUpload(candidate, workspace, files, options) {
				session = candidate
				break
			}
		}
		if session != nil {
			break
		}
		var created service.UploadSession
		err = uploadRequest(ctx, client, http.MethodPost, collectionURL, bytes.NewReader(manifest), int64(len(manifest)), "", &created)
		if err == nil {
			session = &created
			break
		}
		if !retryableUploadError(err) || ctx.Err() != nil {
			return nil, fmt.Errorf("create upload session: %w", err)
		}
		if err := uploadWait(ctx, attempt); err != nil {
			return nil, err
		}
		if err := uploadGet(ctx, client, listURL, &sessions); err != nil {
			return nil, err
		}
	}
	if session == nil {
		return nil, fmt.Errorf("create upload session retries exhausted: %w", err)
	}
	if !matchingUpload(session, workspace, files, options) || session.ID == "" ||
		session.ChunkSize <= 0 || session.ChunkSize > service.UploadMaxBytes {
		return nil, fmt.Errorf("server returned invalid upload session")
	}
	sessionURL := collectionURL + "/" + url.PathEscape(session.ID)
	if session.State == "failed" {
		return nil, fmt.Errorf("batch import failed (session %s): %s; check the workspace before deleting the failed session and retrying", session.ID, session.Error)
	}
	for i, path := range paths {
		if session.State != "uploading" {
			break
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open %q: %w", path, err)
		}
		err = uploadFile(ctx, client, sessionURL, session, f, i)
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	for attempt := 0; session.State == "uploading" && attempt < uploadAttempts; attempt++ {
		err = uploadRequest(ctx, client, http.MethodPost, sessionURL+"/complete", nil, 0, "", session)
		if err == nil {
			break
		}
		if !retryableUploadError(err) || ctx.Err() != nil {
			return nil, fmt.Errorf("complete upload: %w", err)
		}
		if err := uploadWait(ctx, attempt); err != nil {
			return nil, err
		}
		if err := uploadGet(ctx, client, sessionURL, session); err != nil {
			return nil, err
		}
	}
	if session.State == "uploading" {
		return nil, fmt.Errorf("complete upload retries exhausted: %w", err)
	}
	for session.State == "processing" {
		if err := uploadWait(ctx, 3); err != nil {
			return nil, err
		}
		if err := uploadGet(ctx, client, sessionURL, session); err != nil {
			return nil, err
		}
	}
	if session.State == "failed" {
		return nil, fmt.Errorf("batch import failed (session %s): %s; check the workspace before deleting the failed session and retrying", session.ID, session.Error)
	}
	if session.State != "complete" || session.Result == nil {
		return nil, fmt.Errorf("batch import %s: %s", session.State, session.Error)
	}
	return session.Result, nil
}

func uploadFile(ctx context.Context, client *http.Client, sessionURL string, session *service.UploadSession, f *os.File, index int) error {
	for offset, chunk := int64(0), 0; offset < session.Files[index].Size; chunk++ {
		size := min(session.ChunkSize, session.Files[index].Size-offset)
		key := service.UploadChunkKey(index, chunk)
		if _, ok := session.Chunks[key]; ok {
			offset += size
			continue
		}
		hash := sha256.New()
		n, err := io.Copy(hash, contextReader{ctx, io.NewSectionReader(f, offset, size)})
		if err != nil {
			return fmt.Errorf("hash chunk %s: %w", key, err)
		}
		if n != size {
			return fmt.Errorf("file changed while reading chunk %s", key)
		}
		digest := hex.EncodeToString(hash.Sum(nil))
		chunkURL := fmt.Sprintf("%s/files/%d/chunks/%d", sessionURL, index, chunk)
		err = nil
		for attempt := 0; attempt < uploadAttempts; attempt++ {
			err = uploadRequest(ctx, client, http.MethodPut, chunkURL, io.NewSectionReader(f, offset, size), size, digest, session)
			if err == nil {
				break
			}
			if !retryableUploadError(err) || ctx.Err() != nil {
				return fmt.Errorf("upload chunk %s: %w", key, err)
			}
			if err := uploadWait(ctx, attempt); err != nil {
				return err
			}
			if err := uploadGet(ctx, client, sessionURL, session); err != nil {
				return err
			}
			if saved, ok := session.Chunks[key]; ok {
				if saved != digest {
					return fmt.Errorf("saved chunk %s checksum mismatch", key)
				}
				err = nil
				break
			}
		}
		if err != nil {
			return fmt.Errorf("upload chunk %s retries exhausted: %w", key, err)
		}
		offset += size
	}
	return nil
}
