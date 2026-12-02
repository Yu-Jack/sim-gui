package upgrade

import "github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"

type UpgradeCondition = common.KubeCondition

type UpgradeNodeStatus struct {
	NodeName string `json:"nodeName"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	Message  string `json:"message,omitempty"`
}

type UpgradeDetail struct {
	Namespace       string              `json:"namespace"`
	Name            string              `json:"name"`
	TargetVersion   string              `json:"targetVersion"`
	PreviousVersion string              `json:"previousVersion,omitempty"`
	State           string              `json:"state"`
	Completed       bool                `json:"completed"`
	Failed          bool                `json:"failed"`
	CreationTime    string              `json:"creationTime,omitempty"`
	Conditions      []UpgradeCondition  `json:"conditions"`
	NodeStatuses    []UpgradeNodeStatus `json:"nodeStatuses"`
}

type UpgradePlanInfo struct {
	Name       string   `json:"name"`
	Version    string   `json:"version,omitempty"`
	LatestHash string   `json:"latestHash,omitempty"`
	Applying   []string `json:"applying,omitempty"`
}

type UpgradeJobInfo struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Active    int    `json:"active"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
	Status    string `json:"status"` // Succeeded | Failed | Running | Pending
}

type NonReadyResourceInfo struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Message   string `json:"message,omitempty"`
}

type ManagedChartInfo struct {
	Name              string                 `json:"name"`
	Ready             bool                   `json:"ready"`
	ReadyCount        int                    `json:"readyCount"`
	DesiredReady      int                    `json:"desiredReady"`
	NonReadyResources []NonReadyResourceInfo `json:"nonReadyResources"`
	Message           string                 `json:"message,omitempty"`
}

type UpgradeV2PlanInfo struct {
	Namespace    string             `json:"namespace"`
	Name         string             `json:"name"`
	Version      string             `json:"version,omitempty"`
	CurrentPhase string             `json:"currentPhase,omitempty"`
	Conditions   []UpgradeCondition `json:"conditions"`
}

type UpgradeSummary struct {
	UpgradesTotal         int `json:"upgradesTotal"`
	UpgradesFailed        int `json:"upgradesFailed"`
	UpgradesActive        int `json:"upgradesActive"`
	UpgradeV2PlansTotal   int `json:"upgradeV2PlansTotal"`
	ManagedChartsTotal    int `json:"managedChartsTotal"`
	ManagedChartsNotReady int `json:"managedChartsNotReady"`
	PlansTotal            int `json:"plansTotal"`
	JobsTotal             int `json:"jobsTotal"`
	JobsFailed            int `json:"jobsFailed"`
	LogFilesFound         int `json:"logFilesFound"`
}

type UpgradeDiagnosticsData struct {
	Summary         UpgradeSummary      `json:"summary"`
	Upgrades        []UpgradeDetail     `json:"upgrades"`
	UpgradeV2Plans  []UpgradeV2PlanInfo `json:"upgradeV2Plans"`
	ManagedCharts   []ManagedChartInfo  `json:"managedCharts"`
	Plans           []UpgradePlanInfo   `json:"plans"`
	Jobs            []UpgradeJobInfo    `json:"jobs"`
	UpgradeLogFiles []string            `json:"upgradeLogFiles,omitempty"`
}
