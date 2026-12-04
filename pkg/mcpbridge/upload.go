package mcpbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func upload(ctx context.Context, client *http.Client, base *url.URL, in service.ImportBundlesRequest) (*service.ImportBundlesResult, error) {
	paths, err := service.ExpandImportPaths(in.Paths)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no supported files found in local paths")
	}
	in.Paths = nil
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	endpoint := *base
	endpoint.Path += "/api/workspaces/import/upload"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), reader)
	if err != nil {
		reader.Close()
		writer.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	done := make(chan error, 1)
	go func() {
		err := writeUpload(form, paths, in)
		if err == nil {
			err = form.Close()
		}
		writer.CloseWithError(err)
		done <- err
	}()
	resp, err := client.Do(req)
	if err != nil {
		reader.CloseWithError(err)
		<-done
		return nil, fmt.Errorf("upload bundles: %w; the server may have imported some versions, check the workspace before retrying", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		reader.Close()
		<-done
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if readErr != nil {
			return nil, fmt.Errorf("upload failed (%s), read response: %w", resp.Status, readErr)
		}
		return nil, fmt.Errorf("upload failed (%s): %s", resp.Status, strings.TrimSpace(string(body)))
	}
	if err := <-done; err != nil {
		return nil, fmt.Errorf("send bundle files: %w", err)
	}
	var result service.ImportBundlesResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode import result: %w; check the workspace before retrying", err)
	}
	return &result, nil
}

func writeUpload(form *multipart.Writer, paths []string, in service.ImportBundlesRequest) error {
	options, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if err := form.WriteField("options", string(options)); err != nil {
		return err
	}
	groups := make(map[string]int)
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("open %q: %w", path, err)
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return fmt.Errorf("stat %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			f.Close()
			return fmt.Errorf("%q is not a regular file", path)
		}
		parent := filepath.Dir(path)
		group, ok := groups[parent]
		if !ok {
			group = len(groups)
			groups[parent] = group
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filepath.Base(path)}))
		header.Set("Content-Type", "application/octet-stream")
		header.Set("X-Import-Group", strconv.Itoa(group))
		header.Set("X-Import-Mtime", info.ModTime().UTC().Format(time.RFC3339Nano))
		part, err := form.CreatePart(header)
		if err == nil {
			_, err = io.Copy(part, f)
		}
		closeErr := f.Close()
		if err != nil {
			return fmt.Errorf("send %q: %w", path, err)
		}
		if closeErr != nil {
			return fmt.Errorf("close %q: %w", path, closeErr)
		}
	}
	return nil
}
