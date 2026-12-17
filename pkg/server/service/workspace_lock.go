package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	workspaceLockTTL     = 60 * time.Second
	workspaceLockRenewal = 20 * time.Second
	workspaceLockWait    = 30 * time.Second
)

var renewWorkspaceLock = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
return 0`)

var releaseWorkspaceLock = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0`)

func lockWorkspaceRedis(ctx context.Context, client *redis.Client, owner, name string) (func(), error) {
	return lockRedis(ctx, client, "workspace", owner+"\x00"+name)
}

func lockRedis(ctx context.Context, client *redis.Client, kind, identity string) (func(), error) {
	unlock, _, err := acquireRedisLock(ctx, client, kind, identity, true)
	return unlock, err
}

func acquireRedisLock(ctx context.Context, client *redis.Client, kind, identity string, wait bool) (func(), bool, error) {
	var tokenBytes [32]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return nil, false, fmt.Errorf("generate %s lock token: %w", kind, err)
	}
	token := hex.EncodeToString(tokenBytes[:])
	hash := sha256.Sum256([]byte(identity))
	key := "sim-gui:" + kind + "-lock:" + hex.EncodeToString(hash[:])
	waitCtx, cancel := context.WithTimeout(ctx, workspaceLockWait)
	defer cancel()
	for {
		ok, err := client.SetNX(waitCtx, key, token, workspaceLockTTL).Result()
		if err != nil {
			return nil, false, fmt.Errorf("acquire %s lock: %w", kind, err)
		}
		if ok {
			break
		}
		if !wait {
			return nil, false, nil
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			return nil, false, fmt.Errorf("wait for %s lock: %w", kind, waitCtx.Err())
		case <-timer.C:
		}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(workspaceLockRenewal)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				renewCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				ok, err := renewWorkspaceLock.Run(renewCtx, client, []string{key}, token, workspaceLockTTL.Milliseconds()).Int()
				cancel()
				if err != nil || ok != 1 {
					log.Printf("%s lock renewal failed: result=%d error=%v", kind, ok, err)
					return
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ok, err := releaseWorkspaceLock.Run(releaseCtx, client, []string{key}, token).Int()
		if err != nil || ok != 1 {
			log.Printf("%s lock release failed: result=%d error=%v", kind, ok, err)
		}
	}, true, nil
}
