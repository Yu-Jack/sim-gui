package service

import (
	"errors"
	"strings"
)

var (
	ErrUploadFileCount = errors.New("invalid file count")
	ErrUploadMetadata  = errors.New("invalid file metadata")
	ErrUploadSize      = errors.New("upload exceeds size limit")
	ErrUploadLimits    = errors.New("upload exceeds size or chunk limit")
	ErrUploadQuota     = errors.New("upload session quota exceeded")
)

func ValidateUploadFiles(files []UploadFile) (int64, error) {
	if len(files) == 0 || len(files) > UploadMaxFiles {
		return 0, ErrUploadFileCount
	}
	var total, chunks int64
	names := make(map[string]bool)
	for _, file := range files {
		if file.Size > UploadMaxBytes {
			return 0, ErrUploadSize
		}
		if file.Name == "" || file.Name == "." || file.Name == ".." ||
			len(file.Name) > 255 || strings.ContainsAny(file.Name, "/\\\x00") ||
			file.Size <= 0 || !ValidUploadDigest(file.SHA256) || names[file.Name] {
			return 0, ErrUploadMetadata
		}
		names[file.Name] = true
		total += file.Size
		chunks += (file.Size + UploadChunkSize - 1) / UploadChunkSize
	}
	if total > UploadMaxBytes || chunks > UploadMaxChunks {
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
