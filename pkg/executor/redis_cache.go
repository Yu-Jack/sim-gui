package executor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisExecCache stores command results separately from their non-evictable generation.
type RedisExecCache struct {
	cache, state *redis.Client
	ownerKey     string
	maxBytes     int64
}

func NewRedisExecCache(cache, state *redis.Client, owner string, maxBytes int64) *RedisExecCache {
	sum := sha256.Sum256([]byte(owner))
	return &RedisExecCache{cache: cache, state: state, ownerKey: hex.EncodeToString(sum[:]), maxBytes: maxBytes}
}

func randomGeneration() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (c *RedisExecCache) generationKey() string { return "sim-gui:exec-generation:" + c.ownerKey }

func (c *RedisExecCache) mutationsKey() string { return "sim-gui:exec-mutations:" + c.ownerKey }

var readGeneration = redis.NewScript(`
if redis.call("HLEN", KEYS[2]) > 0 then return false end
return redis.call("GET", KEYS[1])`)

func (c *RedisExecCache) generation(ctx context.Context) (string, error) {
	value, err := readGeneration.Run(ctx, c.state, []string{c.generationKey(), c.mutationsKey()}).Text()
	if !errors.Is(err, redis.Nil) {
		return value, err
	}
	active, err := c.state.HLen(ctx, c.mutationsKey()).Result()
	if err != nil {
		return "", err
	}
	if active > 0 {
		return "", errCacheMutation
	}
	value, err = randomGeneration()
	if err != nil {
		return "", err
	}
	if err = c.state.SetNX(ctx, c.generationKey(), value, 0).Err(); err != nil {
		return "", err
	}
	value, err = readGeneration.Run(ctx, c.state, []string{c.generationKey(), c.mutationsKey()}).Text()
	if errors.Is(err, redis.Nil) {
		return "", errCacheMutation
	}
	return value, err
}

var errCacheMutation = errors.New("workspace mutation in progress")

var beginMutation = redis.NewScript(`
redis.call("HSET", KEYS[2], ARGV[1], ARGV[2])
redis.call("SET", KEYS[1], ARGV[3])
return 1`)

var endMutation = redis.NewScript(`
if redis.call("HGET", KEYS[1], ARGV[1]) == ARGV[2] then
  return redis.call("HDEL", KEYS[1], ARGV[1])
end
return 0`)

// BeginMutation bypasses cached results until a workspace operation finishes.
func (c *RedisExecCache) BeginMutation(ctx context.Context, workspace string) (func(), error) {
	if c.maxBytes <= 0 {
		return func() {}, nil
	}
	workspaceHash := sha256.Sum256([]byte(workspace))
	workspace = hex.EncodeToString(workspaceHash[:])
	token, err := randomGeneration()
	if err != nil {
		return nil, err
	}
	generation, err := randomGeneration()
	if err != nil {
		return nil, err
	}
	if err := beginMutation.Run(ctx, c.state, []string{c.generationKey(), c.mutationsKey()}, workspace, token, generation).Err(); err != nil {
		return nil, fmt.Errorf("mark executor cache mutation: %w", err)
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		result, err := endMutation.Run(ctx, c.state, []string{c.mutationsKey()}, workspace, token).Int()
		if err != nil || result != 1 {
			log.Printf("finish executor cache mutation: result=%d error=%v", result, err)
		}
	}, nil
}

// Invalidate changes the generation for all of an owner's executor entries.
func (c *RedisExecCache) Invalidate(ctx context.Context) error {
	if c == nil || c.maxBytes <= 0 {
		return nil
	}
	value, err := randomGeneration()
	if err != nil {
		return fmt.Errorf("generate executor cache epoch: %w", err)
	}
	if err := c.state.Set(ctx, c.generationKey(), value, 0).Err(); err != nil {
		return fmt.Errorf("invalidate executor cache: %w", err)
	}
	return nil
}

type cachedOutput struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}

type redisCachedExecutor struct {
	inner Executor
	cache *RedisExecCache
	scope string
}

func NewRedisCachedExecutor(inner Executor, cache *RedisExecCache, scope string) Executor {
	return &redisCachedExecutor{inner: inner, cache: cache, scope: scope}
}

func (e *redisCachedExecutor) Exec(command, env []string) (string, string, error) {
	return e.ExecContext(context.Background(), command, env)
}

func (e *redisCachedExecutor) ExecContext(ctx context.Context, command, env []string) (string, string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	run := func() (string, string, error) {
		if inner, ok := e.inner.(ContextExecutor); ok {
			return inner.ExecContext(ctx, command, env)
		}
		return e.inner.Exec(command, env)
	}
	if e.cache.maxBytes <= 0 || !isCacheableCommand(command) {
		return run()
	}
	generation, err := e.cache.generation(ctx)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, errCacheMutation) {
			log.Printf("executor cache generation unavailable: %v", err)
		}
		return run()
	}
	hash := sha256.Sum256([]byte(buildExecCacheKey(e.scope, command, env)))
	key := fmt.Sprintf("sim-gui:exec:%s:%s:%x", e.cache.ownerKey, generation, hash)
	data, err := e.cache.cache.Get(ctx, key).Bytes()
	if err == nil {
		var output cachedOutput
		if err := json.Unmarshal(data, &output); err == nil {
			return output.Stdout, output.Stderr, nil
		} else {
			log.Printf("executor cache decode failed: %v", err)
		}
	} else if !errors.Is(err, redis.Nil) && ctx.Err() == nil {
		log.Printf("executor cache read failed: %v", err)
	}
	stdout, stderr, err := run()
	if err != nil {
		return stdout, stderr, err
	}
	data, marshalErr := json.Marshal(cachedOutput{Stdout: stdout, Stderr: stderr})
	if marshalErr != nil {
		log.Printf("executor cache encode failed: %v", marshalErr)
	} else if int64(len(data))+cacheEntryOverheadBytes <= e.cache.maxBytes {
		if setErr := e.cache.cache.Set(ctx, key, data, execCacheTTL).Err(); setErr != nil && ctx.Err() == nil {
			log.Printf("executor cache write failed: %v", setErr)
		}
	}
	return stdout, stderr, nil
}

var _ ContextExecutor = (*redisCachedExecutor)(nil)
