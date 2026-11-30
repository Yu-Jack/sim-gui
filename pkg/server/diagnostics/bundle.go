package diagnostics

import (
	"archive/zip"
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"gopkg.in/yaml.v3"
)

const maxActionableBundleErrors = 20

// InspectBundleContext inspects support bundle metadata and extracted directory structure
// without requiring full extraction. For runtime versions, it returns minimal runtime context.
func InspectBundleContext(version model.Version) *BundleContext {
	vType := string(version.Type)
	if vType == "" {
		vType = string(model.VersionTypeSupportBundle)
	}

	ctx := &BundleContext{
		VersionType: vType,
	}

	if version.Type == model.VersionTypeRuntime {
		return ctx
	}

	extractedRoot := findExtractedBundleRoot(version.Path)
	if extractedRoot != "" {
		ctx.ExtractedDir = extractedRoot
		ctx.HasExtractedFiles = true

		if info, err := os.Stat(filepath.Join(extractedRoot, "nodes")); err == nil && info.IsDir() {
			ctx.HasNodeLogs = true
		}
		if info, err := os.Stat(filepath.Join(extractedRoot, "logs")); err == nil && info.IsDir() {
			ctx.HasPodLogs = true
		}

		if meta, err := readMetadataFile(filepath.Join(extractedRoot, "metadata.yaml")); err == nil {
			ctx.Metadata = meta
		}

		totalErrs, actionable := readBundleErrorLog(filepath.Join(extractedRoot, "bundleGenerationError.log"))
		ctx.BundleErrorCount = totalErrs
		ctx.ActionableErrorLogs = actionable
	}

	// Fallback: peek metadata.yaml directly from the zip archive if not yet extracted
	if ctx.Metadata == nil && version.BundlePath != "" {
		if meta, err := readMetadataFromZip(version.BundlePath); err == nil {
			ctx.Metadata = meta
		}
	}

	return ctx
}

func findExtractedBundleRoot(basePath string) string {
	if basePath == "" {
		return ""
	}

	info, err := os.Stat(basePath)
	if err != nil || !info.IsDir() {
		return ""
	}

	if isBundleRoot(basePath) {
		return basePath
	}

	// Support bundles typically extract into a single supportbundle_* subdirectory
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return ""
	}

	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "__MACOSX" {
			continue
		}
		candidate := filepath.Join(basePath, entry.Name())
		if isBundleRoot(candidate) {
			return candidate
		}
	}

	return ""
}

func isBundleRoot(dir string) bool {
	markers := []string{"metadata.yaml", "yamls", "logs", "nodes"}
	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}

func readMetadataFile(path string) (*BundleMetadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var meta BundleMetadata
	if err := yaml.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func readMetadataFromZip(zipPath string) (*BundleMetadata, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if base != "metadata.yaml" || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(rc)
		rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		var meta BundleMetadata
		if err := yaml.Unmarshal(data, &meta); err != nil {
			return nil, err
		}
		return &meta, nil
	}

	return nil, os.ErrNotExist
}

func readBundleErrorLog(path string) (int, []string) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil
	}
	defer f.Close()

	total := 0
	var actionable []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		total++
		if isRoutineBundleGenerationNoise(line) {
			continue
		}
		if len(actionable) < maxActionableBundleErrors {
			actionable = append(actionable, line)
		}
	}
	return total, actionable
}

// isRoutineBundleGenerationNoise filters expected K8s API list denials that occur in every Harvester support bundle.
func isRoutineBundleGenerationNoise(line string) bool {
	return strings.Contains(line, "the server does not allow this method on the requested resource") ||
		strings.Contains(line, "the server could not find the requested resource")
}
