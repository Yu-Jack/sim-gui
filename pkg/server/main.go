package server

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/chat"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
)

//go:embed all:static
var content embed.FS

func Run(addr string, dataDir string, dev bool, runtimeName string) error {
	log.Printf("Using data directory: %s", dataDir)
	authMode := strings.TrimSpace(os.Getenv("SIM_GUI_AUTH_MODE"))
	if authMode == "" {
		authMode = "local"
	}
	identity, err := newIdentityResolver(authMode, strings.TrimSpace(os.Getenv("SIM_GUI_OAUTH_AUTH_URL")),
		strings.EqualFold(strings.TrimSpace(os.Getenv("SIM_GUI_ALLOW_UNAUTHENTICATED_MCP")), "true"))
	if err != nil {
		return err
	}

	svc, err := service.NewWithRuntime(nil, dataDir, runtimeName)
	if err != nil {
		return err
	}
	defer svc.Close()
	identity.cacheRedis = svc.CacheRedis()

	state, err := newStateBackend(dataDir, runtimeName)
	if err != nil {
		return err
	}

	if state.uploads != nil {
		svc.UploadStates = state.uploads
		svc.UploadHolder = uploadHolderID()
	}

	users := &userHandlers{
		handlers: make(map[string]http.Handler), root: dataDir, base: svc, identity: identity,
		runtime: runtimeName, admin: adminhandler.NewHandler(dataDir, svc),
		shares: sharestore.NewStore(dataDir), openStore: state.openStore,
	}
	if state.shares != nil {
		users.shares = state.shares
	}
	if state.profiles != nil {
		users.profiles = state.profiles
		users.admin.SetProfileStore(state.profiles)
	}
	profiles := adminhandler.ProfileStore(adminhandler.NewFileProfiles(dataDir))
	if state.profiles != nil {
		profiles = state.profiles
	}
	identity.record = profiles.Record
	if state.workspaces != nil {
		users.admin.SetWorkspaceSource(state.workspaces)
	}
	users.admins = make(map[string]bool)
	for _, id := range strings.Split(os.Getenv("SIM_GUI_ADMIN_GITHUB_IDS"), ",") {
		id = strings.TrimSpace(id)
		if id != "" {
			users.admins["github-"+id] = true
		}
	}
	if runtimeName == "kubernetes" && strings.EqualFold(strings.TrimSpace(os.Getenv("SIM_GUI_AI_ENABLED")), "true") {
		users.chat = chat.NewSharedManager("ws://127.0.0.1:8765", svc.StateRedis())
		defer users.chat.Close()
	}
	handler, err := newHTTPHandler(users, dev)
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:    addr,
		Handler: handler,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var controllerErr <-chan error
	if state.controller != nil {
		result := make(chan error, 1)
		controllerErr = result
		go func() { result <- state.controller(ctx, svc.UploadHolder, users.reconcileUpload) }()
	}

	go func() {
		users.cleanupUploads()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				users.cleanupUploads()
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		displayAddr := addr
		if strings.HasPrefix(displayAddr, ":") {
			displayAddr = "localhost" + displayAddr
		}
		log.Printf("Server listening on http://%s", displayAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		stop()
		if controllerErr != nil {
			<-controllerErr
		}
		return err
	case err := <-controllerErr:
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if shutdownErr := httpServer.Shutdown(shutdownCtx); shutdownErr != nil {
			return errors.Join(err, shutdownErr)
		}
		return errors.Join(err, <-errCh)
	case <-ctx.Done():
		log.Println("Shutting down server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}
		err := <-errCh
		if controllerErr != nil {
			err = errors.Join(err, <-controllerErr)
		}
		return err
	}
}

func newHTTPHandler(users http.Handler, dev bool) (http.Handler, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/api/", users)
	mux.Handle("/mcp", users)
	if !dev {
		if err := registerUIHandler(mux); err != nil {
			return nil, err
		}
	}
	return enableCors(mux, dev), nil
}

func registerUIHandler(mux *http.ServeMux) error {
	// Serve UI
	assetsFS, err := fs.Sub(content, "static")
	if err != nil {
		return err
	}

	fileServer := http.FileServer(http.FS(assetsFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api") || strings.HasPrefix(r.URL.Path, "/mcp") {
			http.NotFound(w, r)
			return
		}

		// Check if the file exists in the assets
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}

		_, err := assetsFS.Open(path)
		if os.IsNotExist(err) {
			// Serve index.html for SPA routing
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}

		fileServer.ServeHTTP(w, r)
	})

	return nil
}

var allowedDevOrigins = map[string]bool{
	"http://localhost:5173": true,
	"http://127.0.0.1:5173": true,
	"http://localhost:8080": true,
	"http://127.0.0.1:8080": true,
}

func enableCors(next http.Handler, dev bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if dev && allowedDevOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Mcp-Session-Id, X-Chunk-SHA256")
		}

		// Handle preflight requests
		if r.Method == http.MethodOptions {
			if origin != "" && (!dev || !allowedDevOrigins[origin]) {
				http.Error(w, "CORS origin not allowed", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
