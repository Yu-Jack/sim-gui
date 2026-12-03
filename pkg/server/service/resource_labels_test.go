package service

import "testing"

func TestParseLabelPrefixes(t *testing.T) {
	got, err := ParseLabelPrefixes(" cpu-model.node.kubevirt.io/ , ,cpu-feature.node.kubevirt.io/")
	if err != nil || len(got) != 2 || got[0] != "cpu-model.node.kubevirt.io/" || got[1] != "cpu-feature.node.kubevirt.io/" {
		t.Fatalf("unexpected prefixes: %v %v", got, err)
	}
	if _, err := ParseLabelPrefixes("ok/,bad prefix"); err == nil {
		t.Fatal("expected an invalid prefix to be rejected")
	}
}

func TestLabelsFromYAML(t *testing.T) {
	labels, err := labelsFromYAML("apiVersion: v1\nkind: Node\nmetadata:\n  name: node-1\n  labels:\n    a.example.io/x: \"true\"\n")
	if err != nil || labels["a.example.io/x"] != "true" {
		t.Fatalf("unexpected labels: %v %v", labels, err)
	}
	labels, err = labelsFromYAML("kind: Node\nmetadata:\n  name: node-1\n")
	if err != nil || labels == nil || len(labels) != 0 {
		t.Fatalf("objects without labels should return an empty map: %v %v", labels, err)
	}
	if _, err := labelsFromYAML("metadata: [unclosed"); err == nil {
		t.Fatal("expected invalid YAML to return an error")
	}
}
