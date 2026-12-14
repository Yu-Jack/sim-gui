package common

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
)

func zoneAffinity(zones ...string) *corev1.Affinity {
	return &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
			NodeSelectorTerms: []corev1.NodeSelectorTerm{{
				MatchExpressions: []corev1.NodeSelectorRequirement{
					{Key: "topology.kubernetes.io/zone", Operator: corev1.NodeSelectorOpIn, Values: zones},
				},
			}},
		},
	}}
}

func TestEvaluatePodScheduling_MissingCPUModelBlocksAllNodes(t *testing.T) {
	notReady := corev1.Taint{Key: corev1.TaintNodeNotReady, Effect: corev1.TaintEffectNoSchedule}
	nodes := []SchedulingNode{
		{Name: "n1", Ready: true, Taints: []corev1.Taint{notReady}, Labels: map[string]string{"topology.kubernetes.io/zone": "zone1", "kubevirt.io/schedulable": "true"}},
		{Name: "n2", Ready: true, Taints: []corev1.Taint{notReady}, Labels: map[string]string{"topology.kubernetes.io/zone": "zone2", "kubevirt.io/schedulable": "true"}},
	}
	spec := corev1.PodSpec{
		NodeSelector: map[string]string{"cpu-model.node.kubevirt.io/Cascadelake-Server": "true", "kubevirt.io/schedulable": "true"},
		Affinity:     zoneAffinity("zone1"),
	}

	results := EvaluatePodScheduling(spec, nodes)
	if len(results) != 2 || results[0].Fits || results[1].Fits {
		t.Fatalf("expected both nodes to be rejected, got %+v", results)
	}
	if len(results[0].Mismatches) != 1 || results[0].Mismatches[0].Kind != MismatchNodeSelector || !results[0].Mismatches[0].Missing {
		t.Errorf("n1: expected only the missing cpu-model label, got %+v", results[0].Mismatches)
	}
	if len(results[1].Mismatches) != 2 {
		t.Errorf("n2: expected cpu-model and zone mismatches, got %+v", results[1].Mismatches)
	}
	if len(results[0].IgnoredTaints) != 1 {
		t.Errorf("n1: expected not-ready taint on a Ready node to be ignored, got %+v", results[0].IgnoredTaints)
	}

	blocking := MismatchesOnAllNodes(results)
	if len(blocking) != 1 || blocking[0].Key != "cpu-model.node.kubevirt.io/Cascadelake-Server" {
		t.Fatalf("expected cpu-model label to block every node, got %+v", blocking)
	}
	if got, want := blocking[0].String(), "nodeSelector cpu-model.node.kubevirt.io/Cascadelake-Server=true"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got, want := results[1].Mismatches[1].String(), "affinity topology.kubernetes.io/zone In [zone1] (node: zone2)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestEvaluatePodScheduling_TaintsAndCordon(t *testing.T) {
	nodes := []SchedulingNode{
		{Name: "notready", Ready: false, Taints: []corev1.Taint{{Key: corev1.TaintNodeNotReady, Effect: corev1.TaintEffectNoSchedule}}},
		{Name: "cordoned", Ready: true, Unschedulable: true},
		{Name: "dedicated", Ready: true, Taints: []corev1.Taint{{Key: "dedicated", Value: "gpu", Effect: corev1.TaintEffectNoSchedule}}},
		{Name: "soft", Ready: true, Taints: []corev1.Taint{{Key: "soft", Effect: corev1.TaintEffectPreferNoSchedule}}},
	}

	results := EvaluatePodScheduling(corev1.PodSpec{}, nodes)
	want := map[string]string{"notready": MismatchTaint, "cordoned": MismatchUnschedulable, "dedicated": MismatchTaint}
	for _, r := range results {
		kind, blocked := want[r.NodeName]
		if !blocked {
			if !r.Fits {
				t.Errorf("%s: expected fit, got %+v", r.NodeName, r.Mismatches)
			}
			continue
		}
		if r.Fits || len(r.Mismatches) != 1 || r.Mismatches[0].Kind != kind {
			t.Errorf("%s: expected one %s mismatch, got %+v", r.NodeName, kind, r.Mismatches)
		}
	}

	tolerating := corev1.PodSpec{Tolerations: []corev1.Toleration{
		{Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "gpu", Effect: corev1.TaintEffectNoSchedule},
		{Key: corev1.TaintNodeUnschedulable, Operator: corev1.TolerationOpExists},
	}}
	for _, r := range EvaluatePodScheduling(tolerating, nodes) {
		if r.NodeName != "notready" && !r.Fits {
			t.Errorf("%s: expected tolerations to allow scheduling, got %+v", r.NodeName, r.Mismatches)
		}
	}
	if blocking := MismatchesOnAllNodes(results); blocking != nil {
		t.Errorf("expected no blocking constraints when a node fits, got %+v", blocking)
	}
}

func TestEvaluatePodScheduling_AffinityTermsAreORed(t *testing.T) {
	node := SchedulingNode{Name: "n1", Ready: true, Labels: map[string]string{"zone": "b", "gen": "5"}}
	terms := func(t ...corev1.NodeSelectorTerm) corev1.PodSpec {
		return corev1.PodSpec{Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: t},
		}}}
	}

	expr := func(key string, op corev1.NodeSelectorOperator, values ...string) corev1.NodeSelectorTerm {
		return corev1.NodeSelectorTerm{MatchExpressions: []corev1.NodeSelectorRequirement{{Key: key, Operator: op, Values: values}}}
	}

	fit := EvaluatePodScheduling(terms(expr("zone", corev1.NodeSelectorOpIn, "a"), expr("gen", corev1.NodeSelectorOpGt, "4")), []SchedulingNode{node})
	if !fit[0].Fits {
		t.Errorf("expected second term to match, got %+v", fit[0].Mismatches)
	}

	miss := EvaluatePodScheduling(terms(expr("zone", corev1.NodeSelectorOpIn, "a"), expr("gpu", corev1.NodeSelectorOpExists)), []SchedulingNode{node})
	if miss[0].Fits || len(miss[0].Mismatches) != 2 || miss[0].Mismatches[0].Term != 1 || miss[0].Mismatches[1].Term != 2 {
		t.Errorf("expected one mismatch per failed term, got %+v", miss[0].Mismatches)
	}

	byName := corev1.NodeSelectorTerm{MatchFields: []corev1.NodeSelectorRequirement{{Key: "metadata.name", Operator: corev1.NodeSelectorOpIn, Values: []string{"n2"}}}}
	if r := EvaluatePodScheduling(terms(byName), []SchedulingNode{node}); r[0].Fits {
		t.Errorf("expected matchFields metadata.name In [n2] to reject n1")
	}
}

func TestEvaluatePodScheduling_NumericAffinity(t *testing.T) {
	tests := []struct {
		name     string
		operator corev1.NodeSelectorOperator
		actual   string
		required string
		wantFit  bool
	}{
		{name: "greater", operator: corev1.NodeSelectorOpGt, actual: "6", required: "5", wantFit: true},
		{name: "greater equal boundary", operator: corev1.NodeSelectorOpGt, actual: "5", required: "5"},
		{name: "less", operator: corev1.NodeSelectorOpLt, actual: "4", required: "5", wantFit: true},
		{name: "less equal boundary", operator: corev1.NodeSelectorOpLt, actual: "5", required: "5"},
		{name: "invalid node value", operator: corev1.NodeSelectorOpGt, actual: "invalid", required: "5"},
		{name: "invalid required value", operator: corev1.NodeSelectorOpGt, actual: "5", required: "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := corev1.PodSpec{Affinity: &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
				RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
					NodeSelectorTerms: []corev1.NodeSelectorTerm{{MatchExpressions: []corev1.NodeSelectorRequirement{{
						Key: "generation", Operator: tt.operator, Values: []string{tt.required},
					}}}},
				},
			}}}
			nodes := []SchedulingNode{{Name: "node-1", Ready: true, Labels: map[string]string{"generation": tt.actual}}}
			got := EvaluatePodScheduling(spec, nodes)
			if len(got) != 1 || got[0].Fits != tt.wantFit {
				t.Fatalf("expected fit %t, got %+v", tt.wantFit, got)
			}
		})
	}
}
