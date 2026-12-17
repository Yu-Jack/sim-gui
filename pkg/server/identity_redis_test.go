package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type identityRoundTrip func(*http.Request) (*http.Response, error)

func (f identityRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestIdentityRedisCacheSharedAndUnavailable(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	var authCalls, githubCalls atomic.Int32
	transport := identityRoundTrip(func(r *http.Request) (*http.Response, error) {
		header := make(http.Header)
		body := ""
		switch r.URL.Host {
		case "proxy.example":
			authCalls.Add(1)
			header.Set("X-Auth-Request-Access-Token", "fictional-test-token")
		case "api.github.com":
			githubCalls.Add(1)
			body = `{"id":123,"login":"example"}`
		default:
			return nil, fmt.Errorf("unexpected host %s", r.URL.Host)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	resolver := func(client *redis.Client) *identityResolver {
		a, err := newIdentityResolver("oauth", "http://proxy.example/auth", false)
		if err != nil {
			t.Fatal(err)
		}
		a.client.Transport = transport
		a.cacheRedis = client
		return a
	}
	first, second := resolver(clientA), resolver(clientB)
	lookup := func(a *identityResolver) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Cookie", "session=fictional")
		user, err := a.user(req)
		if err != nil || user != "github-123" {
			t.Fatalf("identity = %q, err = %v", user, err)
		}
	}
	lookup(first)
	lookup(second)
	if githubCalls.Load() != 1 || authCalls.Load() != 2 {
		t.Fatalf("cache did not share identity or bypassed OAuth validation: github=%d auth=%d", githubCalls.Load(), authCalls.Load())
	}
	server.Close()
	lookup(second)
	if githubCalls.Load() != 2 || authCalls.Load() != 3 {
		t.Fatalf("cache failure did not fall back to source: github=%d auth=%d", githubCalls.Load(), authCalls.Load())
	}
}
