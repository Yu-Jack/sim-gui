package network

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

func (net *NetworkDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Network / VLAN Summary\n\n")
	fmt.Fprintf(b, "- **Nodes**: %d | **ClusterNetworks**: %d | **VlanConfigs**: %d\n",
		net.Summary.NodesTotal, net.Summary.ClusterNetworksTotal, net.Summary.VlanConfigsTotal)
	fmt.Fprintf(b, "- **VlanStatuses**: %d (%d not ready) | **NADs**: %d (%d invalid)\n",
		net.Summary.VlanStatusesTotal, net.Summary.VlanStatusesNotReady, net.Summary.NADsTotal, net.Summary.NADsInvalid)

	if len(net.VlanStatuses) > 0 {
		b.WriteString("\n### VlanStatuses\n\n")
		b.WriteString("| ClusterNetwork | Node | VlanConfig | Ready | Message |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, vs := range net.VlanStatuses {
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %v | %s |\n",
				vs.ClusterNetwork, vs.Node, common.DefaultString(vs.VlanConfig, "-"), vs.Ready, common.DefaultString(vs.Message, "-"))
		}
	}

	if len(net.NADs) > 0 {
		b.WriteString("\n### NetworkAttachmentDefinitions (NADs)\n\n")
		b.WriteString("| Namespace | Name | ClusterNetwork | Bridge | VLAN | Config |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, n := range net.NADs {
			vlan := "-"
			if n.VlanID != nil {
				vlan = fmt.Sprintf("%d", *n.VlanID)
			}
			cfgCell := "-"
			if n.Config != "" {
				sanitized := strings.ReplaceAll(strings.ReplaceAll(n.Config, "\n", " "), "|", "\\|")
				cfgCell = fmt.Sprintf("`%s`", sanitized)
			}
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | `%s` | %s | %s |\n",
				n.Namespace, n.Name, common.DefaultString(n.ClusterNetwork, "-"), common.DefaultString(n.Bridge, "-"), vlan, cfgCell)
		}
	}
}
