package upgrade

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeManagedCharts(raw string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Summary struct {
					Ready             int `json:"ready"`
					DesiredReady      int `json:"desiredReady"`
					NonReadyResources []struct {
						Name           string `json:"name"`
						Message        string `json:"message"`
						ModifiedStatus []struct {
							Kind      string `json:"kind"`
							Namespace string `json:"namespace"`
							Name      string `json:"name"`
						} `json:"modifiedStatus"`
						NonReadyStatus []struct {
							Kind      string `json:"kind"`
							Namespace string `json:"namespace"`
							Name      string `json:"name"`
							Summary   struct {
								Message []string `json:"message"`
							} `json:"summary"`
						} `json:"nonReadyStatus"`
					} `json:"nonReadyResources"`
				} `json:"summary"`
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.ManagedChartsTotal = len(list.Items)
	for _, item := range list.Items {
		ready := true
		msg := ""
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = strings.EqualFold(c.Status, "True")
				msg = c.Message
			}
		}
		if item.Status.Summary.DesiredReady > 0 && item.Status.Summary.Ready < item.Status.Summary.DesiredReady {
			ready = false
		}

		nonReady := []NonReadyResourceInfo{}
		for _, nr := range item.Status.Summary.NonReadyResources {
			if len(nr.NonReadyStatus) > 0 {
				for _, s := range nr.NonReadyStatus {
					nonReady = append(nonReady, NonReadyResourceInfo{
						Kind:      s.Kind,
						Namespace: s.Namespace,
						Name:      s.Name,
						Message:   strings.Join(s.Summary.Message, "; "),
					})
				}
			} else if nr.Name != "" || nr.Message != "" {
				nonReady = append(nonReady, NonReadyResourceInfo{
					Kind:    "Bundle",
					Name:    nr.Name,
					Message: nr.Message,
				})
			}
		}

		mc := ManagedChartInfo{
			Name:              item.Metadata.Name,
			Ready:             ready,
			ReadyCount:        item.Status.Summary.Ready,
			DesiredReady:      item.Status.Summary.DesiredReady,
			NonReadyResources: nonReady,
			Message:           msg,
		}
		data.ManagedCharts = append(data.ManagedCharts, mc)

		if !ready {
			data.Summary.ManagedChartsNotReady++
			detail := common.DefaultString(msg, fmt.Sprintf("%d/%d ready", mc.ReadyCount, mc.DesiredReady))
			if len(nonReady) > 0 {
				detail = fmt.Sprintf("%s/%s (%s): %s", nonReady[0].Kind, nonReady[0].Name, nonReady[0].Namespace, common.DefaultString(nonReady[0].Message, detail))
			}
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "managedchart",
				Resource:   "managedchart/fleet-local/" + mc.Name,
				Title:      fmt.Sprintf("ManagedChart %s is NotReady", mc.Name),
				Message:    detail,
				Suggestion: fmt.Sprintf("Inspect kubectl describe managedchart %s -n fleet-local and its nonReadyResources.", mc.Name),
			})
		}
	}

	sort.Slice(data.ManagedCharts, func(i, j int) bool {
		if data.ManagedCharts[i].Ready != data.ManagedCharts[j].Ready {
			return !data.ManagedCharts[i].Ready
		}
		return data.ManagedCharts[i].Name < data.ManagedCharts[j].Name
	})
	return nil
}
