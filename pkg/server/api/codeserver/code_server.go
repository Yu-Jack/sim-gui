package codeserver

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/code-server", h.handleStartCodeServer)
}

const maxExtractDepth = 5

func safeJoinUnder(root, entry string) (string, error) {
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

func safeExtractZip(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if strings.Contains(f.Name, "__MACOSX") || strings.HasPrefix(filepath.Base(f.Name), "._") {
			continue
		}
		// Skip symlinks and special device files
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		target, err := safeJoinUnder(destDir, f.Name)
		if err != nil {
			return err
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func safeExtractTarStream(r io.Reader, destDir string) error {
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
		target, err := safeJoinUnder(destDir, hdr.Name)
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
		_, copyErr := io.Copy(out, tr)
		out.Close()
		if copyErr != nil {
			return copyErr
		}
	}
}

func safeExtractArchive(archivePath, destDir string) error {
	name := filepath.Base(archivePath)
	switch {
	case strings.HasSuffix(name, ".zip"):
		return safeExtractZip(archivePath, destDir)
	case strings.HasSuffix(name, ".tar"):
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		return safeExtractTarStream(f, destDir)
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
		return safeExtractTarStream(gz, destDir)
	case strings.HasSuffix(name, ".tar.xz") || strings.HasSuffix(name, ".txz"):
		// Decompress xz to stdout and parse tar safely in Go so symlinks & ZipSlip are blocked
		cmd := exec.Command("xz", "-dc", archivePath)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		extractErr := safeExtractTarStream(stdout, destDir)
		waitErr := cmd.Wait()
		if extractErr != nil {
			return extractErr
		}
		return waitErr
	default:
		return nil
	}
}

func recursiveExtract(root string) error {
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
			if err := safeExtractArchive(archive, dir); err != nil {
				return fmt.Errorf("failed to extract %s: %w", archive, err)
			}
			if err := os.Remove(archive); err != nil {
				return fmt.Errorf("failed to remove %s: %w", archive, err)
			}
		}
	}
	return nil
}

func (h *Handler) handleStartCodeServer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	// Validate workspace and version exist in store before touching the filesystem
	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Find bundle file
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)
	entries, err := os.ReadDir(versionPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var bundlePath string
	for _, entry := range entries {
		if !entry.IsDir() && entry.Name() != "extracted" {
			bundlePath = filepath.Join(versionPath, entry.Name())
			break
		}
	}

	if bundlePath == "" {
		http.Error(w, "Bundle file not found", http.StatusNotFound)
		return
	}

	instanceName := "sim-cli-code-server"

	url, _, err := h.Docker.RunCodeServer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Check if directory already exists in container
	targetDir := fmt.Sprintf("/home/coder/project/%s-%s", name, versionID)
	if _, _, err := h.Docker.ExecContainer(instanceName, []string{"test", "-d", targetDir}, nil); err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"url": url,
		})
		return
	}

	// Prepare temp directory for extraction
	tempRoot, err := os.MkdirTemp("", "sim-cli-extract")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tempRoot)

	extractDirName := fmt.Sprintf("%s-%s", name, versionID)
	extractDirPath := filepath.Join(tempRoot, extractDirName)
	if err := os.Mkdir(extractDirPath, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Copy bundle to temp dir
	srcFile, err := os.Open(bundlePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer srcFile.Close()

	destBundlePath := filepath.Join(extractDirPath, filepath.Base(bundlePath))
	destFile, err := os.Create(destBundlePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// We close explicitly later, but defer just in case
	defer destFile.Close()

	if _, err := io.Copy(destFile, srcFile); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	destFile.Close()

	// Recursive extract
	if err := recursiveExtract(extractDirPath); err != nil {
		http.Error(w, fmt.Sprintf("Extraction failed: %v", err), http.StatusInternalServerError)
		return
	}

	// Fix permissions on host before copying
	// We use chmod -R 755 to ensure directories are accessible and files are readable
	cmdChmod := exec.Command("chmod", "-R", "755", tempRoot)
	if output, err := cmdChmod.CombinedOutput(); err != nil {
		http.Error(w, fmt.Sprintf("Failed to chmod extracted files: %v, output: %s", err, string(output)), http.StatusInternalServerError)
		return
	}

	// Ensure parent directory exists in container
	_, _, err = h.Docker.ExecContainer(instanceName, []string{"mkdir", "-p", "/home/coder/project"}, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create directory: %v", err), http.StatusInternalServerError)
		return
	}

	// Copy extracted directory to container
	cmdCp := exec.Command("docker", "cp", extractDirPath, fmt.Sprintf("%s:/home/coder/project/", instanceName))
	if output, err := cmdCp.CombinedOutput(); err != nil {
		http.Error(w, fmt.Sprintf("Failed to copy files via docker cp: %v, output: %s", err, string(output)), http.StatusInternalServerError)
		return
	}

	// Fix permissions
	_, _, err = h.Docker.ExecContainer(instanceName, []string{"sudo", "chown", "coder:coder", "-R", "/home/coder/project"}, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fix permissions: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"url": url,
	})
}
