package service

import (
	"fmt"
	"regexp"
	"time"
)

const (
	UploadChunkSize     = 16 << 20
	UploadMaxFiles      = 256
	UploadMaxBatchFiles = 4096
	UploadMaxChunks     = 4096
	UploadMaxSessions   = 4
	UploadMaxBytes      = int64(4 << 30)
	UploadQuota         = int64(8 << 30)
	UploadLifetime      = 24 * time.Hour
)

var uploadDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type UploadFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Group  int    `json:"group,omitempty"`
	Mtime  string `json:"mtime,omitempty"`
}

type UploadImportOptions struct {
	AutoStart bool `json:"autoStart"`
	WaitReady bool `json:"waitReady"`
}

type UploadSession struct {
	ID         string               `json:"id"`
	Owner      string               `json:"owner"`
	Workspace  string               `json:"workspace"`
	Files      []UploadFile         `json:"files"`
	Chunks     map[string]string    `json:"chunks"`
	State      string               `json:"state"`
	Error      string               `json:"error,omitempty"`
	VersionID  string               `json:"versionID,omitempty"`
	ExpiresAt  time.Time            `json:"expiresAt"`
	SavedBytes int64                `json:"savedBytes"`
	TotalBytes int64                `json:"totalBytes"`
	ChunkSize  int64                `json:"chunkSize"`
	Mode       string               `json:"mode,omitempty"`
	Import     *UploadImportOptions `json:"import,omitempty"`
	Result     *ImportBundlesResult `json:"result,omitempty"`
}

func ValidUploadDigest(value string) bool { return uploadDigestPattern.MatchString(value) }

func UploadChunkKey(file, chunk int) string { return fmt.Sprintf("%d-%d", file, chunk) }

func ExpectedUploadChunk(s *UploadSession, file, chunk int) (int64, bool) {
	if file < 0 || file >= len(s.Files) || chunk < 0 || chunk >= UploadMaxChunks {
		return 0, false
	}
	size := s.Files[file].Size
	offset := int64(chunk) * UploadChunkSize
	if offset >= size || offset < 0 {
		return 0, false
	}
	if size-offset < UploadChunkSize {
		return size - offset, true
	}
	return UploadChunkSize, true
}
