package common

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// Scheduling mismatch kinds.
const (
	MismatchNodeSelector  = "nodeSelector"
	MismatchNodeAffinity  = "nodeAffinity"
	MismatchTaint         = "taint"
	MismatchUnschedulable = "unschedulable"
)

// SchedulingMismatch is one hard scheduling constraint a node fails for a pod.
type SchedulingMismatch struct {
	Kind     string   `json:"kind"`
	Key      string   `json:"key,omitempty"`
	Operator string   `json:"operator,omitempty"`
	Values   []string `json:"values,omitempty"`
	Effect   string   `json:"effect,omitempty"`
	// Actual is the node's current value for Key; empty with Missing=true when the label is absent.
	Actual  string `json:"actual,omitempty"`
	Missing bool   `json:"missing,omitempty"`
	// Term is the 1-based nodeSelectorTerm index, set only when the pod has multiple OR-ed terms.
	Term int `json:"term,omitempty"`
}

// NodeSchedulingResult explains whether a pod's hard constraints fit one node.
type NodeSchedulingResult struct {
	NodeName   string               `json:"nodeName"`
	Fits       bool                 `json:"fits"`
	Mismatches []SchedulingMismatch `json:"mismatches,omitempty"`
	// IgnoredTaints lists not-ready/unreachable taints skipped because the node reports Ready=True
	// (typical for nodes replayed by the simulator).
	IgnoredTaints []string `json:"ignoredTaints,omitempty"`
}

// SchedulingNode holds the node fields relevant to scheduling.
type SchedulingNode struct {
	Name          string
	Labels        map[string]string
	Taints        []corev1.Taint
	Unschedulable bool
	Ready         bool
}

// ParseSchedulingNodes parses `kubectl get nodes -o json` output.
func ParseSchedulingNodes(raw string) ([]SchedulingNode, error) {
	var list corev1.NodeList
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil, err
	}
	nodes := make([]SchedulingNode, 0, len(list.Items))
	for _, n := range list.Items {
		ready := false
		for _, c := range n.Status.Conditions {
			if c.Type == corev1.NodeReady {
				ready = c.Status == corev1.ConditionTrue
			}
		}
		nodes = append(nodes, SchedulingNode{
			Name:          n.Name,
			Labels:        n.Labels,
			Taints:        n.Spec.Taints,
			Unschedulable: n.Spec.Unschedulable,
			Ready:         ready,
		})
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Name < nodes[j].Name })
	return nodes, nil
}

// EvaluatePodScheduling checks the pod's nodeSelector, required node affinity, tolerations,
// and node cordon state against every node. Resource requests and volume topology are not evaluated.
func EvaluatePodScheduling(spec corev1.PodSpec, nodes []SchedulingNode) []NodeSchedulingResult {
	results := make([]NodeSchedulingResult, 0, len(nodes))
	for _, node := range nodes {
		res := NodeSchedulingResult{NodeName: node.Name}
		res.Mismatches = append(res.Mismatches, nodeSelectorMismatches(spec.NodeSelector, node.Labels)...)
		res.Mismatches = append(res.Mismatches, nodeAffinityMismatches(spec.Affinity, node)...)
		taintMismatches, ignored := taintMismatches(spec.Tolerations, node)
		res.Mismatches = append(res.Mismatches, taintMismatches...)
		res.IgnoredTaints = ignored
		res.Fits = len(res.Mismatches) == 0
		results = append(results, res)
	}
	return results
}

// MismatchesOnAllNodes returns constraints that fail on every node, ignoring node-specific actual
// values. It returns nil when any node fits or there are no nodes.
func MismatchesOnAllNodes(results []NodeSchedulingResult) []SchedulingMismatch {
	if len(results) == 0 {
		return nil
	}
	counts := map[string]int{}
	first := map[string]SchedulingMismatch{}
	var order []string
	for _, r := range results {
		if r.Fits {
			return nil
		}
		seen := map[string]struct{}{}
		for _, m := range r.Mismatches {
			id := m.identity()
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			if _, ok := first[id]; !ok {
				generic := m
				generic.Actual = ""
				generic.Missing = false
				first[id] = generic
				order = append(order, id)
			}
			counts[id]++
		}
	}
	var out []SchedulingMismatch
	for _, id := range order {
		if counts[id] == len(results) {
			out = append(out, first[id])
		}
	}
	return out
}

// String renders a mismatch as a short human-readable reason.
func (m SchedulingMismatch) String() string {
	prefix := ""
	if m.Term > 0 {
		prefix = fmt.Sprintf("term %d: ", m.Term)
	}
	switch m.Kind {
	case MismatchNodeSelector:
		return fmt.Sprintf("%snodeSelector %s=%s%s", prefix, m.Key, strings.Join(m.Values, ","), m.actualSuffix())
	case MismatchNodeAffinity:
		vals := ""
		if len(m.Values) > 0 {
			vals = " [" + strings.Join(m.Values, ", ") + "]"
		}
		return fmt.Sprintf("%saffinity %s %s%s%s", prefix, m.Key, m.Operator, vals, m.actualSuffix())
	case MismatchTaint:
		taint := m.Key
		if len(m.Values) > 0 && m.Values[0] != "" {
			taint += "=" + m.Values[0]
		}
		return fmt.Sprintf("%staint %s:%s not tolerated", prefix, taint, m.Effect)
	case MismatchUnschedulable:
		return prefix + "node is cordoned (spec.unschedulable=true)"
	default:
		return prefix + m.Kind + " " + m.Key
	}
}

func (m SchedulingMismatch) actualSuffix() string {
	if m.Missing {
		return " (node: <missing>)"
	}
	if m.Actual != "" {
		return fmt.Sprintf(" (node: %s)", m.Actual)
	}
	return ""
}

func (m SchedulingMismatch) identity() string {
	return strings.Join([]string{m.Kind, m.Key, m.Operator, strings.Join(m.Values, ","), m.Effect, strconv.Itoa(m.Term)}, "\x00")
}

func nodeSelectorMismatches(selector map[string]string, labels map[string]string) []SchedulingMismatch {
	keys := make([]string, 0, len(selector))
	for k := range selector {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []SchedulingMismatch
	for _, k := range keys {
		actual, ok := labels[k]
		if ok && actual == selector[k] {
			continue
		}
		out = append(out, SchedulingMismatch{Kind: MismatchNodeSelector, Key: k, Values: []string{selector[k]}, Actual: actual, Missing: !ok})
	}
	return out
}

func nodeAffinityMismatches(affinity *corev1.Affinity, node SchedulingNode) []SchedulingMismatch {
	if affinity == nil || affinity.NodeAffinity == nil || affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution == nil {
		return nil
	}
	terms := affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms
	if len(terms) == 0 {
		return nil
	}
	var all []SchedulingMismatch
	for i, term := range terms {
		termIdx := 0
		if len(terms) > 1 {
			termIdx = i + 1
		}
		failed := nodeSelectorTermMismatches(term, node, termIdx)
		if len(failed) == 0 && (len(term.MatchExpressions) > 0 || len(term.MatchFields) > 0) {
			// Terms are OR-ed: one matching term satisfies the affinity.
			return nil
		}
		if len(failed) == 0 {
			// An empty term matches no nodes.
			failed = []SchedulingMismatch{{Kind: MismatchNodeAffinity, Key: "<empty nodeSelectorTerm>", Term: termIdx}}
		}
		all = append(all, failed...)
	}
	return all
}

func nodeSelectorTermMismatches(term corev1.NodeSelectorTerm, node SchedulingNode, termIdx int) []SchedulingMismatch {
	var out []SchedulingMismatch
	for _, req := range term.MatchExpressions {
		actual, ok := node.Labels[req.Key]
		if !matchRequirement(req, actual, ok) {
			out = append(out, SchedulingMismatch{
				Kind: MismatchNodeAffinity, Key: req.Key, Operator: string(req.Operator), Values: req.Values,
				Actual: actual, Missing: !ok, Term: termIdx,
			})
		}
	}
	for _, req := range term.MatchFields {
		actual, ok := "", false
		if req.Key == "metadata.name" {
			actual, ok = node.Name, true
		}
		if !matchRequirement(req, actual, ok) {
			out = append(out, SchedulingMismatch{
				Kind: MismatchNodeAffinity, Key: req.Key, Operator: string(req.Operator), Values: req.Values,
				Actual: actual, Missing: !ok, Term: termIdx,
			})
		}
	}
	return out
}

func matchRequirement(req corev1.NodeSelectorRequirement, actual string, exists bool) bool {
	switch req.Operator {
	case corev1.NodeSelectorOpIn:
		return exists && slices.Contains(req.Values, actual)
	case corev1.NodeSelectorOpNotIn:
		return !exists || !slices.Contains(req.Values, actual)
	case corev1.NodeSelectorOpExists:
		return exists
	case corev1.NodeSelectorOpDoesNotExist:
		return !exists
	case corev1.NodeSelectorOpGt, corev1.NodeSelectorOpLt:
		if !exists || len(req.Values) != 1 {
			return false
		}
		got, err1 := strconv.ParseInt(actual, 10, 64)
		want, err2 := strconv.ParseInt(req.Values[0], 10, 64)
		if err1 != nil || err2 != nil {
			return false
		}
		if req.Operator == corev1.NodeSelectorOpGt {
			return got > want
		}
		return got < want
	default:
		return false
	}
}

func taintMismatches(tolerations []corev1.Toleration, node SchedulingNode) ([]SchedulingMismatch, []string) {
	var out []SchedulingMismatch
	var ignored []string
	hasUnschedulableTaint := false
	for _, taint := range node.Taints {
		if taint.Effect != corev1.TaintEffectNoSchedule && taint.Effect != corev1.TaintEffectNoExecute {
			continue
		}
		if taint.Key == corev1.TaintNodeUnschedulable {
			hasUnschedulableTaint = true
		}
		if tolerated(tolerations, taint) {
			continue
		}
		if node.Ready && (taint.Key == corev1.TaintNodeNotReady || taint.Key == corev1.TaintNodeUnreachable) {
			ignored = append(ignored, fmt.Sprintf("%s:%s", taint.Key, taint.Effect))
			continue
		}
		out = append(out, SchedulingMismatch{Kind: MismatchTaint, Key: taint.Key, Values: []string{taint.Value}, Effect: string(taint.Effect)})
	}
	if node.Unschedulable && !hasUnschedulableTaint &&
		!tolerated(tolerations, corev1.Taint{Key: corev1.TaintNodeUnschedulable, Effect: corev1.TaintEffectNoSchedule}) {
		out = append(out, SchedulingMismatch{Kind: MismatchUnschedulable})
	}
	return out, ignored
}

func tolerated(tolerations []corev1.Toleration, taint corev1.Taint) bool {
	for _, t := range tolerations {
		if t.Effect != "" && t.Effect != taint.Effect {
			continue
		}
		if t.Key == "" {
			if t.Operator == corev1.TolerationOpExists {
				return true
			}
			continue
		}
		if t.Key != taint.Key {
			continue
		}
		switch t.Operator {
		case corev1.TolerationOpExists:
			return true
		case "", corev1.TolerationOpEqual:
			if t.Value == taint.Value {
				return true
			}
		}
	}
	return false
}
