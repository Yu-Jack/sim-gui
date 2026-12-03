package overview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeUpgrades(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string            `json:"name"`
				Namespace string            `json:"namespace"`
				Labels    map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Reason  string `json:"reason"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.UpgradesTotal = len(list.Items)

	for _, item := range list.Items {
		state := item.Metadata.Labels["harvesterhci.io/upgradeState"]
		completed := false
		failed := false
		message := ""

		for _, c := range item.Status.Conditions {
			if c.Type == "Completed" {
				if c.Status == "True" {
					completed = true
				} else if c.Status == "False" {
					failed = true
					message = common.DefaultString(c.Message, c.Reason)
				}
			}
			if c.Status == "False" && message == "" && (c.Message != "" || c.Reason != "") {
				message = fmt.Sprintf("%s: %s", c.Type, common.DefaultString(c.Message, c.Reason))
			}
		}

		if state == "" {
			if completed {
				state = "Succeeded"
			} else if failed {
				state = "Failed"
			} else {
				state = "InProgress"
			}
		}

		if strings.EqualFold(state, "Failed") {
			failed = true
		}

		u := UpgradeOverview{
			Namespace: item.Metadata.Namespace,
			Name:      item.Metadata.Name,
			Version:   item.Spec.Version,
			State:     state,
			Completed: completed,
			Failed:    failed,
			Message:   message,
		}
		data.Upgrades = append(data.Upgrades, u)

		if failed {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s failed (%s)", u.Version, u.State),
				Message:    common.DefaultString(u.Message, "Upgrade Completed condition is False"),
				Suggestion: "Check upgrade CR status.nodeStatuses, system-upgrade-controller jobs, and upgrade logs.",
			})
		} else if !completed {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityInfo,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s in progress (%s)", u.Version, u.State),
				Message:    common.DefaultString(u.Message, "Upgrade has not reached Completed=True"),
				Suggestion: "Check nodeStatuses on the Upgrade CR to see which stage/node is active.",
			})
		}
	}

	sort.Slice(data.Upgrades, func(i, j int) bool {
		if cmp := compareTargetVersions(data.Upgrades[i].Version, data.Upgrades[j].Version); cmp != 0 {
			return cmp > 0
		}
		return data.Upgrades[i].Name > data.Upgrades[j].Name
	})

	return nil
}

type parsedVersion struct {
	nums []int
	pre  string
	ok   bool
}

func parseTargetVersion(raw string) parsedVersion {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	if s == "" {
		return parsedVersion{}
	}
	parts := strings.Split(s, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return parsedVersion{}
		}
		nums = append(nums, n)
	}
	return parsedVersion{nums: nums, pre: pre, ok: true}
}

func compareTargetVersions(a, b string) int {
	pa, pb := parseTargetVersion(a), parseTargetVersion(b)
	if pa.ok != pb.ok {
		if pa.ok {
			return 1
		}
		return -1
	}
	if !pa.ok {
		return strings.Compare(a, b)
	}
	maxLen := len(pa.nums)
	if len(pb.nums) > maxLen {
		maxLen = len(pb.nums)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(pa.nums) {
			va = pa.nums[i]
		}
		if i < len(pb.nums) {
			vb = pb.nums[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	// Stable release ranks higher than pre-release of the same version.
	if (pa.pre == "") != (pb.pre == "") {
		if pa.pre == "" {
			return 1
		}
		return -1
	}
	return strings.Compare(pa.pre, pb.pre)
}

// analyzeWarningEvents summarizes Warning events. Events whose latest timestamp is
// after bundleCreatedAt (plus a grace period for collection time) cannot come from
// the customer cluster: they were emitted by the simulator at startup, so they are
// counted separately instead of drowning out the real events. A zero bundleCreatedAt
// (runtime versions, missing metadata) disables the filter.
func analyzeWarningEvents(raw string, bundleCreatedAt time.Time, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace         string `json:"namespace"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Reason         string `json:"reason"`
			Message        string `json:"message"`
			Count          int    `json:"count"`
			LastTimestamp  string `json:"lastTimestamp"`
			EventTime      string `json:"eventTime"`
			InvolvedObject struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"involvedObject"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	var cutoff time.Time
	if !bundleCreatedAt.IsZero() {
		cutoff = bundleCreatedAt.Add(simEventGracePeriod)
	}

	events := make([]WarningEventOverview, 0, len(list.Items))
	for _, item := range list.Items {
		ts := item.LastTimestamp
		if ts == "" {
			ts = item.EventTime
		}
		if ts == "" {
			ts = item.Metadata.CreationTimestamp
		}
		if isAfter(ts, cutoff) {
			data.Summary.SimArtifactEvents++
			continue
		}
		count := item.Count
		if count == 0 {
			count = 1
		}
		events = append(events, WarningEventOverview{
			Namespace:     item.Metadata.Namespace,
			Reason:        item.Reason,
			InvolvedKind:  item.InvolvedObject.Kind,
			InvolvedName:  item.InvolvedObject.Name,
			Message:       strings.TrimSpace(item.Message),
			Count:         count,
			LastTimestamp: ts,
		})
	}

	data.Summary.WarningEventsTotal = len(events)

	// Sort newest first
	sort.Slice(events, func(i, j int) bool {
		if events[i].LastTimestamp != events[j].LastTimestamp {
			return events[i].LastTimestamp > events[j].LastTimestamp
		}
		return events[i].Count > events[j].Count
	})

	if len(events) > maxWarningEvents {
		data.RecentWarningEvents = events[:maxWarningEvents]
	} else {
		data.RecentWarningEvents = events
	}

	if len(events) > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "event",
			Resource:   fmt.Sprintf("events (%d warnings)", len(events)),
			Title:      fmt.Sprintf("%d Warning events found in cluster", len(events)),
			Message:    fmt.Sprintf("Latest: [%s] %s/%s - %s", events[0].Reason, events[0].InvolvedKind, events[0].InvolvedName, events[0].Message),
			Suggestion: "Review recent Warning events to correlate timestamps with node/pod logs.",
		})
	}

	return nil
}

// isAfter reports whether an RFC3339 timestamp is strictly after cutoff.
// Unparseable timestamps and a zero cutoff are never treated as after.
func isAfter(ts string, cutoff time.Time) bool {
	if cutoff.IsZero() || ts == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return false
	}
	return t.After(cutoff)
}
