package service

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"gopkg.in/yaml.v3"
)

// ImportBundlesRequest specifies local support bundle / kubeconfig paths to import into a workspace.
type ImportBundlesRequest struct {
	Paths           []string `json:"paths"`
	Workspace       string   `json:"workspace,omitempty"`
	AutoStart       *bool    `json:"autoStart,omitempty"` // default true
	WaitReady       bool     `json:"waitReady,omitempty"` // default false
	RequireExisting bool     `json:"-"`
}

// ImportedVersionResult describes one version created during ImportBundles.
type ImportedVersionResult struct {
	VersionID       string   `json:"versionID"`
	Type            string   `json:"type"`
	BundleName      string   `json:"bundleName"`
	SourceFiles     []string `json:"sourceFiles"`
	Timestamp       string   `json:"timestamp,omitempty"`
	TimestampSource string   `json:"timestampSource,omitempty"`
	Started         bool     `json:"started"`
	Ready           bool     `json:"ready"`
	StartError      string   `json:"startError,omitempty"`
	WaitError       string   `json:"waitError,omitempty"`
}

// ImportBundlesResult summarizes the outcome of ImportBundles.
type ImportBundlesResult struct {
	Workspace        string                  `json:"workspace"`
	CreatedWorkspace bool                    `json:"createdWorkspace"`
	Versions         []ImportedVersionResult `json:"versions"`
}

type importBundleGroup struct {
	key             string
	displayName     string
	isKubeconfig    bool
	files           []string
	timestamp       time.Time
	timestampSource string
}

func partialImportError(err error, count int) error {
	if count > 0 {
		return fmt.Errorf("%w; earlier versions were imported; check the workspace before retrying", err)
	}
	return err
}

var (
	// Matches trailing split-part suffixes on zip archives such as:
	//   foo.zip.001, foo.zip.aa, foo.zip.partaa, foo.zip-partaa, foo.zip_partaa
	// as well as split parts without an explicit .zip extension:
	//   foo-partaa, foo_partaa, foo.partaa, foo-part01
	splitZipSuffixRe = regexp.MustCompile(`(?i)^(.+\.zip)[._-](?:part[a-z0-9]+|[0-9]{2,4}|[a-z]{2})$`)
	splitPartNoZipRe = regexp.MustCompile(`(?i)^(.+?)[._-]part[a-z0-9]+$`)

	// Matches Harvester support bundle names:
	//   supportbundle_<uuid>_<timestamp>[_<suffix>]
	harvesterBundleNameRe = regexp.MustCompile(`(?i)^supportbundle_([0-9a-f]{8})-[0-9a-f-]{27}_(\d{4}-\d{2}-\d{2}T\d{2}[-:]\d{2}[-:]\d{2}Z?)(?:_(.+))?$`)

	filenameTimestampPatterns = []struct {
		re     *regexp.Regexp
		layout string
		norm   func(string) string
	}{
		{
			re:     regexp.MustCompile(`(\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}Z)`),
			layout: "2006-01-02T15-04-05Z",
		},
		{
			re:     regexp.MustCompile(`(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)`),
			layout: time.RFC3339,
		},
		{
			re:     regexp.MustCompile(`(\d{4}-\d{2}-\d{2}[T_]\d{2}-\d{2}-\d{2})`),
			layout: "2006-01-02T15-04-05",
			norm:   func(s string) string { return strings.Replace(s, "_", "T", 1) },
		},
		{
			re:     regexp.MustCompile(`(\d{4}-\d{2}-\d{2}-\d{2}-\d{2}-\d{2})`),
			layout: "2006-01-02-15-04-05",
		},
		{
			re:     regexp.MustCompile(`(\d{8}T\d{6}Z)`),
			layout: "20060102T150405Z",
		},
	}

	invalidWorkspaceCharsRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func (s *Service) validateImportPaths(paths []string) error {
	root, err := filepath.EvalSymlinks(s.DataDir)
	if err != nil {
		return fmt.Errorf("resolve user data directory: %w", err)
	}
	for _, path := range paths {
		expanded, err := expandUserPath(path)
		if err != nil {
			return fmt.Errorf("invalid import path: %w", err)
		}
		resolved, err := filepath.EvalSymlinks(expanded)
		if err != nil {
			return fmt.Errorf("resolve import path: %w", err)
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("import path must be inside the current user's data directory")
		}
	}
	return nil
}

// ImportBundles imports one or more local support bundles (including split .zip.001 / .zip.aa parts)
// or kubeconfig files into a workspace, automatically grouping split parts, sorting chronologically
// into v1/v2/v3..., deriving a workspace name when omitted, appending to existing workspaces, and
// optionally starting simulators.
func (s *Service) ImportBundles(ctx context.Context, req ImportBundlesRequest) (*ImportBundlesResult, error) {
	if len(req.Paths) == 0 {
		return nil, fmt.Errorf("at least one file or directory path is required")
	}

	if s.RestrictImportPaths {
		if err := s.validateImportPaths(req.Paths); err != nil {
			return nil, err
		}
	}
	resolvedFiles, err := ExpandImportPaths(req.Paths)
	if err != nil {
		return nil, err
	}
	if s.RestrictImportPaths {
		if err := s.validateImportPaths(resolvedFiles); err != nil {
			return nil, err
		}
	}
	if len(resolvedFiles) == 0 {
		return nil, fmt.Errorf("no supported bundle (.zip, .zip.001/.zip.aa) or kubeconfig files found in provided paths")
	}

	groups := groupImportSources(resolvedFiles)
	for i := range groups {
		ts, src := resolveGroupTimestamp(&groups[i])
		groups[i].timestamp = ts
		groups[i].timestampSource = src
	}

	// Sort chronologically oldest -> newest so v1, v2, v3 follow collection order.
	sort.SliceStable(groups, func(i, j int) bool {
		if !groups[i].timestamp.Equal(groups[j].timestamp) {
			return groups[i].timestamp.Before(groups[j].timestamp)
		}
		return groups[i].displayName < groups[j].displayName
	})

	wsName := strings.TrimSpace(req.Workspace)
	if wsName == "" {
		wsName = deriveWorkspaceName(groups)
	}
	if err := utils.ValidateWorkspaceName(wsName); err != nil {
		return nil, err
	}

	autoStart := true
	if req.AutoStart != nil {
		autoStart = *req.AutoStart
	}

	unlock, err := s.LockWorkspace(ctx, wsName)
	if err != nil {
		return nil, err
	}
	createdWorkspace := false

	ws, err := s.Store.GetWorkspace(wsName)
	if err != nil {
		if !os.IsNotExist(err) {
			unlock()
			return nil, err
		}
		if req.RequireExisting {
			unlock()
			return nil, fmt.Errorf("workspace %q does not exist: %w", wsName, err)
		}
		newWS := model.Workspace{
			Name:        wsName,
			DisplayName: wsName,
			CreatedAt:   time.Now(),
			Versions:    []model.Version{},
		}
		if err := s.Store.CreateWorkspace(newWS); err != nil {
			unlock()
			return nil, fmt.Errorf("failed to create workspace %q: %w", wsName, err)
		}
		ws = &newWS
		createdWorkspace = true
	}

	importedVersions := make([]ImportedVersionResult, 0, len(groups))

	for _, grp := range groups {
		if err := ctx.Err(); err != nil {
			unlock()
			return nil, partialImportError(err, len(importedVersions))
		}

		versionID, versionPath, err := s.CreateVersionDir(ws)
		if err != nil {
			unlock()
			return nil, partialImportError(err, len(importedVersions))
		}

		var ver *model.Version
		var importErr error
		if grp.isKubeconfig {
			ver, importErr = importKubeconfigGroup(grp, versionPath, versionID)
		} else {
			ver, importErr = importSupportBundleGroup(grp, versionPath, versionID)
		}
		if importErr != nil {
			_ = os.RemoveAll(versionPath)
			unlock()
			return nil, partialImportError(fmt.Errorf("failed to import %s as %s: %w", grp.displayName, versionID, importErr), len(importedVersions))
		}

		if err := s.Store.MutateWorkspace(wsName, func(latest *model.Workspace) error {
			latest.Versions = append(latest.Versions, *ver)
			return nil
		}); err != nil {
			_ = os.RemoveAll(versionPath)
			unlock()
			return nil, partialImportError(err, len(importedVersions))
		}
		ws.Versions = append(ws.Versions, *ver)

		tsStr := ""
		if !grp.timestamp.IsZero() {
			tsStr = grp.timestamp.UTC().Format(time.RFC3339)
		}

		importedVersions = append(importedVersions, ImportedVersionResult{
			VersionID:       ver.ID,
			Type:            string(ver.Type),
			BundleName:      ver.SupportBundleName,
			SourceFiles:     grp.files,
			Timestamp:       tsStr,
			TimestampSource: grp.timestampSource,
			Ready:           ver.Ready,
		})
	}
	unlock()

	if autoStart {
		for i := range importedVersions {
			if importedVersions[i].Type == string(model.VersionTypeRuntime) {
				importedVersions[i].Started = true
				importedVersions[i].Ready = true
				continue
			}
			if err := s.StartVersionSimulator(ctx, wsName, importedVersions[i].VersionID, req.WaitReady); err != nil {
				var waitErr *ReadinessWaitError
				if errors.As(err, &waitErr) {
					importedVersions[i].Started = true
					importedVersions[i].WaitError = err.Error()
				} else {
					importedVersions[i].StartError = err.Error()
				}
			} else {
				importedVersions[i].Started = true
				if req.WaitReady {
					importedVersions[i].Ready = true
				}
			}
		}
	}

	return &ImportBundlesResult{
		Workspace:        wsName,
		CreatedWorkspace: createdWorkspace,
		Versions:         importedVersions,
	}, nil
}

func expandUserPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if p == "~" {
			p = home
		} else {
			p = filepath.Join(home, p[2:])
		}
	}
	return filepath.Abs(p)
}

func isKubeconfigExt(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	return ext == ".kubeconfig" || ext == ".yaml" || ext == ".yml"
}

func splitBundleGroupName(filename string) (string, bool) {
	if m := splitZipSuffixRe.FindStringSubmatch(filename); len(m) == 2 {
		return m[1], true
	}
	if m := splitPartNoZipRe.FindStringSubmatch(filename); len(m) == 2 {
		base := m[1]
		if !strings.HasSuffix(strings.ToLower(base), ".zip") {
			base += ".zip"
		}
		return base, true
	}
	return filename, false
}

func isSupportedImportFile(filename string) bool {
	lower := strings.ToLower(filename)
	if strings.HasPrefix(filename, ".") || strings.HasPrefix(filename, "._") {
		return false
	}
	if strings.HasSuffix(lower, ".zip") {
		return true
	}
	if _, ok := splitBundleGroupName(filename); ok {
		return true
	}
	return isKubeconfigExt(filename)
}

// ExpandImportPaths resolves supported files from local paths and directories.
func ExpandImportPaths(paths []string) ([]string, error) {
	seen := make(map[string]struct{})
	var files []string

	addFile := func(abs string) {
		if _, ok := seen[abs]; !ok {
			seen[abs] = struct{}{}
			files = append(files, abs)
		}
	}

	for _, raw := range paths {
		abs, err := expandUserPath(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid path %q: %w", raw, err)
		}
		if abs == "" {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("cannot access %q: %w", raw, err)
		}
		if info.IsDir() {
			entries, err := os.ReadDir(abs)
			if err != nil {
				return nil, fmt.Errorf("cannot read directory %q: %w", raw, err)
			}
			for _, e := range entries {
				if e.IsDir() || !isSupportedImportFile(e.Name()) {
					continue
				}
				addFile(filepath.Join(abs, e.Name()))
			}
		} else {
			if !isSupportedImportFile(filepath.Base(abs)) {
				return nil, fmt.Errorf("unsupported file type %q (expected .zip, split .zip.001/.zip.aa, or .kubeconfig/.yaml)", raw)
			}
			addFile(abs)
		}
	}

	sort.Strings(files)
	return files, nil
}

func groupImportSources(files []string) []importBundleGroup {
	byKey := make(map[string]*importBundleGroup)
	var keys []string

	for _, f := range files {
		dir := filepath.Dir(f)
		base := filepath.Base(f)

		groupName, _ := splitBundleGroupName(base)
		key := filepath.Join(dir, groupName)
		grp, exists := byKey[key]
		if !exists {
			grp = &importBundleGroup{
				key:          key,
				displayName:  groupName,
				isKubeconfig: isKubeconfigExt(groupName),
			}
			byKey[key] = grp
			keys = append(keys, key)
		}
		grp.files = append(grp.files, f)
	}

	sort.Strings(keys)
	out := make([]importBundleGroup, 0, len(keys))
	for _, k := range keys {
		grp := byKey[k]
		sort.Strings(grp.files)
		out = append(out, *grp)
	}
	return out
}

func parseTimestampFromFilename(name string) (time.Time, bool) {
	for _, pat := range filenameTimestampPatterns {
		m := pat.re.FindStringSubmatch(name)
		if len(m) < 2 {
			continue
		}
		val := m[1]
		if pat.norm != nil {
			val = pat.norm(val)
		}
		if t, err := time.Parse(pat.layout, val); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func peekZipCreatedAt(zipPath string) (time.Time, bool) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return time.Time{}, false
	}
	defer r.Close()

	for _, f := range r.File {
		if f.FileInfo().IsDir() || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		if filepath.Base(f.Name) != "metadata.yaml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return time.Time{}, false
		}
		data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			return time.Time{}, false
		}
		var meta struct {
			BundleCreatedAt string `yaml:"bundleCreatedAt"`
		}
		if yaml.Unmarshal(data, &meta) != nil || strings.TrimSpace(meta.BundleCreatedAt) == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15-04-05Z"} {
			if t, err := time.Parse(layout, strings.TrimSpace(meta.BundleCreatedAt)); err == nil {
				return t.UTC(), true
			}
		}
		return time.Time{}, false
	}
	return time.Time{}, false
}

func resolveGroupTimestamp(grp *importBundleGroup) (time.Time, string) {
	if t, ok := parseTimestampFromFilename(grp.displayName); ok {
		return t, "filename"
	}
	if !grp.isKubeconfig && len(grp.files) == 1 && strings.HasSuffix(strings.ToLower(grp.files[0]), ".zip") {
		if t, ok := peekZipCreatedAt(grp.files[0]); ok {
			return t, "metadata.yaml"
		}
	}
	var earliest time.Time
	for _, f := range grp.files {
		if info, err := os.Stat(f); err == nil {
			mt := info.ModTime().UTC()
			if earliest.IsZero() || mt.Before(earliest) {
				earliest = mt
			}
		}
	}
	if !earliest.IsZero() {
		return earliest, "mtime"
	}
	return time.Now().UTC(), "now"
}

func stripBundleExtension(name string) string {
	lower := strings.ToLower(name)
	for _, ext := range []string{".zip", ".kubeconfig", ".yaml", ".yml"} {
		if strings.HasSuffix(lower, ext) {
			return name[:len(name)-len(ext)]
		}
	}
	return name
}

func deriveWorkspaceName(groups []importBundleGroup) string {
	var suffixes []string
	var firstUUID, firstDate string

	for _, grp := range groups {
		stem := stripBundleExtension(grp.displayName)
		if m := harvesterBundleNameRe.FindStringSubmatch(stem); len(m) == 4 {
			if firstUUID == "" {
				firstUUID = strings.ToLower(m[1])
				firstDate = strings.ReplaceAll(m[2][:10], "-", "")
			}
			if s := strings.TrimSpace(m[3]); s != "" {
				suffixes = append(suffixes, s)
			}
		}
	}

	var candidate string
	if len(suffixes) > 0 {
		candidate = commonTokenPrefix(suffixes)
		if candidate == "" {
			candidate = suffixes[0]
		}
	} else if firstUUID != "" && firstDate != "" {
		candidate = fmt.Sprintf("sb-%s-%s", firstUUID, firstDate)
	} else if len(groups) > 0 {
		candidate = stripBundleExtension(groups[0].displayName)
	}

	sanitized := sanitizeWorkspaceName(candidate)
	if sanitized != "" {
		return sanitized
	}
	return "imported-" + time.Now().UTC().Format("20060102-150405")
}

// commonTokenPrefix returns the longest underscore-delimited prefix shared by all strings.
// For example: ["example-test_harvester-v1.7.3_pre", "..._mid", "..._post"] -> "example-test_harvester-v1.7.3".
func commonTokenPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	if len(items) == 1 {
		return items[0]
	}
	common := strings.Split(items[0], "_")
	for _, item := range items[1:] {
		parts := strings.Split(item, "_")
		limit := len(common)
		if len(parts) < limit {
			limit = len(parts)
		}
		matched := 0
		for matched < limit && common[matched] == parts[matched] {
			matched++
		}
		common = common[:matched]
		if len(common) == 0 {
			return ""
		}
	}
	return strings.Join(common, "_")
}

func sanitizeWorkspaceName(raw string) string {
	s := invalidWorkspaceCharsRe.ReplaceAllString(strings.TrimSpace(raw), "-")
	for strings.Contains(s, "..") {
		s = strings.ReplaceAll(s, "..", "-")
	}
	s = strings.Trim(s, "._-")
	if len(s) > 64 {
		s = strings.TrimRight(s[:64], "._-")
	}
	if s == "" || utils.ValidateWorkspaceName(s) != nil {
		return ""
	}
	return s
}

func maxVersionNumber(ws *model.Workspace) int {
	maxVersion := 0
	for _, v := range ws.Versions {
		var vNum int
		if _, err := fmt.Sscanf(v.ID, "v%d", &vNum); err == nil && vNum > maxVersion {
			maxVersion = vNum
		}
	}
	return maxVersion
}

// CreateVersionDir allocates an unused directory while the workspace lock is held.
func (s *Service) CreateVersionDir(ws *model.Workspace) (string, string, error) {
	root := filepath.Join(s.DataDir, "workspaces", ws.Name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", "", err
	}
	for n := maxVersionNumber(ws) + 1; ; n++ {
		id := fmt.Sprintf("v%d", n)
		path := filepath.Join(root, id)
		if err := os.Mkdir(path, 0o755); err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", "", err
		}
		return id, path, nil
	}
}

func importKubeconfigGroup(grp importBundleGroup, versionPath, versionID string) (*model.Version, error) {
	if len(grp.files) != 1 {
		return nil, fmt.Errorf("expected single kubeconfig file, got %d", len(grp.files))
	}
	f, err := os.Open(grp.files[0])
	if err != nil {
		return nil, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, 10<<20))
	if err != nil {
		return nil, err
	}
	if err := utils.ValidateUploadedKubeconfig(data); err != nil {
		return nil, err
	}

	bundleName := filepath.Base(grp.files[0])
	bundlePath := filepath.Join(versionPath, bundleName)
	if err := os.WriteFile(bundlePath, data, 0o600); err != nil {
		return nil, err
	}

	return &model.Version{
		ID:                versionID,
		Name:              versionID,
		Type:              model.VersionTypeRuntime,
		CreatedAt:         time.Now(),
		KubeconfigPath:    bundlePath,
		Ready:             true,
		SupportBundleName: bundleName,
	}, nil
}

func importSupportBundleGroup(grp importBundleGroup, versionPath, versionID string) (*model.Version, error) {
	bundleName := grp.displayName
	if !strings.HasSuffix(strings.ToLower(bundleName), ".zip") {
		bundleName = "bundle.zip"
	}
	bundlePath := filepath.Join(versionPath, bundleName)

	destFile, err := os.Create(bundlePath)
	if err != nil {
		return nil, err
	}
	for _, srcPath := range grp.files {
		srcFile, err := os.Open(srcPath)
		if err != nil {
			destFile.Close()
			return nil, err
		}
		_, copyErr := io.Copy(destFile, srcFile)
		srcFile.Close()
		if copyErr != nil {
			destFile.Close()
			return nil, copyErr
		}
	}
	if err := destFile.Close(); err != nil {
		return nil, err
	}

	extractPath := filepath.Join(versionPath, "extracted")
	if err := os.MkdirAll(extractPath, 0o755); err != nil {
		return nil, err
	}
	if err := utils.Unzip(bundlePath, extractPath); err != nil {
		_ = os.RemoveAll(extractPath)
		return nil, fmt.Errorf("failed to extract: %w", err)
	}

	return &model.Version{
		ID:                versionID,
		Name:              versionID,
		Type:              model.VersionTypeSupportBundle,
		CreatedAt:         time.Now(),
		Path:              extractPath,
		SupportBundleName: bundleName,
		BundlePath:        bundlePath,
	}, nil
}
