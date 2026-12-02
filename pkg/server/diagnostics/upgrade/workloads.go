package upgrade

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeUpgradePlans(raw string, data *UpgradeDiagnosticsData) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
				LatestHash string   `json:"latestHash"`
				Applying   []string `json:"applying"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.PlansTotal = len(list.Items)
	for _, item := range list.Items {
		data.Plans = append(data.Plans, UpgradePlanInfo{
			Name:       item.Metadata.Name,
			Version:    item.Spec.Version,
			LatestHash: item.Status.LatestHash,
			Applying:   item.Status.Applying,
		})
	}
	sort.Slice(data.Plans, func(i, j int) bool { return data.Plans[i].Name < data.Plans[j].Name })
	return nil
}

func analyzeUpgradeJobs(raw, namespace string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Active    int `json:"active"`
				Succeeded int `json:"succeeded"`
				Failed    int `json:"failed"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	for _, item := range list.Items {
		nameLower := strings.ToLower(item.Metadata.Name)
		if namespace == "harvester-system" && !strings.Contains(nameLower, "upgrade") {
			continue
		}
		if namespace == "cattle-system" && !strings.HasPrefix(nameLower, "apply-") && !strings.Contains(nameLower, "upgrade") {
			continue
		}

		status := "Pending"
		switch {
		case item.Status.Failed > 0:
			status = "Failed"
		case item.Status.Active > 0:
			status = "Running"
		case item.Status.Succeeded > 0:
			status = "Succeeded"
		}

		job := UpgradeJobInfo{
			Namespace: namespace,
			Name:      item.Metadata.Name,
			Active:    item.Status.Active,
			Succeeded: item.Status.Succeeded,
			Failed:    item.Status.Failed,
			Status:    status,
		}
		data.Jobs = append(data.Jobs, job)
		data.Summary.JobsTotal++

		if job.Failed > 0 {
			data.Summary.JobsFailed++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("job/%s/%s", namespace, job.Name),
				Title:      fmt.Sprintf("Upgrade job %s failed (%d failed attempts)", job.Name, job.Failed),
				Message:    fmt.Sprintf("Job %s/%s has failed=%d, succeeded=%d, active=%d.", namespace, job.Name, job.Failed, job.Succeeded, job.Active),
				Suggestion: fmt.Sprintf("Inspect logs/%s/%s*.log in the extracted bundle.", namespace, job.Name),
			})
		}
	}

	sort.Slice(data.Jobs, func(i, j int) bool {
		if data.Jobs[i].Failed != data.Jobs[j].Failed {
			return data.Jobs[i].Failed > data.Jobs[j].Failed
		}
		return data.Jobs[i].Name < data.Jobs[j].Name
	})
	return nil
}

func findBundleUpgradeLogFiles(extractedDir string) []string {
	files := []string{}
	for _, sub := range []string{"logs/harvester-system", "logs/cattle-system"} {
		dir := filepath.Join(extractedDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			nameLower := strings.ToLower(e.Name())
			if strings.Contains(nameLower, "upgrade") || strings.HasPrefix(nameLower, "apply-") {
				files = append(files, filepath.Join(sub, e.Name()))
			}
		}
	}
	sort.Strings(files)
	if len(files) > 40 {
		files = files[:40]
	}
	return files
}
