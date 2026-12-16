package admin

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

func TestCRDProfiles(t *testing.T) {
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{ProfileGVR: "UserProfileList"})
	p := NewCRDProfiles(client, "default")

	for _, login := range []string{"", "bad login", "-leading", "../outside"} {
		p.Record("github-1", login)
	}
	p.Record("../outside", "example-user")
	if got := p.Login("github-1"); got != "" {
		t.Fatalf("unsafe login stored: %q", got)
	}

	p.Record("github-1", "example-user")
	if got := p.Login("github-1"); got != "example-user" {
		t.Fatalf("login = %q", got)
	}
	p.Record("github-1", "renamed-user")
	if got := p.Login("github-1"); got != "renamed-user" {
		t.Fatalf("renamed login = %q", got)
	}

	p.Record("github-2", "other-user")
	user, ok, err := p.FindByLogin("RENAMED-USER")
	if err != nil || !ok || user != "github-1" {
		t.Fatalf("FindByLogin = %q, %t, %v", user, ok, err)
	}
	if _, ok, err := p.FindByLogin("example-user"); err != nil || ok {
		t.Fatalf("stale login matched: %t, %v", ok, err)
	}
	if _, ok, err := p.FindByLogin("../outside"); err != nil || ok {
		t.Fatalf("invalid login matched: %t, %v", ok, err)
	}

	p.Record("github-3", "renamed-user")
	if _, _, err := p.FindByLogin("renamed-user"); err == nil {
		t.Fatal("ambiguous login was resolved")
	}
}
