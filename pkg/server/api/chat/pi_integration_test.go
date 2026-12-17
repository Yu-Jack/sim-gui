package chat

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestPiIntegration(t *testing.T) {
	if os.Getenv("SIM_GUI_PI_INTEGRATION_TEST") != "1" {
		t.Skip("set SIM_GUI_PI_INTEGRATION_TEST=1 after building pi-agent")
	}
	requests := 0
	var followUp, resumed string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 2 {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read follow-up request: %v", err)
			}
			followUp = string(body)
		} else if requests == 3 {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read resumed request: %v", err)
			}
			resumed = string(body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if requests == 1 {
			fmt.Fprintln(w, `data: {"id":"example","object":"chat.completion.chunk","created":1,"model":"example","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"sim_list_workspaces","arguments":"{}"}}]},"finish_reason":null}]}`)
			fmt.Fprintln(w)
			fmt.Fprintln(w, `data: {"id":"example","object":"chat.completion.chunk","created":1,"model":"example","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`)
		} else {
			fmt.Fprintln(w, `data: {"id":"example","object":"chat.completion.chunk","created":1,"model":"example","choices":[{"index":0,"delta":{"role":"assistant","content":"No workspaces."},"finish_reason":null}]}`)
			fmt.Fprintln(w)
			fmt.Fprintln(w, `data: {"id":"example","object":"chat.completion.chunk","created":1,"model":"example","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
		}
		fmt.Fprint(w, "\ndata: [DONE]\n\n")
	}))
	defer model.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "node", filepath.Join("..", "..", "..", "..", "pi-agent", "dist", "server.js"))
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "PI_OFFLINE=1", "PI_MODEL=example", "PI_OLLAMA_URL=" + model.URL + "/v1"}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	ready := make(chan bool, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "Pi sidecar listening") {
				ready <- true
				return
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("Pi sidecar exited before becoming ready")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Pi sidecar did not become ready")
	}
	store, err := jsonstore.NewJSONStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	redisAddr := os.Getenv("SIM_GUI_TEST_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = miniredis.RunT(t).Addr()
	}
	clientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	clientB := redis.NewClient(&redis.Options{Addr: redisAddr})
	t.Cleanup(func() { _ = clientA.Close(); _ = clientB.Close() })
	manager := NewSharedManager("ws://127.0.0.1:8765", clientA)
	defer manager.Close()
	mux := http.NewServeMux()
	manager.Register(mux, "user-a", &service.Service{Store: store})
	id := createSession(t, mux)
	got := request(mux, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"List workspaces"}`)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "No workspaces.") || !strings.Contains(got.Body.String(), `"type":"done"`) {
		t.Fatalf("Pi integration: %d %s", got.Code, got.Body)
	}
	if requests != 2 {
		t.Fatalf("expected a model request and a tool follow-up, got %d", requests)
	}
	if !strings.Contains(got.Body.String(), `"type":"evidence"`) ||
		!strings.Contains(got.Body.String(), `"id":"E1"`) ||
		!strings.Contains(followUp, "[Evidence E1; tool: sim_list_workspaces]") {
		t.Fatal("tool evidence was not delivered to both the browser and the model")
	}
	manager.Close()
	other := NewSharedManager("ws://127.0.0.1:8765", clientB)
	defer other.Close()
	otherMux := http.NewServeMux()
	other.Register(otherMux, "user-a", &service.Service{Store: store})
	got = request(otherMux, http.MethodPost, "/api/chat/sessions/"+id+"/messages", `{"text":"Explain again"}`)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"type":"done"`) {
		t.Fatalf("Pi resumed: %d %s", got.Code, got.Body)
	}
	if requests != 3 || !strings.Contains(resumed, "List workspaces") ||
		!strings.Contains(resumed, "[Evidence E1; tool: sim_list_workspaces]") {
		t.Fatalf("conversation was not restored without replaying tools: requests=%d", requests)
	}
	if got := request(otherMux, http.MethodDelete, "/api/chat/sessions/"+id, ""); got.Code != http.StatusNoContent {
		t.Fatalf("delete resumed session: %d", got.Code)
	}
}
