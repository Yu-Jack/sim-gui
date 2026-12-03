package diagnostics

import (
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/drain"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/logs"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/network"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/overview"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/storage"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/upgrade"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/vm"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type (
	DiagnosticReport = common.DiagnosticReport
	BundleContext    = common.BundleContext
	BundleMetadata   = common.BundleMetadata
	Finding          = common.Finding
	FindingCounts    = common.FindingCounts
	HealthStatus     = common.HealthStatus
	Severity         = common.Severity

	LogScanOptions   = logs.LogScanOptions
	LogReadOptions   = logs.LogReadOptions
	LogContentResult = logs.LogContentResult

	VMInventory = vm.VMInventory

	OverviewVersionReport = overview.VersionReport
)

func InspectBundleContext(version model.Version) *BundleContext {
	return common.InspectBundleContext(version)
}

func FormatMarkdown(report *DiagnosticReport) string {
	return common.FormatMarkdown(report)
}

func RunOverview(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	return overview.RunOverview(exec, version, workspaceName)
}

// FormatOverviewComparisonMarkdown renders overviews of several versions side by side.
func FormatOverviewComparisonMarkdown(workspace string, versions []OverviewVersionReport) string {
	return overview.FormatComparisonMarkdown(workspace, versions)
}

func ListVMInventory(exec executor.Executor) (*VMInventory, error) {
	return vm.ListVMInventory(exec)
}

func ListMigrationVMInventory(exec executor.Executor) (*VMInventory, error) {
	return vm.ListMigrationVMInventory(exec)
}

func RunVMInspector(exec executor.Executor, version model.Version, workspaceName, namespace, vmName string) (*DiagnosticReport, error) {
	return vm.RunVMInspector(exec, version, workspaceName, namespace, vmName)
}

func RunStorageDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	return storage.RunStorageDiagnostics(exec, version, workspaceName)
}

func RunUpgradeDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	return upgrade.RunUpgradeDiagnostics(exec, version, workspaceName)
}

func RunNetworkDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	return network.RunNetworkDiagnostics(exec, version, workspaceName)
}

func RunDrainDiagnostics(exec executor.Executor, version model.Version, workspaceName, targetNode string) (*DiagnosticReport, error) {
	return drain.RunDrainDiagnostics(exec, version, workspaceName, targetNode)
}

func RunLogScanner(version model.Version, workspaceName string, opts LogScanOptions) (*DiagnosticReport, error) {
	return logs.RunLogScanner(version, workspaceName, opts)
}

func ReadLogContent(version model.Version, opts LogReadOptions) (*LogContentResult, error) {
	return logs.ReadLogContent(version, opts)
}

func FormatLogContentMarkdown(workspace, versionID string, res *LogContentResult) string {
	return logs.FormatLogContentMarkdown(workspace, versionID, res)
}
