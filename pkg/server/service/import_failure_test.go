package service

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

func TestImportFailurePreservesEarlierVersionAndCleansPartial(t *testing.T) {
	for _, missingPart := range []bool{false, true} {
		t.Run(fmt.Sprintf("missing-part-%t", missingPart), func(t *testing.T) {
			source, data := t.TempDir(), t.TempDir()
			first := filepath.Join(source, "bundle_2026-01-01T00-00-00Z.zip")
			second := filepath.Join(source, "bundle_2026-01-02T00-00-00Z.zip")
			writeMiniBundleZip(t, first, map[string]string{"example.txt": "example"})
			if missingPart {
				writeMiniBundleZip(t, second, map[string]string{"example.txt": "example"})
				raw, err := os.ReadFile(second)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(second); err != nil {
					t.Fatal(err)
				}
				second += ".001"
				if err := os.WriteFile(second, raw[:len(raw)/2], 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(second, []byte("corrupt zip"), 0o600); err != nil {
				t.Fatal(err)
			}
			st, err := jsonstore.NewJSONStore(filepath.Join(data, "data.json"))
			if err != nil {
				t.Fatal(err)
			}
			noStart := false
			svc := &Service{Store: st, DataDir: data}
			_, err = svc.ImportBundles(context.Background(), ImportBundlesRequest{Paths: []string{first, second}, Workspace: "example", AutoStart: &noStart})
			if err == nil || !strings.Contains(err.Error(), "check the workspace before retrying") {
				t.Fatalf("expected partial import warning, got %v", err)
			}
			ws, err := st.GetWorkspace("example")
			if err != nil || len(ws.Versions) != 1 || ws.Versions[0].ID != "v1" {
				t.Fatalf("earlier version not preserved: %+v, %v", ws, err)
			}
			if _, err := os.Stat(filepath.Join(data, "workspaces", "example", "v2")); !os.IsNotExist(err) {
				t.Fatalf("failed version directory remains: %v", err)
			}
		})
	}
}

func TestImportCleansUpAfterExtractionFailure(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	path := filepath.Join(source, "example.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for _, name := range []string{"valid.txt", "../invalid.txt"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("example")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := jsonstore.NewJSONStore(filepath.Join(data, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	noStart := false
	_, err = (&Service{Store: st, DataDir: data}).ImportBundles(context.Background(), ImportBundlesRequest{Paths: []string{path}, Workspace: "example", AutoStart: &noStart})
	if err == nil {
		t.Fatal("expected extraction failure")
	}
	if _, err := os.Stat(filepath.Join(data, "workspaces", "example", "v1")); !os.IsNotExist(err) {
		t.Fatalf("failed version directory remains: %v", err)
	}
}

func TestImportReportsStartFailureWithoutLosingVersion(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	bundle := filepath.Join(source, "example.zip")
	writeMiniBundleZip(t, bundle, map[string]string{"example.txt": "example"})
	st, err := jsonstore.NewJSONStore(filepath.Join(data, "data.json"))
	if err != nil {
		t.Fatal(err)
	}

	svc := &Service{Store: st, DataDir: data}
	result, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{Paths: []string{bundle}, Workspace: "example"})
	if err != nil || len(result.Versions) != 1 || result.Versions[0].Started || result.Versions[0].StartError == "" {
		t.Fatalf("expected imported version with start failure: %+v, %v", result, err)
	}
	ws, err := st.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 {
		t.Fatalf("imported version lost: %+v, %v", ws, err)
	}
}

func TestImportReportsReadinessWaitSeparately(t *testing.T) {
	source, data := t.TempDir(), t.TempDir()
	bundle := filepath.Join(source, "example.zip")
	writeMiniBundleZip(t, bundle, map[string]string{"example.txt": "example"})
	st, err := jsonstore.NewJSONStore(filepath.Join(data, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	rt := &fakeSimulatorRuntime{readyErr: errors.New("readiness unavailable")}
	svc := &Service{Store: st, DataDir: data, Runtime: rt}
	result, err := svc.ImportBundles(context.Background(), ImportBundlesRequest{Paths: []string{bundle}, Workspace: "example", WaitReady: true})
	if err != nil || len(result.Versions) != 1 || !result.Versions[0].Started || result.Versions[0].Ready || result.Versions[0].StartError != "" || result.Versions[0].WaitError == "" {
		t.Fatalf("readiness wait should not be reported as a start failure: %+v, %v", result, err)
	}
}
