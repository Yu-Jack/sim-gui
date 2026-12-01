package upgrade

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

func (up *UpgradeDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Upgrade Summary\n\n")
	fmt.Fprintf(b, "- **Upgrades**: %d total (%d failed, %d active)\n", up.Summary.UpgradesTotal, up.Summary.UpgradesFailed, up.Summary.UpgradesActive)
	fmt.Fprintf(b, "- **SUC Plans**: %d | **Upgrade Jobs**: %d (%d failed)\n", up.Summary.PlansTotal, up.Summary.JobsTotal, up.Summary.JobsFailed)

	for _, u := range up.Upgrades {
		fmt.Fprintf(b, "\n### Upgrade `%s/%s` (%s → %s | State: `%s`)\n\n",
			u.Namespace, u.Name, common.DefaultString(u.PreviousVersion, "?"), u.TargetVersion, u.State)
		if len(u.NodeStatuses) > 0 {
			b.WriteString("| Node | Stage | Reason / Message |\n")
			b.WriteString("| --- | --- | --- |\n")
			for _, ns := range u.NodeStatuses {
				fmt.Fprintf(b, "| `%s` | %s | %s |\n", ns.NodeName, ns.State, common.DefaultString(ns.Message, common.DefaultString(ns.Reason, "-")))
			}
		}
	}

	if len(up.ManagedCharts) > 0 {
		b.WriteString("\n### ManagedCharts (fleet-local)\n\n")
		b.WriteString("| ManagedChart | Ready | Summary | Non-Ready Details |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, mc := range up.ManagedCharts {
			detail := common.DefaultString(mc.Message, "-")
			if len(mc.NonReadyResources) > 0 {
				nr := mc.NonReadyResources[0]
				detail = fmt.Sprintf("%s/%s: %s", nr.Kind, nr.Name, nr.Message)
			}
			fmt.Fprintf(b, "| `%s` | %v | %d/%d | %s |\n",
				mc.Name, mc.Ready, mc.ReadyCount, mc.DesiredReady, detail)
		}
	}

	if len(up.UpgradeV2Plans) > 0 {
		b.WriteString("\n### Upgrade V2 Plans\n\n")
		b.WriteString("| Plan | Target Version | Phase |\n")
		b.WriteString("| --- | --- | --- |\n")
		for _, p := range up.UpgradeV2Plans {
			fmt.Fprintf(b, "| `%s/%s` | `%s` | %s |\n", p.Namespace, p.Name, p.Version, common.DefaultString(p.CurrentPhase, "-"))
		}
	}

	if len(up.Jobs) > 0 {
		b.WriteString("\n### Upgrade Jobs\n\n")
		b.WriteString("| Namespace | Job | Status | Succeeded | Failed | Active |\n")
		b.WriteString("| --- | --- | --- | ---: | ---: | ---: |\n")
		for _, j := range up.Jobs {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %d | %d | %d |\n",
				j.Namespace, j.Name, j.Status, j.Succeeded, j.Failed, j.Active)
		}
	}

	if len(up.UpgradeLogFiles) > 0 {
		b.WriteString("\n### Bundle Upgrade Log Files\n\n")
		for _, f := range up.UpgradeLogFiles {
			fmt.Fprintf(b, "- `%s`\n", f)
		}
	}
}
