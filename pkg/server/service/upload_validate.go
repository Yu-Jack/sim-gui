package service

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUploadFileCount = errors.New("invalid file count")
	ErrUploadMetadata  = errors.New("invalid file metadata")
	ErrUploadSize      = errors.New("upload exceeds size limit")
	ErrUploadLimits    = errors.New("upload exceeds size or chunk limit")
	ErrUploadQuota     = errors.New("upload session quota exceeded")
)

func ValidateUploadFiles(files []UploadFile) (int64, error) {
	return validateUploadFiles(files, false)
}

func ValidateBatchUploadFiles(files []UploadFile) (int64, error) {
	return validateUploadFiles(files, true)
}

func validateUploadFiles(files []UploadFile, batch bool) (int64, error) {
	maxFiles := UploadMaxFiles
	if batch {
		maxFiles = UploadMaxBatchFiles
	}
	if len(files) == 0 || len(files) > maxFiles {
		return 0, ErrUploadFileCount
	}
	var total, chunks int64
	names := make(map[string]bool)
	for _, file := range files {
		key := file.Name
		if batch {
			if file.Group < 0 || file.Group >= UploadMaxBatchFiles {
				return 0, ErrUploadMetadata
			}
			if _, err := time.Parse(time.RFC3339Nano, file.Mtime); err != nil {
				return 0, ErrUploadMetadata
			}
			key = fmt.Sprintf("%d/%s", file.Group, file.Name)
		}
		if file.Size > UploadMaxBytes {
			return 0, ErrUploadSize
		}
		if file.Name == "" || file.Name == "." || file.Name == ".." ||
			len(file.Name) > 255 || strings.ContainsAny(file.Name, "/\\\x00") ||
			file.Size < 0 || (!batch && file.Size == 0) || !ValidUploadDigest(file.SHA256) || names[key] {
			return 0, ErrUploadMetadata
		}
		names[key] = true
		total += file.Size
		chunks += (file.Size + UploadChunkSize - 1) / UploadChunkSize
	}
	maxChunks := int64(UploadMaxChunks)
	if batch {
		maxChunks = UploadMaxBatchFiles + UploadMaxBytes/UploadChunkSize
	}
	if total > UploadMaxBytes || chunks > maxChunks {
		return 0, ErrUploadLimits
	}
	return total, nil
}

func CheckUploadQuota(sessions []*UploadSession, total int64) error {
	var reserved int64
	count := 0
	for _, session := range sessions {
		if session.State != "complete" {
			count++
			reserved += session.TotalBytes
		}
	}
	if count >= UploadMaxSessions || reserved+total > UploadQuota {
		return ErrUploadQuota
	}
	return nil
}
