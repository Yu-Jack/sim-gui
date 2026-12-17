package mcp

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxParallelOverviews bounds concurrent overview runs; each already issues a
// batch of kubectl queries against its own simulator.
const maxParallelOverviews = 3

func (h *handler) runOverviewCompare(ctx context.Context, in overviewCompareInput) (*sdkmcp.CallToolResult, any, error) {
	wsName := strings.TrimSpace(in.Workspace)
	if wsName == "" {
		return nil, nil, fmt.Errorf("workspace is required")
	}
	ids, err := h.overviewCompareVersionIDs(wsName, in.VersionIDs)
	if err != nil {
		return nil, nil, err
	}
	if len(ids) < 2 {
		return nil, nil, fmt.Errorf("need at least 2 versions to compare, got %v (start more versions with sim_start_version or pass versionIDs)", ids)
	}

	results := make([]diagnostics.OverviewVersionReport, len(ids))
	sem := make(chan struct{}, maxParallelOverviews)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = h.runOverviewForCompare(ctx, wsName, id, in.Refresh)
		}(i, id)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	return textToolResult(diagnostics.FormatOverviewComparisonMarkdown(wsName, results)), nil, nil
}

func (h *handler) runOverviewForCompare(ctx context.Context, wsName, versionID string, refresh bool) diagnostics.OverviewVersionReport {
	res := diagnostics.OverviewVersionReport{VersionID: versionID}
	if refresh {
		if err := h.backend.InvalidateVersionCache(wsName, versionID); err != nil {
			res.Err = err.Error()
			return res
		}
	}
	version, err := h.backend.GetVersion(wsName, versionID)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	exec, err := h.backend.GetExecutorContext(ctx, wsName, versionID)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	report, err := diagnostics.RunOverview(exec, *version, wsName)
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Report = report
	return res
}

// overviewCompareVersionIDs returns the requested IDs, or every running
// version of the workspace in workspace order when none were requested.
func (h *handler) overviewCompareVersionIDs(wsName string, requested []string) ([]string, error) {
	var ids []string
	for _, id := range requested {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		return ids, nil
	}
	workspaces, err := h.backend.ListWorkspaces()
	if err != nil {
		return nil, err
	}
	for _, ws := range workspaces {
		if ws.Name != wsName {
			continue
		}
		for _, v := range ws.Versions {
			if h.backend.IsVersionRunning(ws.Name, v) {
				ids = append(ids, v.ID)
			}
		}
		return ids, nil
	}
	return nil, fmt.Errorf("workspace %q not found", wsName)
}
