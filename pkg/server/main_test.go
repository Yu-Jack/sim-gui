package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthzBypassesUserAuthentication(t *testing.T) {
	for _, dev := range []bool{false, true} {
		t.Run(map[bool]string{false: "production", true: "development"}[dev], func(t *testing.T) {
			users := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
			})
			handler, err := newHTTPHandler(users, dev)
			if err != nil {
				t.Fatal(err)
			}

			health := httptest.NewRecorder()
			handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/healthz", nil))
			if health.Code != http.StatusNoContent || health.Body.Len() != 0 {
				t.Errorf("healthz: got status %d and body %q, want 204 and empty body", health.Code, health.Body.String())
			}

			api := httptest.NewRecorder()
			handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/example", nil))
			if api.Code != http.StatusUnauthorized {
				t.Errorf("API: got status %d, want 401", api.Code)
			}
		})
	}
}
