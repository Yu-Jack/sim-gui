package executor

import (
	"container/list"
	"context"
	"strings"
	"sync"
	"time"
)

const cacheEntryOverheadBytes = 128
const execCacheTTL = 30 * time.Minute

// CacheStats reports current memory usage and hit/miss counters for ExecCache.
type CacheStats struct {
	Entries   int    `json:"entries"`
	SizeBytes int64  `json:"sizeBytes"`
	MaxBytes  int64  `json:"maxBytes"`
	Hits      uint64 `json:"hits"`
	Misses    uint64 `json:"misses"`
	Evictions uint64 `json:"evictions"`
}

type cacheEntry struct {
	scope     string
	key       string
	stdout    string
	stderr    string
	sizeBytes int64
	expiresAt time.Time
}

// ExecCache is a thread-safe, byte-bounded LRU cache for read-only command outputs.
type ExecCache struct {
	mu        sync.Mutex
	maxBytes  int64
	curBytes  int64
	ll        *list.List
	entries   map[string]*list.Element
	scopeKeys map[string]map[string]struct{}
	hits      uint64
	misses    uint64
	evictions uint64
}

// NewExecCache creates an LRU cache bounded by maxBytes with a 30-minute TTL.
// If maxBytes <= 0, caching is disabled.
func NewExecCache(maxBytes int64) *ExecCache {
	if maxBytes < 0 {
		maxBytes = 0
	}
	return &ExecCache{
		maxBytes:  maxBytes,
		ll:        list.New(),
		entries:   make(map[string]*list.Element),
		scopeKeys: make(map[string]map[string]struct{}),
	}
}

func (c *ExecCache) Get(key string) (string, string, bool) {
	if c == nil || c.maxBytes <= 0 {
		return "", "", false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		c.misses++
		return "", "", false
	}
	entry := elem.Value.(*cacheEntry)
	if !time.Now().Before(entry.expiresAt) {
		c.removeElementLocked(elem)
		c.misses++
		return "", "", false
	}
	c.ll.MoveToFront(elem)
	c.hits++
	return entry.stdout, entry.stderr, true
}

func (c *ExecCache) Set(scope, key, stdout, stderr string) {
	if c == nil || c.maxBytes <= 0 {
		return
	}

	size := int64(len(scope)+len(key)+len(stdout)+len(stderr)) + cacheEntryOverheadBytes
	if size > c.maxBytes {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	expiresAt := time.Now().Add(execCacheTTL)
	if elem, ok := c.entries[key]; ok {
		entry := elem.Value.(*cacheEntry)
		c.curBytes -= entry.sizeBytes
		entry.stdout = stdout
		entry.stderr = stderr
		entry.sizeBytes = size
		entry.expiresAt = expiresAt
		c.curBytes += size
		c.ll.MoveToFront(elem)
	} else {
		entry := &cacheEntry{
			scope:     scope,
			key:       key,
			stdout:    stdout,
			stderr:    stderr,
			sizeBytes: size,
			expiresAt: expiresAt,
		}
		elem := c.ll.PushFront(entry)
		c.entries[key] = elem
		if c.scopeKeys[scope] == nil {
			c.scopeKeys[scope] = make(map[string]struct{})
		}
		c.scopeKeys[scope][key] = struct{}{}
		c.curBytes += size
	}

	for c.curBytes > c.maxBytes && c.ll.Len() > 0 {
		oldest := c.ll.Back()
		c.removeElementLocked(oldest)
		c.evictions++
	}
}

// InvalidateScope removes all cached entries belonging to the given scope.
func (c *ExecCache) InvalidateScope(scope string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	keys, ok := c.scopeKeys[scope]
	if !ok {
		return
	}
	for key := range keys {
		if elem, exists := c.entries[key]; exists {
			c.removeElementLocked(elem)
		}
	}
	delete(c.scopeKeys, scope)
}

// InvalidatePrefix removes all cached entries whose scope starts with prefix.
func (c *ExecCache) InvalidatePrefix(prefix string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	var matchingScopes []string
	for scope := range c.scopeKeys {
		if strings.HasPrefix(scope, prefix) {
			matchingScopes = append(matchingScopes, scope)
		}
	}
	for _, scope := range matchingScopes {
		for key := range c.scopeKeys[scope] {
			if elem, exists := c.entries[key]; exists {
				c.removeElementLocked(elem)
			}
		}
		delete(c.scopeKeys, scope)
	}
}

// Clear removes all entries from the cache.
func (c *ExecCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	c.ll.Init()
	c.entries = make(map[string]*list.Element)
	c.scopeKeys = make(map[string]map[string]struct{})
	c.curBytes = 0
}

// Stats returns a snapshot of cache usage and hit/miss statistics.
func (c *ExecCache) Stats() CacheStats {
	if c == nil {
		return CacheStats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	return CacheStats{
		Entries:   len(c.entries),
		SizeBytes: c.curBytes,
		MaxBytes:  c.maxBytes,
		Hits:      c.hits,
		Misses:    c.misses,
		Evictions: c.evictions,
	}
}

func (c *ExecCache) removeElementLocked(elem *list.Element) {
	if elem == nil {
		return
	}
	entry := elem.Value.(*cacheEntry)
	c.ll.Remove(elem)
	delete(c.entries, entry.key)
	c.curBytes -= entry.sizeBytes
	if keys, ok := c.scopeKeys[entry.scope]; ok {
		delete(keys, entry.key)
		if len(keys) == 0 {
			delete(c.scopeKeys, entry.scope)
		}
	}
}

// CachedExecutor wraps an Executor and caches successful read-only kubectl commands.
type CachedExecutor struct {
	inner Executor
	cache *ExecCache
	scope string
}

// NewCachedExecutor wraps inner with an ExecCache scoped to a specific target (e.g. workspace/version).
func NewCachedExecutor(inner Executor, cache *ExecCache, scope string) *CachedExecutor {
	return &CachedExecutor{
		inner: inner,
		cache: cache,
		scope: scope,
	}
}

func (e *CachedExecutor) Exec(command []string, env []string) (string, string, error) {
	return e.ExecContext(context.Background(), command, env)
}

func (e *CachedExecutor) ExecContext(ctx context.Context, command []string, env []string) (string, string, error) {
	if ctx != nil && ctx.Err() != nil {
		return "", "", ctx.Err()
	}

	execInner := func() (string, string, error) {
		if ctx != nil {
			if ce, ok := e.inner.(ContextExecutor); ok {
				return ce.ExecContext(ctx, command, env)
			}
		}
		return e.inner.Exec(command, env)
	}

	if e.cache == nil || !isCacheableCommand(command) {
		return execInner()
	}

	key := buildExecCacheKey(e.scope, command, env)
	if stdout, stderr, ok := e.cache.Get(key); ok {
		return stdout, stderr, nil
	}

	stdout, stderr, err := execInner()
	if err == nil {
		e.cache.Set(e.scope, key, stdout, stderr)
	}
	return stdout, stderr, err
}

func isCacheableCommand(command []string) bool {
	if len(command) < 2 || command[0] != "kubectl" {
		return false
	}
	switch command[1] {
	case "get", "api-resources", "version":
	default:
		return false
	}
	for _, arg := range command[2:] {
		if arg == "-w" || arg == "--watch" || strings.HasPrefix(arg, "--watch=") {
			return false
		}
	}
	return true
}

func buildExecCacheKey(scope string, command, env []string) string {
	return scope + "\x00" + strings.Join(command, "\x1f") + "\x00" + strings.Join(env, "\x1f")
}
