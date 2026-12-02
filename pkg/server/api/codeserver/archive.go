package codeserver

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func safeExtractTarStream(r io.Reader, destDir string, budget *utils.ExtractBudget) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.Contains(hdr.Name, "__MACOSX") || strings.HasPrefix(filepath.Base(hdr.Name), "._") {
			continue
		}
		// Reject symlinks, hardlinks, device nodes, and FIFOs
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeDir {
			continue
		}
		if err := budget.RecordEntry(); err != nil {
			return err
		}
		target, err := utils.SafeJoinUnder(destDir, hdr.Name)
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		_, copyErr := budget.Copy(out, tr)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
}

func safeExtractArchive(archivePath, destDir string, budget *utils.ExtractBudget) error {
	name := filepath.Base(archivePath)
	switch {
	case strings.HasSuffix(name, ".zip"):
		return utils.UnzipWithBudget(archivePath, destDir, budget)
	case strings.HasSuffix(name, ".tar"):
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		return safeExtractTarStream(f, destDir, budget)
	case strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz"):
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		return safeExtractTarStream(gz, destDir, budget)
	case strings.HasSuffix(name, ".tar.xz") || strings.HasSuffix(name, ".txz"):
		// Decompress xz to stdout and parse tar safely in Go so symlinks & ZipSlip are blocked.
		cmd := exec.Command("xz", "-dc", archivePath)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		extractErr := safeExtractTarStream(stdout, destDir, budget)
		if extractErr != nil {
			// Close the pipe and terminate xz before Wait() so a full pipe buffer cannot deadlock.
			_ = stdout.Close()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			_ = cmd.Wait()
			return extractErr
		}
		return cmd.Wait()
	default:
		return nil
	}
}

func recursiveExtract(root string) error {
	return recursiveExtractWithBudget(root, utils.NewDefaultExtractBudget())
}

func recursiveExtractWithBudget(root string, budget *utils.ExtractBudget) error {
	for depth := 0; depth < maxExtractDepth; depth++ {
		var archives []string
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				if info.Name() == "__MACOSX" {
					return filepath.SkipDir
				}
				return nil
			}
			// Never follow symlinks
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}

			name := info.Name()
			if strings.HasPrefix(name, "._") {
				return nil
			}

			if strings.HasSuffix(name, ".zip") ||
				strings.HasSuffix(name, ".tar.gz") ||
				strings.HasSuffix(name, ".tgz") ||
				strings.HasSuffix(name, ".tar.xz") ||
				strings.HasSuffix(name, ".txz") ||
				strings.HasSuffix(name, ".tar") {
				archives = append(archives, path)
			}
			return nil
		})
		if err != nil {
			return err
		}

		if len(archives) == 0 {
			break
		}

		for _, archive := range archives {
			dir := filepath.Dir(archive)
			if err := safeExtractArchive(archive, dir, budget); err != nil {
				return fmt.Errorf("failed to extract %s: %w", archive, err)
			}
			if err := os.Remove(archive); err != nil {
				return fmt.Errorf("failed to remove %s: %w", archive, err)
			}
		}
	}
	return nil
}
