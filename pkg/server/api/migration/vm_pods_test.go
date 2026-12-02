package migration

import (
	"strings"
	"testing"
)

func TestParseMigrationsFromListYAML(t *testing.T) {
	listYAML := `
apiVersion: v1
kind: List
items:
- apiVersion: kubevirt.io/v1
  kind: VirtualMachineInstanceMigration
  metadata:
    name: mig-1
    creationTimestamp: "2026-01-01T10:00:00Z"
  status:
    migrationState:
      sourcePod: virt-launcher-vm-a
      targetPod: virt-launcher-vm-b
- apiVersion: kubevirt.io/v1
  kind: VirtualMachineInstanceMigration
  metadata:
    name: mig-2
    creationTimestamp: "2026-01-02T10:00:00Z"
  status:
    migrationState:
      sourcePod: virt-launcher-vm-b
      targetPod: virt-launcher-vm-c
`

	migs, err := parseMigrationsFromListYAML(listYAML)
	if err != nil {
		t.Fatalf("parseMigrationsFromListYAML failed: %v", err)
	}
	if len(migs) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(migs))
	}
	if migs[0].Name != "mig-1" || migs[0].SourcePod != "virt-launcher-vm-a" || migs[0].TargetPod != "virt-launcher-vm-b" {
		t.Fatalf("unexpected first migration: %+v", migs[0])
	}
	if !strings.Contains(migs[0].Yaml, "name: mig-1") || !strings.Contains(migs[0].Yaml, "targetPod: virt-launcher-vm-b") {
		t.Fatalf("expected serialized item YAML to contain migration fields, got:\n%s", migs[0].Yaml)
	}
	if migs[1].Name != "mig-2" || migs[1].TargetPod != "virt-launcher-vm-c" {
		t.Fatalf("unexpected second migration: %+v", migs[1])
	}
}
