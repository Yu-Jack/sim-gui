package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildGetResourcesArgs(t *testing.T) {
	tests := []struct {
		name    string
		req     GetResourcesRequest
		want    []string
		wantErr string
	}{
		{name: "all namespaces yaml", req: GetResourcesRequest{ResourceType: "pods"},
			want: []string{"get", "-A", "-o", "yaml", "--", "pods"}},
		{name: "cluster-scoped by name", req: GetResourcesRequest{ResourceType: "node", Name: "n1"},
			want: []string{"get", "-o", "yaml", "--", "node", "n1"}},
		{name: "namespaced with selector and jsonpath",
			req:  GetResourcesRequest{ResourceType: "pods", Namespace: "ns1", LabelSelector: "app=x,tier!=db", JSONPath: "{.items[*].metadata.name}"},
			want: []string{"get", "-n", "ns1", "-l", "app=x,tier!=db", "-o", "jsonpath={.items[*].metadata.name}", "--", "pods"}},
		{name: "label prefix uses json", req: GetResourcesRequest{ResourceType: "nodes", LabelPrefix: "cpu-model.node.kubevirt.io/"},
			want: []string{"get", "-A", "-o", "json", "--", "nodes"}},
		{name: "secrets rejected", req: GetResourcesRequest{ResourceType: "Secrets"}, wantErr: "not allowed"},
		{name: "qualified secrets rejected", req: GetResourcesRequest{ResourceType: "secrets.v1."}, wantErr: "not allowed"},
		{name: "qualified secret rejected", req: GetResourcesRequest{ResourceType: "Secret.V1"}, wantErr: "not allowed"},
		{name: "secret CRD in another group allowed", req: GetResourcesRequest{ResourceType: "secrets.example.io"},
			want: []string{"get", "-A", "-o", "yaml", "--", "secrets.example.io"}},
		{name: "jsonpath prefix stripped", req: GetResourcesRequest{ResourceType: "pods", Namespace: "a", JSONPath: "jsonpath={.items}"},
			want: []string{"get", "-n", "a", "-o", "jsonpath={.items}", "--", "pods"}},
		{name: "flag injection in type", req: GetResourcesRequest{ResourceType: "--raw"}, wantErr: "invalid resourceType"},
		{name: "flag injection in selector", req: GetResourcesRequest{ResourceType: "pods", LabelSelector: "-o=json"}, wantErr: "invalid labelSelector"},
		{name: "bad selector", req: GetResourcesRequest{ResourceType: "pods", LabelSelector: "a in (b"}, wantErr: "invalid labelSelector"},
		{name: "modes exclusive", req: GetResourcesRequest{ResourceType: "pods", JSONPath: "{.items}", LabelPrefix: "a"}, wantErr: "cannot be used together"},
		{name: "multiline jsonpath", req: GetResourcesRequest{ResourceType: "pods", JSONPath: "{.a}\n{.b}"}, wantErr: "single line"},
		{name: "bad label prefix", req: GetResourcesRequest{ResourceType: "pods", LabelPrefix: "-x"}, wantErr: "invalid labelPrefix"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildGetResourcesArgs(tt.req)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("args = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilterLabelsByPrefix(t *testing.T) {
	list := `{"items": [
		{"metadata": {"name": "n2", "labels": {"cpu-model.node.kubevirt.io/Haswell": "true", "zone": "b"}}},
		{"metadata": {"name": "n1", "labels": {"cpu-model.node.kubevirt.io/Cascadelake-Server": "true"}}}
	]}`
	got, err := filterLabelsByPrefix(list, "cpu-model.node.kubevirt.io/")
	if err != nil {
		t.Fatal(err)
	}
	want := []ResourceLabels{
		{Name: "n1", Labels: map[string]string{"cpu-model.node.kubevirt.io/Cascadelake-Server": "true"}},
		{Name: "n2", Labels: map[string]string{"cpu-model.node.kubevirt.io/Haswell": "true"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	single, err := filterLabelsByPrefix(`{"metadata": {"name": "n1", "namespace": "", "labels": {"a/x": "1", "b": "2"}}}`, "a/")
	if err != nil {
		t.Fatal(err)
	}
	if len(single) != 1 || single[0].Name != "n1" || len(single[0].Labels) != 1 {
		t.Errorf("expected single object with one matching label, got %+v", single)
	}

	empty, err := filterLabelsByPrefix(`{"items": []}`, "a/")
	if err != nil || len(empty) != 0 {
		t.Errorf("expected no objects, got %+v (err=%v)", empty, err)
	}
}

func TestFormatKubectlCommand(t *testing.T) {
	got := formatKubectlCommand([]string{"get", "-A", "-o", `jsonpath={range .items[*]}{.metadata.name}{"\n"}{end}`, "--", "nodes"})
	want := `kubectl get -A -o 'jsonpath={range .items[*]}{.metadata.name}{"\n"}{end}' -- nodes`
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := formatKubectlCommand([]string{"get", "-o", "jsonpath={.a}'x"}); got != `kubectl get -o 'jsonpath={.a}'\''x'` {
		t.Errorf("single quote not escaped: %s", got)
	}
}
