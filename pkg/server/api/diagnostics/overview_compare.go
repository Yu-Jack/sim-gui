package diagnostics

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"

	diagnosticsmodule "github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
)

const maxParallelOverviewComparisons = 3

func (h *Handler) handleGetDiagnosticsOverviewCompare(w http.ResponseWriter, r *http.Request) {
	versionIDs, err := parseOverviewComparisonVersionIDs(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	workspaceName := r.PathValue("name")
	if _, err := h.Store.GetWorkspace(workspaceName); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	refresh := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("refresh")), "true")
	reports := make([]diagnosticsmodule.OverviewVersionReport, len(versionIDs))
	sem := make(chan struct{}, maxParallelOverviewComparisons)
	var wg sync.WaitGroup
	for i, versionID := range versionIDs {
		wg.Add(1)
		go func(i int, versionID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			reports[i] = h.runOverviewComparisonVersion(r.Context(), workspaceName, versionID, refresh)
		}(i, versionID)
	}
	wg.Wait()
	if err := r.Context().Err(); err != nil {
		http.Error(w, err.Error(), http.StatusRequestTimeout)
		return
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write([]byte(diagnosticsmodule.FormatOverviewComparisonMarkdown(workspaceName, reports)))
}

func (h *Handler) runOverviewComparisonVersion(ctx context.Context, workspaceName, versionID string, refresh bool) diagnosticsmodule.OverviewVersionReport {
	result := diagnosticsmodule.OverviewVersionReport{VersionID: versionID}
	if refresh {
		if err := h.InvalidateVersionCache(workspaceName, versionID); err != nil {
			result.Err = err.Error()
			return result
		}
	}
	version, err := h.GetVersion(workspaceName, versionID)
	if err != nil {
		result.Err = err.Error()
		return result
	}
	exec, err := h.GetExecutorContext(ctx, workspaceName, versionID)
	if err != nil {
		result.Err = err.Error()
		return result
	}
	report, err := diagnosticsmodule.RunOverview(exec, *version, workspaceName)
	if err != nil {
		result.Err = err.Error()
		return result
	}
	result.Report = report
	return result
}

func parseOverviewComparisonVersionIDs(r *http.Request) ([]string, error) {
	var ids []string
	seen := map[string]struct{}{}
	for _, raw := range r.URL.Query()["versionIDs"] {
		for _, rawID := range strings.Split(raw, ",") {
			id := strings.TrimSpace(rawID)
			if id == "" {
				continue
			}
			if _, duplicate := seen[id]; duplicate {
				return nil, fmt.Errorf("duplicate versionID %q", id)
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	if len(ids) < 2 {
		return nil, fmt.Errorf("at least two versionIDs are required")
	}
	return ids, nil
}
