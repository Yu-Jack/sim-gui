package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"k8s.io/client-go/rest"
)

func TestWranglerControllerStopsWhenListUnavailable(t *testing.T) {
	listed := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			_, _ = fmt.Fprint(w, `{"kind":"APIVersions","versions":["v1"]}`)
		case "/api/v1":
			_, _ = fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"v1","resources":[]}`)
		case "/apis":
			_, _ = fmt.Fprint(w, `{"kind":"APIGroupList","groups":[{"name":"sim-gui.io","versions":[{"groupVersion":"sim-gui.io/v1alpha1","version":"v1alpha1"}],"preferredVersion":{"groupVersion":"sim-gui.io/v1alpha1","version":"v1alpha1"}}]}`)
		case "/apis/sim-gui.io/v1alpha1":
			_, _ = fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"sim-gui.io/v1alpha1","resources":[{"name":"uploadsessions","singularName":"uploadsession","namespaced":true,"kind":"UploadSession","verbs":["get","list","watch","update"]}]}`)
		case "/apis/sim-gui.io/v1alpha1/namespaces/default/uploadsessions":
			select {
			case listed <- struct{}{}:
			default:
			}
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	dir := t.TempDir()
	go func() {
		result <- Run(ctx, &rest.Config{Host: server.URL}, "default", dir, nil)
	}()
	select {
	case <-listed:
	case err := <-result:
		t.Fatalf("controller stopped before attempting list: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("controller did not attempt to list")
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("controller did not stop after cancellation")
	}
}
