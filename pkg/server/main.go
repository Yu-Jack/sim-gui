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
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/api"
	simmcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

//go:embed all:static
var content embed.FS

func Run(addr string, dataDir string, dev bool, runtimeName string) error {
	store, err := jsonstore.NewJSONStore(filepath.Join(dataDir, "data.json"))
	if err != nil {
		return err
	}
	log.Printf("Using data directory: %s", dataDir)

	// Initialize update checker with 1 hour interval
	upd := updater.NewUpdater("Yu-Jack", "sim-gui", "main", 1*time.Hour)
	upd.Start()
	defer upd.Stop()
	log.Println("Update checker started (checks every 1 hour)")

	svc, err := service.NewWithRuntime(store, dataDir, upd, runtimeName)
	if err != nil {
		return err
	}
	defer svc.Close()

	srv := api.NewServer(svc)
	mux := http.NewServeMux()
	srv.RegisterRoutes(mux)
	mux.Handle("/mcp", simmcp.NewHandler(svc))

	if !dev {
		if err := registerUIHandler(mux); err != nil {
			return err
		}
	}

	httpServer := &http.Server{
		Addr:    addr,
		Handler: enableCors(mux, dev),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		return err
	case <-ctx.Done():
		log.Println("Shutting down server...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errCh
	}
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
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Mcp-Session-Id")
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
