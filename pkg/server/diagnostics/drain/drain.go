package drain

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	corev1 "k8s.io/api/core/v1"
)

func incompleteDrainCheck(check *DrainCheckStatus, reason string) {
	check.Complete = false
	for _, existing := range check.Reasons {
		if existing == reason {
			return
		}
	}
	check.Reasons = append(check.Reasons, reason)
}

// RunDrainDiagnostics identifies Maintenance Mode and Node Drain blockers:
// cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs,
// stuck VMIMs, and un-evicted non-DaemonSet pods.
func RunDrainDiagnostics(exec executor.Executor, version model.Version, workspaceName, targetNode string) (*common.DiagnosticReport, error) {
	report := common.NewReport("drain", workspaceName, version)

	data := &DrainDiagnosticsData{
		TargetNode:          targetNode,
		Nodes:               []DrainNodeStatus{},
		LastReplicaBlockers: []LastReplicaBlocker{},
		BlockingPDBs:        []BlockingPDB{},
		StuckMigrations:     []StuckMigrationInfo{},
		UnevictedPods:       []DrainBlockingPod{},
		LastReplicaCheck:    DrainCheckStatus{Complete: true, Reasons: []string{}},
		PDBCheck:            DrainCheckStatus{Complete: true, Reasons: []string{}},
	}

	var (
		nodesRes      common.KubectlResult
		podsRes       common.KubectlResult
		vmisRes       common.KubectlResult
		vmimsRes      common.KubectlResult
		pvcsRes       common.KubectlResult
		replicasRes   common.KubectlResult
		pdbsRes       common.KubectlResult
		kvRes         common.KubectlResult
		pvsRes        common.KubectlResult
		namespacesRes common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&nodesRes, "get", "nodes", "-o", "json")
	batch.Run(&podsRes, "get", "pods", "-A", "-o", "json")
	batch.Run(&vmisRes, "get", "virtualmachineinstances.kubevirt.io", "-A", "-o", "json")
	batch.Run(&vmimsRes, "get", "virtualmachineinstancemigrations.kubevirt.io", "-A", "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-A", "-o", "json")
	batch.Run(&pvsRes, "get", "pv", "-o", "json")
	batch.Run(&replicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&pdbsRes, "get", "pdb", "-A", "-o", "json")
	batch.Run(&kvRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	if version.Type != model.VersionTypeRuntime {
		batch.Run(&namespacesRes, "get", "namespaces", "-o", "json")
	}
	batch.Wait()

	if nodesRes.Err != nil {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %s", common.FormatKubectlErr(nodesRes.Err, nodesRes.Stderr))
	}

	if kvRes.Err == nil && strings.TrimSpace(kvRes.Stdout) != "" {
		if kv := common.ParseKubeVirtConfig(kvRes.Stdout); kv != nil {
			data.KubeVirtCPUModel = kv.CPUModel
		}
	}

	// 1. Parse Nodes & find target/draining nodes
	drainingNodes := map[string]bool{}
	if err := analyzeDrainNodes(nodesRes.Stdout, targetNode, data, report, drainingNodes); err != nil {
		return nil, err
	}

	if version.Type != model.VersionTypeRuntime {
		var namespaces corev1.NamespaceList
		if namespacesRes.Err != nil || json.Unmarshal([]byte(namespacesRes.Stdout), &namespaces) != nil || namespaces.Items == nil || report.BundleContext == nil || len(report.BundleContext.CollectedNamespaces) == 0 {
			incompleteDrainCheck(&data.LastReplicaCheck, "Bundle namespace coverage could not be determined.")
			incompleteDrainCheck(&data.PDBCheck, "Bundle namespace coverage could not be determined.")
		} else {
			names := make([]string, 0, len(namespaces.Items))
			for _, ns := range namespaces.Items {
				names = append(names, ns.Name)
			}
			report.BundleContext.PopulateUncollectedNamespaces(names)
			if len(report.BundleContext.UncollectedNamespaces) > 0 {
				reason := "Namespaces not collected in bundle: " + strings.Join(report.BundleContext.UncollectedNamespaces, ", ")
				incompleteDrainCheck(&data.LastReplicaCheck, reason)
				incompleteDrainCheck(&data.PDBCheck, reason)
			}
		}
	}

	// 2. Un-evicted non-DaemonSet pods on draining/target nodes
	if podsRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", common.FormatKubectlErr(podsRes.Err, podsRes.Stderr)))
		incompleteDrainCheck(&data.PDBCheck, "Pod data could not be retrieved.")
	}
	if strings.TrimSpace(podsRes.Stdout) != "" {
		analyzeDrainPods(podsRes.Stdout, targetNode, drainingNodes, data)
	}

	// 3. Last Healthy Replica check (VMI -> PVC -> PV -> Longhorn Replicas)
	if vmisRes.Err != nil && strings.TrimSpace(vmisRes.Stdout) == "" && !common.IsMissingResourceErr(vmisRes.Stderr, vmisRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmis: %s", common.FormatKubectlErr(vmisRes.Err, vmisRes.Stderr)))
	}
	if replicasRes.Err != nil && strings.TrimSpace(replicasRes.Stdout) == "" && !common.IsMissingResourceErr(replicasRes.Stderr, replicasRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("replicas: %s", common.FormatKubectlErr(replicasRes.Err, replicasRes.Stderr)))
	}
	for _, input := range []struct {
		name   string
		result common.KubectlResult
	}{{"VMIs", vmisRes}, {"PVCs", pvcsRes}, {"PVs", pvsRes}, {"Longhorn replicas", replicasRes}} {
		if input.result.Err != nil || strings.TrimSpace(input.result.Stdout) == "" {
			incompleteDrainCheck(&data.LastReplicaCheck, fmt.Sprintf("%s could not be retrieved: %s", input.name, common.FormatKubectlErr(input.result.Err, input.result.Stderr)))
		}
	}
	if vmisRes.Err == nil && pvcsRes.Err == nil && pvsRes.Err == nil && replicasRes.Err == nil {
		if err := analyzeLastHealthyReplicas(vmisRes.Stdout, pvcsRes.Stdout, pvsRes.Stdout, replicasRes.Stdout, targetNode, drainingNodes, data, report); err != nil {
			incompleteDrainCheck(&data.LastReplicaCheck, err.Error())
		}
	}

	// 4. Blocking PDBs (disruptionsAllowed == 0)
	if pdbsRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pdbs: %s", common.FormatKubectlErr(pdbsRes.Err, pdbsRes.Stderr)))
		incompleteDrainCheck(&data.PDBCheck, "PDB data could not be retrieved.")
	}
	if err := analyzeBlockingPDBs(pdbsRes.Stdout, podsRes.Stdout, targetNode, drainingNodes, data, report); err != nil {
		incompleteDrainCheck(&data.PDBCheck, err.Error())
	}

	// 5. Stuck VM Migrations
	if vmimsRes.Err != nil && strings.TrimSpace(vmimsRes.Stdout) == "" && !common.IsMissingResourceErr(vmimsRes.Stderr, vmimsRes.Err) {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmims: %s", common.FormatKubectlErr(vmimsRes.Err, vmimsRes.Stderr)))
	} else if vmimsRes.Err == nil && strings.TrimSpace(vmimsRes.Stdout) != "" {
		analyzeStuckMigrations(vmimsRes.Stdout, targetNode, data, report)
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"%d cordoned/draining nodes, %d potential last-replica risks, %d zero-disruption PDBs, %d active migrations, %d non-DaemonSet pods on selected nodes.",
		data.Summary.NodesDrainingOrCordoned, data.Summary.LastReplicaBlockers,
		data.Summary.BlockingPDBs, data.Summary.StuckMigrations, data.Summary.UnevictedPods,
	))
	if report.Status == common.HealthStatusHealthy && (!data.LastReplicaCheck.Complete || !data.PDBCheck.Complete) {
		report.Status = common.HealthStatusUnknown
	}

	return report, nil
}
