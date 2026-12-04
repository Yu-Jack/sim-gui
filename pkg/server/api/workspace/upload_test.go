package workspace

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func TestImportUploadRejectsInvalidInputAndCleansStaging(t *testing.T) {
	tests := []struct {
		name    string
		options string
		files   int
		group   string
	}{
		{name: "options too large", options: strings.Repeat("x", maxImportOptions+1)},
		{name: "server paths forbidden", options: `{"paths":["/etc/example.zip"]}`},
		{name: "invalid group", options: `{}`, files: 1, group: "../outside"},
		{name: "duplicate filename", options: `{}`, files: 2, group: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			if err := form.WriteField("options", tt.options); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < tt.files; i++ {
				headers := textproto.MIMEHeader{}
				headers.Set("Content-Disposition", `form-data; name="file"; filename="example.zip"`)
				headers.Set("X-Import-Group", tt.group)
				headers.Set("X-Import-Mtime", "2026-01-10T08:00:00Z")
				part, err := form.CreatePart(headers)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fmt.Fprint(part, "data"); err != nil {
					t.Fatal(err)
				}
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/workspaces/import/upload", &body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			rec := httptest.NewRecorder()
			NewHandler(&service.Service{DataDir: dir}).handleImportUpload(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("staging files remain: %v, %v", entries, err)
			}
		})
	}
}

func TestImportUploadRejectsMalformedMultipart(t *testing.T) {
	dir := t.TempDir()
	req := httptest.NewRequest(http.MethodPost, "/api/workspaces/import/upload", strings.NewReader("not multipart"))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=example")
	rec := httptest.NewRecorder()
	NewHandler(&service.Service{DataDir: dir}).handleImportUpload(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	if files, _ := filepath.Glob(filepath.Join(dir, ".import-upload-*")); len(files) != 0 {
		t.Fatalf("staging files remain: %v", files)
	}
}

func TestImportUploadContentLengthLimit(t *testing.T) {
	for _, tc := range []struct {
		length int64
		status int
	}{
		{maxImportUploadBytes, http.StatusBadRequest},
		{maxImportUploadBytes + 1, http.StatusRequestEntityTooLarge},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/workspaces/import/upload", strings.NewReader(""))
		req.ContentLength = tc.length
		req.Header.Set("Content-Type", "multipart/form-data; boundary=example")
		rec := httptest.NewRecorder()
		NewHandler(&service.Service{DataDir: t.TempDir()}).handleImportUpload(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("length %d: status = %d, want %d", tc.length, rec.Code, tc.status)
		}
	}
}
