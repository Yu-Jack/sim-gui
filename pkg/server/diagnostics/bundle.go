package diagnostics

import (
	"archive/zip"
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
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
	if extractedRoot == "" && version.BundlePath != "" {
		extractedRoot = findExtractedBundleRoot(filepath.Join(filepath.Dir(version.BundlePath), "extracted"))
	}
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

		ctx.CollectedNamespaces = readCollectedNamespacesFromDir(filepath.Join(extractedRoot, "yamls", "namespaced"))

		totalErrs, actionable := readBundleErrorLog(filepath.Join(extractedRoot, "bundleGenerationError.log"))
		ctx.BundleErrorCount = totalErrs
		ctx.ActionableErrorLogs = actionable
	}

	// Fallback: peek metadata.yaml and yamls/namespaced/* directly from the zip archive if not yet extracted
	if (ctx.Metadata == nil || len(ctx.CollectedNamespaces) == 0) && version.BundlePath != "" {
		meta, collectedNS := peekZipBundleInfo(version.BundlePath)
		if ctx.Metadata == nil && meta != nil {
			ctx.Metadata = meta
		}
		if len(ctx.CollectedNamespaces) == 0 && len(collectedNS) > 0 {
			ctx.CollectedNamespaces = collectedNS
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

func readCollectedNamespacesFromDir(namespacedDir string) []string {
	entries, err := os.ReadDir(namespacedDir)
	if err != nil {
		return nil
	}
	var namespaces []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			namespaces = append(namespaces, entry.Name())
		}
	}
	sort.Strings(namespaces)
	return namespaces
}

func peekZipBundleInfo(zipPath string) (*BundleMetadata, []string) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, nil
	}
	defer r.Close()

	var meta *BundleMetadata
	nsSet := map[string]struct{}{}

	for _, f := range r.File {
		if strings.Contains(f.Name, "__MACOSX") {
			continue
		}

		// Record collected namespaces from yamls/namespaced/<ns>/...
		if idx := strings.Index(f.Name, "yamls/namespaced/"); idx != -1 {
			rest := f.Name[idx+len("yamls/namespaced/"):]
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) > 0 && parts[0] != "" && !strings.HasPrefix(parts[0], ".") {
				nsSet[parts[0]] = struct{}{}
			}
		}

		if meta == nil && !f.FileInfo().IsDir() && filepath.Base(f.Name) == "metadata.yaml" {
			rc, err := f.Open()
			if err == nil {
				data, readErr := io.ReadAll(rc)
				rc.Close()
				if readErr == nil {
					var parsed BundleMetadata
					if yaml.Unmarshal(data, &parsed) == nil {
						meta = &parsed
					}
				}
			}
		}
	}

	var namespaces []string
	for ns := range nsSet {
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)
	return meta, namespaces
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
