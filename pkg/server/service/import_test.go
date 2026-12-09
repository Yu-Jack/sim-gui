package service

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"

	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

func TestRestrictedImportRejectsOtherUsersAndSymlinks(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	for _, dir := range []string{first, second} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(second, "example.zip")
	if err := os.WriteFile(file, []byte("example"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(first, "link.zip")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	svc := &Service{DataDir: first, RestrictImportPaths: true}
	for _, path := range []string{file, link, first} {
		_, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{Paths: []string{path}})
		if err == nil {
			t.Fatalf("accepted out-of-scope import %q", path)
		}
	}
}

func writeMiniBundleZip(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip %s: %v", zipPath, err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
}

func TestDeriveWorkspaceName(t *testing.T) {
	tests := []struct {
		name   string
		files  []string
		expect string
	}{
		{
			name: "common suffix across pre/mid/post",
			files: []string{
				"supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T08-00-00Z_example-test_harvester-v1.7.3_pre.zip",
				"supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T11-00-00Z_example-test_harvester-v1.7.3_mid.zip",
				"supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T12-30-00Z_example-test_harvester-v1.7.3_post.zip",
			},
			expect: "example-test_harvester-v1.7.3",
		},
		{
			name: "standard harvester bundle without suffix",
			files: []string{
				"supportbundle_aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee_2026-01-05T03-00-00Z.zip",
			},
			expect: "sb-aaaaaaaa-20260105",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			groups := make([]importBundleGroup, len(tc.files))
			for i, f := range tc.files {
				groups[i] = importBundleGroup{displayName: f}
			}
			got := deriveWorkspaceName(groups)
			if got != tc.expect {
				t.Fatalf("deriveWorkspaceName() = %q, want %q", got, tc.expect)
			}
		})
	}
}

func TestImportBundles_SortsChronologicallyAndGroupsSplitParts(t *testing.T) {
	srcDir := t.TempDir()
	dataDir := t.TempDir()

	// Create 3 bundles out of order, where the middle one is split into .zip.001 + .zip.002
	postPath := filepath.Join(srcDir, "supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T12-30-00Z_example-test_harvester-v1.7.3_post.zip")
	prePath := filepath.Join(srcDir, "supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T08-00-00Z_example-test_harvester-v1.7.3_pre.zip")
	midFullPath := filepath.Join(srcDir, "tmp_mid.zip")

	writeMiniBundleZip(t, postPath, map[string]string{"metadata.yaml": "bundleName: post\n"})
	writeMiniBundleZip(t, prePath, map[string]string{"metadata.yaml": "bundleName: pre\n"})
	writeMiniBundleZip(t, midFullPath, map[string]string{"metadata.yaml": "bundleName: mid\n"})

	midRaw, err := os.ReadFile(midFullPath)
	if err != nil {
		t.Fatalf("read mid zip: %v", err)
	}
	_ = os.Remove(midFullPath)
	splitAt := len(midRaw) / 2
	midBase := filepath.Join(srcDir, "supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T11-00-00Z_example-test_harvester-v1.7.3_mid.zip")
	if err := os.WriteFile(midBase+".001", midRaw[:splitAt], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(midBase+".002", midRaw[splitAt:], 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := jsonstore.NewJSONStore(filepath.Join(dataDir, "data.json"))
	if err != nil {
		t.Fatalf("NewJSONStore: %v", err)
	}
	svc := &Service{Store: st, DataDir: dataDir}

	noStart := false
	res, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{
		Paths:     []string{postPath, midBase + ".002", prePath, midBase + ".001"},
		AutoStart: &noStart,
	})
	if err != nil {
		t.Fatalf("ImportBundles failed: %v", err)
	}

	if res.Workspace != "example-test_harvester-v1.7.3" {
		t.Fatalf("expected auto workspace example-test_harvester-v1.7.3, got %q", res.Workspace)
	}
	if !res.CreatedWorkspace {
		t.Fatalf("expected CreatedWorkspace=true")
	}
	if len(res.Versions) != 3 {
		t.Fatalf("expected 3 versions, got %d", len(res.Versions))
	}

	// Verify chronological order: pre (v1), mid (v2, 2 split parts), post (v3)
	if res.Versions[0].VersionID != "v1" || res.Versions[0].Timestamp != "2026-01-10T08:00:00Z" {
		t.Fatalf("unexpected v1: %+v", res.Versions[0])
	}
	if res.Versions[1].VersionID != "v2" || res.Versions[1].Timestamp != "2026-01-10T11:00:00Z" || len(res.Versions[1].SourceFiles) != 2 {
		t.Fatalf("unexpected v2: %+v", res.Versions[1])
	}
	if res.Versions[2].VersionID != "v3" || res.Versions[2].Timestamp != "2026-01-10T12:30:00Z" {
		t.Fatalf("unexpected v3: %+v", res.Versions[2])
	}

	// Verify appending to existing workspace allocates v4
	extraPath := filepath.Join(srcDir, "supportbundle_11111111-2222-4333-8444-555555555555_2026-01-10T13-00-00Z_example-test_harvester-v1.7.3_after.zip")
	writeMiniBundleZip(t, extraPath, map[string]string{"metadata.yaml": "bundleName: after\n"})

	res2, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{
		Paths:     []string{extraPath},
		Workspace: res.Workspace,
		AutoStart: &noStart,
	})
	if err != nil {
		t.Fatalf("second ImportBundles failed: %v", err)
	}
	if res2.CreatedWorkspace {
		t.Fatalf("expected CreatedWorkspace=false when appending")
	}
	if len(res2.Versions) != 1 || res2.Versions[0].VersionID != "v4" {
		t.Fatalf("expected appended v4, got %+v", res2.Versions)
	}
}

func TestImportBundles_MetadataTimestampFallback(t *testing.T) {
	srcDir := t.TempDir()
	dataDir := t.TempDir()

	// Filenames without timestamps — should fall back to metadata.yaml bundleCreatedAt
	later := filepath.Join(srcDir, "a_later.zip")
	earlier := filepath.Join(srcDir, "z_earlier.zip")
	writeMiniBundleZip(t, later, map[string]string{"metadata.yaml": "bundleCreatedAt: \"2026-10-02T10:00:00Z\"\n"})
	writeMiniBundleZip(t, earlier, map[string]string{"metadata.yaml": "bundleCreatedAt: \"2026-10-01T10:00:00Z\"\n"})

	st, err := jsonstore.NewJSONStore(filepath.Join(dataDir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: st, DataDir: dataDir}
	noStart := false

	res, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{
		Paths:     []string{srcDir},
		Workspace: "meta-sort-test",
		AutoStart: &noStart,
	})
	if err != nil {
		t.Fatalf("ImportBundles failed: %v", err)
	}
	if len(res.Versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(res.Versions))
	}
	if res.Versions[0].BundleName != "z_earlier.zip" || res.Versions[0].TimestampSource != "metadata.yaml" {
		t.Fatalf("expected z_earlier.zip as v1 via metadata.yaml, got %+v", res.Versions[0])
	}
	if res.Versions[1].BundleName != "a_later.zip" {
		t.Fatalf("expected a_later.zip as v2, got %+v", res.Versions[1])
	}
}

func TestImportBundles_HyphenPartSuffixesAndDashTimestamp(t *testing.T) {
	srcDir := t.TempDir()
	dataDir := t.TempDir()

	tmpZip := filepath.Join(srcDir, "tmp.zip")
	writeMiniBundleZip(t, tmpZip, map[string]string{"metadata.yaml": "bundleName: example\n"})
	raw, err := os.ReadFile(tmpZip)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(tmpZip)

	p1 := len(raw) / 3
	p2 := (2 * len(raw)) / 3
	prefix := filepath.Join(srcDir, "harvester-supportbundle-harvester-example-test-v1.6.1-2026-01-20-16-00-00")
	if err := os.WriteFile(prefix+"-partaa", raw[:p1], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+"-partab", raw[p1:p2], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+"-partac", raw[p2:], 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := jsonstore.NewJSONStore(filepath.Join(dataDir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: st, DataDir: dataDir}
	noStart := false

	res, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{
		Paths:     []string{prefix + "-partac", prefix + "-partaa", prefix + "-partab"},
		Workspace: "example-v161",
		AutoStart: &noStart,
	})
	if err != nil {
		t.Fatalf("ImportBundles failed for -partaa/-partab/-partac: %v", err)
	}
	if len(res.Versions) != 1 {
		t.Fatalf("expected 1 merged version, got %d", len(res.Versions))
	}
	v := res.Versions[0]
	if len(v.SourceFiles) != 3 {
		t.Fatalf("expected 3 source parts, got %d", len(v.SourceFiles))
	}
	if v.BundleName != "harvester-supportbundle-harvester-example-test-v1.6.1-2026-01-20-16-00-00.zip" {
		t.Fatalf("unexpected bundle name: %q", v.BundleName)
	}
	if v.Timestamp != "2026-01-20T16:00:00Z" || v.TimestampSource != "filename" {
		t.Fatalf("unexpected timestamp: %q (%s)", v.Timestamp, v.TimestampSource)
	}
}
