package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"github.com/alicebob/miniredis/v2"
	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

func TestSharedChatRestoresAcrossManagers(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = clientA.Close(); _ = clientB.Close() })
	restored := make(chan json.RawMessage, 4)
	upgrader := websocket.Upgrader{}
	pi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var init struct {
			History json.RawMessage `json:"history"`
		}
		if err := conn.ReadJSON(&init); err != nil {
			return
		}
		if err := conn.WriteJSON(wireMessage{Type: "ready"}); err != nil {
			return
		}
		var prompt wireMessage
		if err := conn.ReadJSON(&prompt); err != nil {
			return
		}
		restored <- init.History
		if prompt.Text == "interrupt" {
			_ = conn.WriteJSON(wireMessage{Type: "delta", Text: "partial"})
			return
		}
		if err := conn.WriteJSON(wireMessage{Type: "tool_call", ID: "example", Name: "sim_list_workspaces", Arguments: json.RawMessage(`{}`)}); err != nil {
			return
		}
		var result wireMessage
		if err := conn.ReadJSON(&result); err != nil {
			return
		}
		if result.Error {
			t.Errorf("tool failed: %s", result.Text)
			return
		}
		history := json.RawMessage(`[{"type":"session","id":"example"},{"type":"message","message":{"role":"toolResult","content":"example"}}]`)
		if err := conn.WriteJSON(wireMessage{Type: "done", History: history}); err != nil {
			t.Errorf("send completed history: %v", err)
		}
	}))
	t.Cleanup(pi.Close)
	url := "ws" + strings.TrimPrefix(pi.URL, "http")
	first, second := NewSharedManager(url, clientA), NewSharedManager(url, clientB)
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)
	store, err := jsonstore.NewJSONStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := func(m *Manager, owner string) *http.ServeMux {
		out := http.NewServeMux()
		m.Register(out, owner, &service.Service{Store: store})
		return out
	}
	firstMux, secondMux, otherMux := mux(first, "user-a"), mux(second, "user-a"), mux(second, "user-b")
	id := createSession(t, firstMux)
	path := "/api/chat/sessions/" + id + "/messages"
	if got := request(otherMux, http.MethodPost, path, `{"text":"hello"}`); got.Code != http.StatusNotFound {
		t.Fatalf("other owner: %d", got.Code)
	}
	firstResponse := request(firstMux, http.MethodPost, path, `{"text":"hello"}`)
	if !strings.Contains(firstResponse.Body.String(), `"id":"E1"`) || !strings.Contains(firstResponse.Body.String(), `"type":"done"`) {
		t.Fatalf("first response: %s", firstResponse.Body)
	}
	if history := <-restored; len(history) != 0 {
		t.Fatalf("new conversation unexpectedly restored: %s", history)
	}
	first.Close()
	interrupted := request(secondMux, http.MethodPost, path, `{"text":"interrupt"}`)
	if !strings.Contains(interrupted.Body.String(), `"type":"error"`) {
		t.Fatalf("interrupted response: %s", interrupted.Body)
	}
	if history := <-restored; !strings.Contains(string(history), `"toolResult"`) {
		t.Fatalf("interrupted request did not start from saved history: %s", history)
	}
	secondResponse := request(secondMux, http.MethodPost, path, `{"text":"again"}`)
	if !strings.Contains(secondResponse.Body.String(), `"id":"E2"`) || !strings.Contains(secondResponse.Body.String(), `"type":"done"`) {
		t.Fatalf("second response: %s", secondResponse.Body)
	}
	if history := <-restored; !strings.Contains(string(history), `"toolResult"`) {
		t.Fatalf("tool history not restored: %s", history)
	}
	if strings.Contains(secondResponse.Body.String(), `"history"`) {
		t.Fatal("internal history leaked to the stream")
	}
	if got := request(otherMux, http.MethodDelete, "/api/chat/sessions/"+id, ""); got.Code != http.StatusNotFound {
		t.Fatalf("other owner deleted session: %d", got.Code)
	}
	if got := request(secondMux, http.MethodDelete, "/api/chat/sessions/"+id, ""); got.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", got.Code)
	}
}

func TestSharedChatInitializationFailureReleasesQuota(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	manager := NewSharedManager("ws://127.0.0.1:0", client)
	defer manager.Close()
	store, err := jsonstore.NewJSONStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	manager.Register(mux, "user-a", &service.Service{Store: store})
	if got := request(mux, http.MethodPost, "/api/chat/sessions", "{}"); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("initialization failure: %d", got.Code)
	}
	_, _, all, owners, _ := sharedKeys("user-a", "example")
	for _, key := range []string{all, owners} {
		if count, err := client.ZCard(context.Background(), key).Result(); err != nil || count != 0 {
			t.Fatalf("failed session still uses quota: %d, %v", count, err)
		}
	}
}

func TestSharedChatQuotaAndLockFencing(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	store := &sharedSessions{client: client}
	ctx := context.Background()
	for i := 0; i <= maxPerUser; i++ {
		id := fmt.Sprintf("%032x", i+1)
		key, _, all, owners, member := sharedKeys("user-a", id)
		result, err := createSharedSession.Run(ctx, client, []string{key, all, owners}, `{}`, idleTimeout.Milliseconds(), member, maxSessions, maxPerUser).Int()
		if err != nil {
			t.Fatal(err)
		}

		if (i < maxPerUser && result != 1) || (i == maxPerUser && result != 0) {
			t.Fatalf("quota at %d: %d", i, result)
		}

	}
	id := fmt.Sprintf("%032x", 1)
	_, lock, _, _, _ := sharedKeys("user-a", id)
	token, unlock, ok, err := store.lock(ctx, lock)
	if err != nil || !ok {
		t.Fatalf("lock: %v", err)
	}
	if _, _, acquired, err := store.lock(ctx, lock); err != nil || acquired {
		t.Fatalf("second lock acquired=%v err=%v", acquired, err)
	}
	server.FastForward(31 * time.Second)
	newToken, unlockNew, ok, err := store.lock(ctx, lock)
	if err != nil || !ok {
		t.Fatalf("new lock: %v", err)
	}
	defer unlockNew()
	unlock()
	stale := &session{id: id, owner: "user-a", lockToken: token}
	if err := store.save(ctx, stale, json.RawMessage(`[]`)); err == nil {
		t.Fatal("stale lock owner saved a session")
	}
	current := &session{id: id, owner: "user-a", lockToken: newToken}
	if err := store.save(ctx, current, json.RawMessage(`[]`)); err != nil {
		t.Fatalf("current lock owner could not save: %v", err)
	}
}
