package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrUploadChunkMismatch = errors.New("chunk size or checksum mismatch")
	ErrUploadChunkConflict = errors.New("chunk conflicts with saved data")
)

type UploadChunkReadError struct {
	Err error
}

func (e *UploadChunkReadError) Error() string { return e.Err.Error() }
func (e *UploadChunkReadError) Unwrap() error { return e.Err }

// SaveChunk is called under the upload coordinator's lock.
func (u *UploadStorage) SaveChunk(s *UploadSession, file, chunk int, size int64, digest string, body io.Reader) error {
	f, err := os.CreateTemp(u.Dir(s.ID), ".chunk-")
	if err != nil {
		return err
	}
	tempPath := f.Name()
	defer os.Remove(tempPath)
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(f, hash), body)
	var syncErr error
	if copyErr == nil {
		syncErr = f.Sync()
	}
	closeErr := f.Close()
	if copyErr != nil {
		var pathErr *os.PathError
		if errors.As(copyErr, &pathErr) {
			return copyErr
		}
		return &UploadChunkReadError{Err: copyErr}
	}
	if syncErr != nil {
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n != size || hex.EncodeToString(hash.Sum(nil)) != digest {
		return ErrUploadChunkMismatch
	}
	key := UploadChunkKey(file, chunk)
	if old, ok := s.Chunks[key]; ok {
		if old != digest {
			return ErrUploadChunkConflict
		}
		s.ExpiresAt = time.Now().UTC().Add(UploadLifetime)
		return u.touch(s)
	}
	path := filepath.Join(u.Dir(s.ID), fmt.Sprintf("chunk-%d-%d-%s", file, chunk, digest))
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	if err := SyncUploadDir(u.Dir(s.ID)); err != nil {
		return err
	}
	s.Chunks[key] = digest
	s.SavedBytes += size
	s.ExpiresAt = time.Now().UTC().Add(UploadLifetime)
	if err := u.touch(s); err != nil {
		return fmt.Errorf("save upload metadata: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	u.markVerified(s.ID, key, digest, info)
	return nil
}
