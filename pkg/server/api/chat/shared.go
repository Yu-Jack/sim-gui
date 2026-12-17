package chat

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/redis/go-redis/v9"
)

type sharedSessions struct{ client *redis.Client }

type savedSession struct {
	History       json.RawMessage `json:"history,omitempty"`
	Turns         int             `json:"turns"`
	Bytes         int             `json:"bytes"`
	EvidenceCount int             `json:"evidenceCount"`
}

func sharedKeys(owner, id string) (string, string, string, string, string) {
	sum := sha256.Sum256([]byte(owner))
	ownerKey := hex.EncodeToString(sum[:])
	member := ownerKey + ":" + id
	return "sim-gui:chat:session:" + member, "sim-gui:chat:lock:" + member,
		"sim-gui:chat:all", "sim-gui:chat:owner:" + ownerKey, member
}

var createSharedSession = redis.NewScript(`
local now = redis.call("TIME")
local ms = now[1] * 1000 + math.floor(now[2] / 1000)
redis.call("ZREMRANGEBYSCORE", KEYS[2], "-inf", ms)
redis.call("ZREMRANGEBYSCORE", KEYS[3], "-inf", ms)
if redis.call("ZCARD", KEYS[2]) >= tonumber(ARGV[4]) or redis.call("ZCARD", KEYS[3]) >= tonumber(ARGV[5]) then return 0 end
if not redis.call("SET", KEYS[1], ARGV[1], "PX", ARGV[2], "NX") then return -1 end
redis.call("ZADD", KEYS[2], ms + ARGV[2], ARGV[3])
redis.call("ZADD", KEYS[3], ms + ARGV[2], ARGV[3])
local allLast = redis.call("ZRANGE", KEYS[2], -1, -1, "WITHSCORES")
local ownerLast = redis.call("ZRANGE", KEYS[3], -1, -1, "WITHSCORES")
redis.call("PEXPIRE", KEYS[2], math.max(1, allLast[2] - ms))
redis.call("PEXPIRE", KEYS[3], math.max(1, ownerLast[2] - ms))
return 1`)

var saveSharedSession = redis.NewScript(`
if redis.call("GET", KEYS[2]) ~= ARGV[1] then return -2 end
if redis.call("EXISTS", KEYS[1]) == 0 then return -1 end
local now = redis.call("TIME")
local ms = now[1] * 1000 + math.floor(now[2] / 1000)
redis.call("SET", KEYS[1], ARGV[2], "PX", ARGV[3])
redis.call("ZADD", KEYS[3], ms + ARGV[3], ARGV[4])
redis.call("ZADD", KEYS[4], ms + ARGV[3], ARGV[4])
local allLast = redis.call("ZRANGE", KEYS[3], -1, -1, "WITHSCORES")
local ownerLast = redis.call("ZRANGE", KEYS[4], -1, -1, "WITHSCORES")
redis.call("PEXPIRE", KEYS[3], math.max(1, allLast[2] - ms))
redis.call("PEXPIRE", KEYS[4], math.max(1, ownerLast[2] - ms))
return 1`)

var extendSharedSession = redis.NewScript(`
if redis.call("GET", KEYS[2]) ~= ARGV[1] then return -2 end
if redis.call("EXISTS", KEYS[1]) == 0 then return -1 end
local now = redis.call("TIME")
local ms = now[1] * 1000 + math.floor(now[2] / 1000)
redis.call("PEXPIRE", KEYS[1], ARGV[2])
redis.call("ZADD", KEYS[3], ms + ARGV[2], ARGV[3])
redis.call("ZADD", KEYS[4], ms + ARGV[2], ARGV[3])
local allLast = redis.call("ZRANGE", KEYS[3], -1, -1, "WITHSCORES")
local ownerLast = redis.call("ZRANGE", KEYS[4], -1, -1, "WITHSCORES")
redis.call("PEXPIRE", KEYS[3], math.max(1, allLast[2] - ms))
redis.call("PEXPIRE", KEYS[4], math.max(1, ownerLast[2] - ms))
return 1`)

var removeSharedSession = redis.NewScript(`
local removed = redis.call("DEL", KEYS[1])
redis.call("ZREM", KEYS[2], ARGV[1])
redis.call("ZREM", KEYS[3], ARGV[1])
return removed`)

var renewSharedLock = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("PEXPIRE", KEYS[1], ARGV[2]) end
return 0`)

var releaseSharedLock = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) end
return 0`)

func (m *Manager) createShared(w http.ResponseWriter, r *http.Request, owner string, backend mcp.Backend) {
	if !requireJSON(w, r) {
		return
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		log.Printf("chat session ID: %v", err)
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}
	id := hex.EncodeToString(random[:])
	key, _, all, owners, member := sharedKeys(owner, id)
	result, err := createSharedSession.Run(r.Context(), m.shared.client, []string{key, all, owners},
		`{}`, idleTimeout.Milliseconds(), member, maxSessions, maxPerUser).Int()
	if err != nil {
		log.Printf("create shared chat: %v", err)
		http.Error(w, "chat storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if result == 0 {
		http.Error(w, "too many chat sessions", http.StatusTooManyRequests)
		return
	}
	if result != 1 {
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}
	keep := false
	defer func() {
		if !keep {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := removeSharedSession.Run(ctx, m.shared.client, []string{key, all, owners}, member).Result(); err != nil {
				log.Printf("remove undelivered chat: %v", err)
			}
		}
	}()
	s, err := m.openSession(r.Context(), owner, backend, nil)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("chat initialization: %v", err)
		}
		http.Error(w, "AI assistant could not initialize", http.StatusServiceUnavailable)
		return
	}
	_ = s.conn.Close()
	_ = s.client.Close()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(map[string]string{"id": id}); err != nil {
		log.Printf("chat create response: %v", err)
		return
	}
	keep = true
}

func (m *Manager) removeShared(w http.ResponseWriter, r *http.Request, owner string) {
	id := r.PathValue("id")
	key, _, all, owners, member := sharedKeys(owner, id)
	result, err := removeSharedSession.Run(r.Context(), m.shared.client, []string{key, all, owners}, member).Int()
	if err != nil {
		log.Printf("delete shared chat: %v", err)
		http.Error(w, "chat storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if result == 0 {
		http.NotFound(w, r)
		return
	}
	m.closeSession(id)
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) promptShared(w http.ResponseWriter, r *http.Request, owner string, backend mcp.Backend) {
	id := r.PathValue("id")
	key, lock, all, owners, member := sharedKeys(owner, id)
	token, unlock, acquired, err := m.shared.lock(r.Context(), lock)
	if err != nil {
		log.Printf("lock shared chat: %v", err)
		http.Error(w, "chat storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if !acquired {
		http.Error(w, "chat session is busy", http.StatusConflict)
		return
	}
	defer unlock()
	extended, err := extendSharedSession.Run(r.Context(), m.shared.client, []string{key, lock, all, owners},
		token, (idleTimeout + runTimeout + time.Minute).Milliseconds(), member).Int()
	if err != nil {
		log.Printf("extend shared chat: %v", err)
		http.Error(w, "chat storage unavailable", http.StatusServiceUnavailable)
		return
	}
	if extended == -1 {
		http.NotFound(w, r)
		return
	}
	if extended != 1 {
		http.Error(w, "chat session is busy", http.StatusConflict)
		return
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := extendSharedSession.Run(ctx, m.shared.client, []string{key, lock, all, owners},
			token, idleTimeout.Milliseconds(), member).Int(); err != nil {
			log.Printf("reset shared chat expiry: %v", err)
		}
	}()
	data, err := m.shared.client.Get(r.Context(), key).Bytes()
	if errors.Is(err, redis.Nil) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("load shared chat: %v", err)
		http.Error(w, "chat storage unavailable", http.StatusServiceUnavailable)
		return
	}
	var saved savedSession
	if err := json.Unmarshal(data, &saved); err != nil {
		log.Printf("decode shared chat: %v", err)
		http.Error(w, "chat session is invalid", http.StatusServiceUnavailable)
		return
	}
	s, err := m.openSession(r.Context(), owner, backend, saved.History)
	if err != nil {
		log.Printf("restore shared chat: %v", err)
		http.Error(w, "AI assistant could not initialize", http.StatusServiceUnavailable)
		return
	}
	s.id, s.lockToken, s.turns, s.bytes, s.evidenceCount = id, token, saved.Turns, saved.Bytes, saved.EvidenceCount
	s.timer = time.NewTimer(idleTimeout)
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	defer m.closeSession(id)
	m.prompt(w, r, owner)
}

func (s *sharedSessions) save(ctx context.Context, session *session, history json.RawMessage) error {
	data, err := json.Marshal(savedSession{History: history, Turns: session.turns, Bytes: session.bytes, EvidenceCount: session.evidenceCount})
	if err != nil {
		return err
	}
	key, lock, all, owners, member := sharedKeys(session.owner, session.id)
	result, err := saveSharedSession.Run(ctx, s.client, []string{key, lock, all, owners},
		session.lockToken, data, idleTimeout.Milliseconds(), member).Int()
	if err != nil {
		return err
	}
	if result != 1 {
		return fmt.Errorf("session expired, deleted, or lock lost")
	}
	return nil
}

func (s *sharedSessions) lock(ctx context.Context, key string) (string, func(), bool, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", nil, false, err
	}
	token := hex.EncodeToString(random[:])
	const ttl = 30 * time.Second
	ok, err := s.client.SetNX(ctx, key, token, ttl).Result()
	if err != nil || !ok {
		return "", nil, false, err
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				renewCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				result, err := renewSharedLock.Run(renewCtx, s.client, []string{key}, token, ttl.Milliseconds()).Int()
				cancel()
				if err != nil || result != 1 {
					log.Printf("renew chat lock: result=%d err=%v", result, err)
					return
				}
			}
		}
	}()
	return token, func() {
		close(stop)
		<-done
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := releaseSharedLock.Run(releaseCtx, s.client, []string{key}, token).Result(); err != nil {
			log.Printf("release chat lock: %v", err)
		}
	}, true, nil
}
