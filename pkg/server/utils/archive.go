package utils

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultMaxExtractBytes caps cumulative uncompressed bytes across an extraction tree.
	DefaultMaxExtractBytes int64 = 20 << 30 // 20 GiB
	// DefaultMaxExtractFiles caps total extracted entries across an extraction tree.
	DefaultMaxExtractFiles = 200_000
)

// ExtractBudget tracks cumulative extracted bytes and file count across one or
// more nested archive extractions to guard against zip/tar bombs.
type ExtractBudget struct {
	MaxBytes  int64
	MaxFiles  int
	UsedBytes int64
	UsedFiles int
}

// NewDefaultExtractBudget returns an ExtractBudget configured with the default limits.
func NewDefaultExtractBudget() *ExtractBudget {
	return &ExtractBudget{
		MaxBytes: DefaultMaxExtractBytes,
		MaxFiles: DefaultMaxExtractFiles,
	}
}

// RecordEntry increments the extracted entry counter and returns an error if the limit is exceeded.
func (b *ExtractBudget) RecordEntry() error {
	if b == nil || b.MaxFiles <= 0 {
		return nil
	}
	b.UsedFiles++
	if b.UsedFiles > b.MaxFiles {
		return fmt.Errorf("archive extraction exceeded maximum entry count (%d)", b.MaxFiles)
	}
	return nil
}

// Copy copies from src to dst while enforcing the remaining byte budget.
func (b *ExtractBudget) Copy(dst io.Writer, src io.Reader) (int64, error) {
	if b == nil || b.MaxBytes <= 0 {
		return io.Copy(dst, src)
	}
	remaining := b.MaxBytes - b.UsedBytes
	if remaining < 0 {
		return 0, fmt.Errorf("archive extraction exceeded maximum size (%d bytes)", b.MaxBytes)
	}
	// Read up to remaining+1 bytes so we detect any overflow without consuming unbounded data.
	n, err := io.Copy(dst, io.LimitReader(src, remaining+1))
	b.UsedBytes += n
	if b.UsedBytes > b.MaxBytes {
		return n, fmt.Errorf("archive extraction exceeded maximum size (%d bytes)", b.MaxBytes)
	}
	return n, err
}

// SafeJoinUnder resolves entry beneath root and rejects path traversal or absolute paths.
func SafeJoinUnder(root, entry string) (string, error) {
	cleaned := filepath.Clean(entry)
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "..") {
		return "", fmt.Errorf("illegal archive entry path: %s", entry)
	}
	target := filepath.Join(root, cleaned)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive entry escapes destination: %s", entry)
	}
	return target, nil
}

// Unzip extracts a zip archive into dest using the default extraction budget.
func Unzip(src, dest string) error {
	return UnzipWithBudget(src, dest, NewDefaultExtractBudget())
}

// UnzipWithBudget extracts a zip archive into dest while enforcing budget limits
// and skipping symlinks and macOS AppleDouble metadata entries.
func UnzipWithBudget(src, dest string, budget *ExtractBudget) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if strings.Contains(f.Name, "__MACOSX") || strings.HasPrefix(filepath.Base(f.Name), "._") {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := budget.RecordEntry(); err != nil {
			return err
		}

		fpath, err := SafeJoinUnder(dest, f.Name)
		if err != nil {
			return err
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(fpath, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
			return err
		}

		outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		_, copyErr := budget.Copy(outFile, rc)
		closeErr := outFile.Close()
		rc.Close()

		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
