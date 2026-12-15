package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"github.com/gorilla/websocket"
)

func testManager(t *testing.T, toolName string, toolCallCount ...int) (*Manager, *http.ServeMux, *http.ServeMux) {
	t.Helper()
	callCount := 1
	if len(toolCallCount) > 0 {
		callCount = toolCallCount[0]
	}
	upgrader := websocket.Upgrader{}
	pi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var init struct {
			Type  string `json:"type"`
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := conn.ReadJSON(&init); err != nil {
			return
		}
		for _, tool := range init.Tools {
			if tool.Name == "sim_get_kubeconfig" || tool.Name == "sim_import_bundles" || tool.Name == "sim_start_version" {
				t.Errorf("unsafe tool exposed: %s", tool.Name)
			}
		}
		if err := conn.WriteJSON(wireMessage{Type: "ready"}); err != nil {
			return
		}
		for {
			var prompt wireMessage
			if err := conn.ReadJSON(&prompt); err != nil {
				return
			}
			for i := 0; i < callCount; i++ {
				if err := conn.WriteJSON(wireMessage{Type: "tool_call", ID: fmt.Sprintf("call-%d", i), Name: toolName, Arguments: json.RawMessage(`{}`)}); err != nil {
					return
				}
				var result wireMessage
				if err := conn.ReadJSON(&result); err != nil {
					return
				}
				if toolName == "sim_diagnostics_overview" {
					if !result.Error || result.Text == "" {
						t.Errorf("missing diagnostic error: %+v", result)
					}
				} else if result.Error || !strings.Contains(result.Text, "No workspaces found") {
					t.Errorf("unexpected tool result: %+v", result)
					return
				}
			}
			if err := conn.WriteJSON(wireMessage{Type: "delta", Text: "No workspaces."}); err != nil {
				return
			}
			if err := conn.WriteJSON(wireMessage{Type: "done"}); err != nil {
				return
			}
		}
	}))
	t.Cleanup(pi.Close)
	manager := NewManager("ws" + strings.TrimPrefix(pi.URL, "http"))
	t.Cleanup(manager.Close)
	newMux := func(owner string) *http.ServeMux {
		store, err := jsonstore.NewJSONStore(filepath.Join(t.TempDir(), "data.json"))
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		manager.Register(mux, owner, &service.Service{Store: store})
		return mux
	}
	return manager, newMux("user-a"), newMux("user-b")
}

type failedStream struct{}

func (failedStream) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestCancelledStreamIsNotLoggedAsFailure(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if writeEvent(ctx, failedStream{}, httptest.NewRecorder(), wireMessage{Type: "delta", Text: "private response"}) {
		t.Fatal("expected a stream failure")
	}
	if logs.Len() != 0 {
		t.Fatalf("cancelled stream logged as failure: %q", logs.String())
	}
	if writeEvent(context.Background(), failedStream{}, httptest.NewRecorder(), wireMessage{Type: "delta", Text: "private response"}) {
		t.Fatal("expected a stream failure")
	}
	if !strings.Contains(logs.String(), "chat failure: response interrupted") || strings.Contains(logs.String(), "private response") {
		t.Fatalf("unexpected stream event: %q", logs.String())
	}
}

func request(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func createSession(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	response := request(mux, http.MethodPost, "/api/chat/sessions", "{}")
	if response.Code != http.StatusOK {
		t.Fatalf("create: %d %s", response.Code, response.Body)
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.ID == "" {
		t.Fatalf("invalid session response: %s", response.Body)
	}
	return result.ID
}

func TestScopedSessionAndToolLoop(t *testing.T) {
	_, userA, userB := testManager(t, "sim_list_workspaces")
	id := createSession(t, userA)
	path := "/api/chat/sessions/" + id + "/messages"
	if got := request(userB, http.MethodPost, path, `{"text":"hello"}`); got.Code != http.StatusNotFound {
		t.Fatalf("other user accessed session: %d", got.Code)
	}
	for i := 1; i <= 2; i++ {
		got := request(userA, http.MethodPost, path, `{"text":"hello"}`)
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "No workspaces.") || !strings.Contains(got.Body.String(), `"type":"done"`) {
			t.Fatalf("tool loop: %d %s", got.Code, got.Body)
		}
		if !strings.Contains(got.Body.String(), `"type":"evidence"`) ||
			!strings.Contains(got.Body.String(), `"tool":"sim_list_workspaces"`) ||
			!strings.Contains(got.Body.String(), fmt.Sprintf(`"id":"E%d"`, i)) {
			t.Fatalf("missing tool evidence: %s", got.Body)
		}
	}
	if got := request(userB, http.MethodDelete, "/api/chat/sessions/"+id, ""); got.Code != http.StatusNotFound {
		t.Fatalf("other user deleted session: %d", got.Code)
	}
}

func TestToolCallLimit(t *testing.T) {
	t.Run("allows the configured limit", func(t *testing.T) {
		_, userA, _ := testManager(t, "sim_list_workspaces", maxToolCalls)
		id := createSession(t, userA)
		got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"hello"}`)
		if got.Code != http.StatusOK || strings.Count(got.Body.String(), `"type":"tool"`) != maxToolCalls || !strings.Contains(got.Body.String(), `"type":"done"`) {
			t.Fatalf("expected %d successful tool calls, got: %d %s", maxToolCalls, got.Code, got.Body)
		}
	})

	t.Run("rejects the next call", func(t *testing.T) {
		_, userA, _ := testManager(t, "sim_list_workspaces", maxToolCalls+1)
		id := createSession(t, userA)
		got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"hello"}`)
		if !strings.Contains(got.Body.String(), `"message":"Tool request rejected"`) || strings.Count(got.Body.String(), `"type":"tool"`) != maxToolCalls {
			t.Fatalf("expected call %d to be rejected, got: %s", maxToolCalls+1, got.Body)
		}
		if got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"again"}`); got.Code != http.StatusNotFound {
			t.Fatalf("failed session still available: %d", got.Code)
		}
	})
}

func TestRejectsUnsafeTool(t *testing.T) {
	for _, toolName := range []string{"sim_get_kubeconfig", "sim_import_bundles", "sim_start_version", "unknown"} {
		t.Run(toolName, func(t *testing.T) {
			_, userA, _ := testManager(t, toolName)
			id := createSession(t, userA)
			got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"hello"}`)
			if !strings.Contains(got.Body.String(), "Tool request rejected") {
				t.Fatalf("unsafe tool not rejected: %s", got.Body)
			}

			if got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"again"}`); got.Code != http.StatusNotFound {
				t.Fatalf("failed session still available: %d", got.Code)
			}
		})
	}
}

func TestToolErrorsAreReported(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	_, userA, _ := testManager(t, "sim_diagnostics_overview")
	id := createSession(t, userA)
	got := request(userA, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"private prompt"}`)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"type":"done"`) {
		t.Fatalf("tool error handling: %d %s", got.Code, got.Body)
	}
	if !strings.Contains(got.Body.String(), `"type":"evidence"`) || !strings.Contains(got.Body.String(), `"error":true`) {
		t.Fatalf("tool failure not marked in evidence: %s", got.Body)
	}
	if !strings.Contains(logs.String(), "chat failure: diagnostic tool") || strings.Contains(logs.String(), "private prompt") || strings.Contains(logs.String(), "No workspaces.") {
		t.Fatalf("unexpected failure event: %q", logs.String())
	}
}
