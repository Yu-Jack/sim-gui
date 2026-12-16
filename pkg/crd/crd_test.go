package crd

import (
	"context"
	"testing"
	"time"

	apiextensionsfake "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestEmbeddedCRDsCoverEveryResource(t *testing.T) {
	crds, err := load(data)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, crd := range crds {
		got[crd.Name] = true
		if crd.Annotations["helm.sh/resource-policy"] != "keep" {
			t.Errorf("%s lacks the keep annotation", crd.Name)
		}
	}
	for _, name := range []string{"workspaces.sim-gui.io", "workspaceshares.sim-gui.io", "userprofiles.sim-gui.io", "uploadsessions.sim-gui.io"} {
		if !got[name] {
			t.Errorf("embedded CRDs miss %s", name)
		}
	}
}

func TestApplyCreatesThenUpdatesOnlyOnChange(t *testing.T) {
	crds, err := load(data)
	if err != nil {
		t.Fatal(err)
	}
	client := apiextensionsfake.NewSimpleClientset()
	ctx := context.Background()
	if err := apply(ctx, client, crds, false); err != nil {
		t.Fatal(err)
	}
	client.ClearActions()
	if err := apply(ctx, client, crds, false); err != nil {
		t.Fatal(err)
	}
	for _, action := range client.Actions() {
		if action.GetVerb() == "update" || action.GetVerb() == "create" {
			t.Fatalf("unchanged CRDs caused %s", action.GetVerb())
		}
	}

	// A CRD left behind by an older server must be brought back to the embedded schema.
	api := client.ApiextensionsV1().CustomResourceDefinitions()
	old, err := api.Get(ctx, "workspaces.sim-gui.io", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	old.Spec.Versions = old.Spec.Versions[:0]
	old.Annotations["custom"] = "kept"
	if _, err := api.Update(ctx, old, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := apply(ctx, client, crds, false); err != nil {
		t.Fatal(err)
	}
	got, err := api.Get(ctx, "workspaces.sim-gui.io", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Spec.Versions) != 1 || got.Annotations["custom"] != "kept" {
		t.Fatalf("CRD not reconciled: versions=%d annotations=%v", len(got.Spec.Versions), got.Annotations)
	}
}

func TestApplyWaitsUntilEstablished(t *testing.T) {
	crds, err := load(data)
	if err != nil {
		t.Fatal(err)
	}
	client := apiextensionsfake.NewSimpleClientset()
	// Without an Established condition the wait must give up rather than report success.
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if err := apply(ctx, client, crds, true); err == nil {
		t.Fatal("apply succeeded without Established CRDs")
	}
}
