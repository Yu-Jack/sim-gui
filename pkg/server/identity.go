package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

var errUnauthenticated = errors.New("authentication required")

type identityResolver struct {
	mode     string
	proxyURL string
	client   *http.Client
	allowMCP bool
	// record is called after a fresh GitHub identity lookup, not on cache hits.
	record     func(user, login string)
	mu         sync.Mutex
	cache      map[[32]byte]cachedIdentity
	cacheRedis *redis.Client
}

type cachedIdentity struct {
	user    string
	expires time.Time
}

func newIdentityResolver(mode, proxyURL string, allowMCP bool) (*identityResolver, error) {
	if mode != "local" && mode != "oauth" {
		return nil, fmt.Errorf("unknown authentication mode %q", mode)
	}
	if mode == "oauth" && proxyURL == "" {
		return nil, fmt.Errorf("oauth proxy authentication URL is required")
	}
	return &identityResolver{
		mode: mode, proxyURL: proxyURL, allowMCP: allowMCP, cache: make(map[[32]byte]cachedIdentity),
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (a *identityResolver) user(r *http.Request) (string, error) {
	if a.mode == "local" {
		return "local", nil
	}
	user, err := a.oauthUser(r)
	if errors.Is(err, errUnauthenticated) && a.allowMCP && r.URL.Path == "/mcp" {
		return "local", nil
	}
	return user, err
}

func (a *identityResolver) oauthUser(r *http.Request) (string, error) {
	if r.Header.Get("Cookie") == "" {
		return "", errUnauthenticated
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, a.proxyURL, nil)
	if err != nil {
		return "", fmt.Errorf("prepare OAuth session validation: %w", err)
	}
	req.Header.Set("Cookie", r.Header.Get("Cookie"))
	resp, err := a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("validate OAuth session: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", errUnauthenticated
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OAuth proxy returned status %d", resp.StatusCode)
	}
	token := resp.Header.Get("X-Auth-Request-Access-Token")
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", fmt.Errorf("OAuth proxy did not provide an access token")
	}
	key := sha256.Sum256([]byte(token))
	if a.cacheRedis != nil {
		user, err := a.cacheRedis.Get(r.Context(), fmt.Sprintf("sim-gui:identity:%x", key)).Result()
		if err == nil {
			id, parseErr := strconv.ParseUint(strings.TrimPrefix(user, "github-"), 10, 64)
			if strings.HasPrefix(user, "github-") && parseErr == nil && id != 0 {
				return user, nil
			}
			log.Print("identity cache contained an invalid user ID")
		}
		if err != nil && !errors.Is(err, redis.Nil) && r.Context().Err() == nil {
			log.Printf("identity cache read failed: %v", err)
		}
	} else {
		a.mu.Lock()
		cached, ok := a.cache[key]
		if ok && time.Now().Before(cached.expires) {
			a.mu.Unlock()
			return cached.user, nil
		}
		a.mu.Unlock()
	}
	req, err = http.NewRequestWithContext(r.Context(), http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return "", fmt.Errorf("prepare GitHub identity lookup: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err = a.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("look up GitHub identity: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", errUnauthenticated
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub identity lookup returned status %d", resp.StatusCode)
	}
	var result struct {
		ID    uint64 `json:"id"`
		Login string `json:"login"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result); err != nil || result.ID == 0 {
		return "", fmt.Errorf("GitHub identity lookup returned an invalid user ID")
	}
	user := "github-" + strconv.FormatUint(result.ID, 10)
	if a.record != nil {
		a.record(user, result.Login)
	}
	if a.cacheRedis != nil {
		if err := a.cacheRedis.Set(r.Context(), fmt.Sprintf("sim-gui:identity:%x", key), user, time.Minute).Err(); err != nil && r.Context().Err() == nil {
			log.Printf("identity cache write failed: %v", err)
		}
	} else {
		a.mu.Lock()
		if len(a.cache) >= 1024 {
			clear(a.cache)
		}
		a.cache[key] = cachedIdentity{user: user, expires: time.Now().Add(time.Minute)}
		a.mu.Unlock()
	}
	return user, nil
}
