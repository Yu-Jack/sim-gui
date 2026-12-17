package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/gorilla/websocket"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redis/go-redis/v9"
)

const (
	idleTimeout  = 30 * time.Minute
	runTimeout   = 10 * time.Minute
	maxSessions  = 64
	maxPerUser   = 4
	maxPayload   = 1024 * 1024
	maxContext   = 20 * 1024 * 1024
	maxTurns     = 100
	maxToolCalls = 100
)

type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	creating map[string]int
	piURL    string
	shared   *sharedSessions
}

type session struct {
	id            string
	owner         string
	conn          *websocket.Conn
	client        *sdk.ClientSession
	tools         mcp.ChatToolPolicy
	timer         *time.Timer
	expires       time.Time
	busy          bool
	turns         int
	bytes         int
	evidenceCount int
	lockToken     string
}

type evidenceReference struct {
	ID           string   `json:"id"`
	Tool         string   `json:"tool"`
	Workspace    string   `json:"workspace,omitempty"`
	VersionID    string   `json:"versionID,omitempty"`
	VersionIDs   []string `json:"versionIDs,omitempty"`
	Namespace    string   `json:"namespace,omitempty"`
	VMName       string   `json:"vmName,omitempty"`
	PodName      string   `json:"podName,omitempty"`
	Node         string   `json:"node,omitempty"`
	ResourceType string   `json:"resourceType,omitempty"`
	ResourceName string   `json:"resourceName,omitempty"`
	Error        bool     `json:"error,omitempty"`
	Truncated    bool     `json:"truncated,omitempty"`
}

type wireMessage struct {
	Type      string             `json:"type"`
	Text      string             `json:"text,omitempty"`
	Message   string             `json:"message,omitempty"`
	ID        string             `json:"id,omitempty"`
	Name      string             `json:"name,omitempty"`
	Arguments json.RawMessage    `json:"arguments,omitempty"`
	Error     bool               `json:"error,omitempty"`
	Evidence  *evidenceReference `json:"evidence,omitempty"`
	History   json.RawMessage    `json:"history,omitempty"`
}

func NewManager(piURL string) *Manager {
	return &Manager{sessions: make(map[string]*session), creating: make(map[string]int), piURL: piURL}
}

func NewSharedManager(piURL string, state *redis.Client) *Manager {
	manager := NewManager(piURL)
	manager.shared = &sharedSessions{client: state}
	return manager
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id := range m.sessions {
		m.closeLocked(id)
	}
}

func (m *Manager) closeLocked(id string) {
	s := m.sessions[id]
	if s == nil {
		return
	}
	delete(m.sessions, id)
	if s.timer != nil {
		s.timer.Stop()
	}
	_ = s.conn.Close()
	_ = s.client.Close()
}

func (m *Manager) closeSession(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeLocked(id)
}

func (m *Manager) expireSession(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s != nil && !s.busy && !time.Now().Before(s.expires) {
		m.closeLocked(id)
	}
}

func (m *Manager) Register(mux *http.ServeMux, owner string, backend mcp.Backend) {
	mux.HandleFunc("POST /api/chat/sessions", func(w http.ResponseWriter, r *http.Request) {
		if m.shared != nil {
			m.createShared(w, r, owner, backend)
		} else {
			m.create(w, r, owner, backend)
		}
	})
	mux.HandleFunc("POST /api/chat/sessions/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		if m.shared != nil {
			m.promptShared(w, r, owner, backend)
		} else {
			m.prompt(w, r, owner)
		}
	})
	mux.HandleFunc("DELETE /api/chat/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if m.shared != nil {
			m.removeShared(w, r, owner)
		} else {
			m.remove(w, r, owner)
		}
	})
}

func requireJSON(w http.ResponseWriter, r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "application/json is required", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}

func (m *Manager) create(w http.ResponseWriter, r *http.Request, owner string, backend mcp.Backend) {
	if !requireJSON(w, r) {
		return
	}
	m.mu.Lock()
	total := len(m.sessions)
	count := m.creating[owner]
	for _, pending := range m.creating {
		total += pending
	}
	for _, existing := range m.sessions {
		if existing.owner == owner {
			count++
		}
	}
	if total >= maxSessions || count >= maxPerUser {
		m.mu.Unlock()
		http.Error(w, "too many chat sessions", http.StatusTooManyRequests)
		return
	}
	m.creating[owner]++
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.creating[owner]--
		if m.creating[owner] == 0 {
			delete(m.creating, owner)
		}
		m.mu.Unlock()
	}()
	s, err := m.openSession(r.Context(), owner, backend, nil)
	if err != nil {
		http.Error(w, "AI assistant could not initialize", http.StatusServiceUnavailable)
		if r.Context().Err() == nil {
			log.Printf("chat initialization: %v", err)
		}
		return
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		_ = s.conn.Close()
		_ = s.client.Close()
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		log.Printf("chat session ID: %v", err)
		return
	}
	s.id = hex.EncodeToString(random[:])
	m.mu.Lock()
	m.sessions[s.id] = s
	s.expires = time.Now().Add(idleTimeout)
	s.timer = time.AfterFunc(idleTimeout, func() { m.expireSession(s.id) })
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(map[string]string{"id": s.id}); err != nil {
		log.Printf("chat create response: %v", err)
		m.closeSession(s.id)
	}
}

func (m *Manager) openSession(parent context.Context, owner string, backend mcp.Backend, history json.RawMessage) (*session, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	mcpServer, chatTools := mcp.NewServerWithChatTools(backend)
	serverSession, err := mcpServer.Connect(ctx, serverTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("initialize diagnostic tools: %w", err)
	}
	client, err := sdk.NewClient(&sdk.Implementation{Name: "sim-gui-chat", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		_ = serverSession.Close()
		return nil, fmt.Errorf("initialize diagnostic client: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = client.Close()
			_ = serverSession.Close()
		}
	}()
	result, err := client.ListTools(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("load diagnostic tools: %w", err)
	}
	tools, err := chatTools.Select(result.Tools)
	if err != nil {
		return nil, fmt.Errorf("select diagnostic tools: %w", err)
	}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, m.piURL, nil)
	if err != nil {
		return nil, fmt.Errorf("connect sidecar: %w", err)
	}
	defer func() {
		if !keep {
			_ = conn.Close()
		}
	}()
	conn.SetReadLimit(maxContext + maxPayload)
	_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	init := map[string]any{"type": "init", "tools": tools}
	if len(history) > 0 {
		init["history"] = history
	}
	if err = conn.WriteJSON(init); err == nil {
		var reply wireMessage
		err = conn.ReadJSON(&reply)
		if err == nil && reply.Type != "ready" {
			err = fmt.Errorf("Pi initialization failed")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("initialize sidecar: %w", err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	keep = true
	return &session{owner: owner, conn: conn, client: client, tools: chatTools}, nil
}

func (m *Manager) remove(w http.ResponseWriter, r *http.Request, owner string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[r.PathValue("id")]
	if s == nil || s.owner != owner {
		http.NotFound(w, r)
		return
	}
	m.closeLocked(s.id)
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) prompt(w http.ResponseWriter, r *http.Request, owner string) {
	if !requireJSON(w, r) {
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		http.Error(w, "a valid message is required", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	s := m.sessions[r.PathValue("id")]
	if s == nil || s.owner != owner {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if s.busy {
		m.mu.Unlock()
		http.Error(w, "chat session is busy", http.StatusConflict)
		return
	}
	s.busy = true
	s.timer.Stop()
	m.mu.Unlock()
	success := false
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.sessions[s.id] != s {
			return
		}
		if !success {
			m.closeLocked(s.id)
			return
		}
		s.busy = false
		s.expires = time.Now().Add(idleTimeout)
		s.timer.Reset(idleTimeout)
	}()

	if s.turns >= maxTurns || s.bytes+len(body.Text) > maxContext {
		http.Error(w, "conversation limit reached; start a new conversation", http.StatusBadRequest)
		return
	}
	s.turns++
	s.bytes += len(body.Text)
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming is unavailable", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), runTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = s.conn.Close() })
	defer stop()
	_ = s.conn.SetReadDeadline(time.Now().Add(runTimeout))
	if err := s.conn.WriteJSON(wireMessage{Type: "prompt", Text: body.Text}); err != nil {
		http.Error(w, "AI assistant is unavailable", http.StatusServiceUnavailable)
		if r.Context().Err() == nil {
			log.Print("chat failure: sidecar disconnected")
		}
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher.Flush()
	for calls := 0; ; {
		var msg wireMessage
		if err := s.conn.ReadJSON(&msg); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				log.Print("chat failure: response timeout")
				writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "AI assistant timed out"})
			} else if ctx.Err() == nil {
				log.Print("chat failure: sidecar disconnected")
				writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "AI assistant disconnected"})
			}
			return
		}
		switch msg.Type {
		case "delta":
			s.bytes += len(msg.Text)
			if s.bytes > maxContext {
				writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Conversation limit reached; start a new conversation"})
				return
			}
			if !writeEvent(r.Context(), w, flusher, msg) {
				return
			}
		case "tool_call":
			calls++
			if calls > maxToolCalls || !s.tools.Allows(msg.Name) || len(msg.Arguments) > 16<<10 {
				if r.Context().Err() == nil {
					log.Print("chat failure: tool request rejected")
				}
				writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Tool request rejected"})
				return
			}
			if !writeEvent(r.Context(), w, flusher, wireMessage{Type: "tool", Name: msg.Name}) {
				return
			}
			s.evidenceCount++
			evidence := evidenceReference{ID: fmt.Sprintf("E%d", s.evidenceCount), Tool: msg.Name}
			var source struct {
				Workspace    string   `json:"workspace"`
				VersionID    string   `json:"versionID"`
				VersionIDs   []string `json:"versionIDs"`
				Namespace    string   `json:"namespace"`
				VMName       string   `json:"vmName"`
				PodName      string   `json:"podName"`
				Node         string   `json:"node"`
				ResourceType string   `json:"resourceType"`
				Name         string   `json:"name"`
			}
			if err := json.Unmarshal(msg.Arguments, &source); err == nil {
				evidence.Workspace, evidence.VersionID, evidence.VersionIDs = source.Workspace, source.VersionID, source.VersionIDs
				evidence.Namespace, evidence.VMName, evidence.PodName, evidence.Node = source.Namespace, source.VMName, source.PodName, source.Node
				evidence.ResourceType, evidence.ResourceName = source.ResourceType, source.Name
			}
			result, err := s.client.CallTool(ctx, &sdk.CallToolParams{Name: msg.Name, Arguments: msg.Arguments})
			reply := wireMessage{Type: "tool_result", ID: msg.ID}
			if err != nil {
				reply.Error, reply.Text = true, err.Error()
			} else {
				var parts []string
				for _, content := range result.Content {
					if text, ok := content.(*sdk.TextContent); ok {
						parts = append(parts, text.Text)
					}
				}
				reply.Text = strings.Join(parts, "\n")
				if result.IsError {
					reply.Error = true
					if reply.Text == "" {
						reply.Text = "Diagnostic tool failed"
					}
				}
				if len(reply.Text) > 128<<10 {
					reply.Text = reply.Text[:128<<10] + "\n[Result truncated]"
					evidence.Truncated = true
				}
			}
			evidence.Error = reply.Error
			if reply.Error && r.Context().Err() == nil {
				log.Print("chat failure: diagnostic tool")
			}
			if !writeEvent(r.Context(), w, flusher, wireMessage{Type: "evidence", Evidence: &evidence}) {
				return
			}
			reply.Text = fmt.Sprintf("[Evidence %s; tool: %s]\n%s", evidence.ID, evidence.Tool, reply.Text)
			s.bytes += len(reply.Text)
			if s.bytes > maxContext {
				writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Conversation limit reached; start a new conversation"})
				return
			}
			if err := s.conn.WriteJSON(reply); err != nil {
				if r.Context().Err() == nil {
					log.Print("chat failure: sidecar disconnected")
				}
				return
			}
		case "done":
			if m.shared != nil {
				if len(msg.History) == 0 || len(msg.History) > maxContext || !json.Valid(msg.History) {
					writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Invalid session history"})
					return
				}
				if err := m.shared.save(r.Context(), s, msg.History); err != nil {
					log.Printf("save chat session: %v", err)
					writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Could not save conversation"})
					return
				}
			}
			msg.History = nil
			if writeEvent(r.Context(), w, flusher, msg) {
				success = true
			}
			return
		case "error":
			if r.Context().Err() == nil {
				log.Print("chat failure: sidecar response")
			}
			writeEvent(r.Context(), w, flusher, msg)
			return
		default:
			if r.Context().Err() == nil {
				log.Print("chat failure: invalid sidecar response")
			}
			writeEvent(r.Context(), w, flusher, wireMessage{Type: "error", Message: "Invalid response from AI assistant"})
			return
		}
	}
}

func writeEvent(ctx context.Context, w io.Writer, flusher http.Flusher, value wireMessage) bool {
	data, err := json.Marshal(value)
	if err != nil {
		log.Printf("chat event: %v", err)
		return false
	}
	if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
		if ctx.Err() == nil {
			log.Print("chat failure: response interrupted")
		}
		return false
	}
	flusher.Flush()
	return true
}
