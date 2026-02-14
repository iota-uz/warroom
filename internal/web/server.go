package web

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const version = "0.1.0"

// Options configures the web server.
type Options struct {
	Port        int
	CheapMode   bool
	PresetID    string
	NoDiscovery bool
}

// Serve starts the HTTP server with REST + WebSocket + static file serving.
func Serve(opts Options) error {
	mux := http.NewServeMux()

	// REST API
	mux.HandleFunc("GET /api/v1/health", handleHealth)
	mux.HandleFunc("GET /api/v1/config", handleConfig)
	mux.HandleFunc("GET /api/v1/sessions", handleSessions)
	mux.HandleFunc("GET /api/v1/sessions/{id}", handleSession)

	// WebSocket
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handleWS(w, r, opts)
	})

	// Static files: embedded (prod) or Vite proxy (dev)
	staticFS := embeddedFS()
	devMode := staticFS == nil
	if !devMode {
		mux.Handle("/", spaHandler(staticFS))
	} else {
		proxy, cleanup, err := viteProxy()
		if err != nil {
			return fmt.Errorf("vite proxy: %w", err)
		}
		if cleanup != nil {
			defer cleanup()
		}
		mux.Handle("/", proxy)
	}

	var handler http.Handler = mux
	if devMode {
		handler = withCORS(mux)
	}

	addr := fmt.Sprintf(":%d", opts.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Resolve actual port (useful if port was 0).
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	log.Printf("War Room web server listening on http://localhost:%d", ln.Addr().(*net.TCPAddr).Port)
	return srv.Serve(ln)
}

// embeddedFS returns the embedded static FS, or nil if not available (dev mode).
// Implemented via build tags in embed.go / embed_dev.go.
func embeddedFS() fs.FS {
	return getEmbeddedFS()
}

// spaHandler serves static files from fsys, falling back to index.html for
// paths that don't match a real file. This allows client-side routing to work
// in production (embedded) mode.
func spaHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try to open the requested path as a file.
		path := r.URL.Path
		if path == "/" {
			fileServer.ServeHTTP(w, r)
			return
		}
		// Strip leading slash for fs.Open.
		name := strings.TrimPrefix(path, "/")
		f, err := fsys.Open(name)
		if err != nil {
			// File doesn't exist — serve index.html for client-side routing.
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		_ = f.Close()
		fileServer.ServeHTTP(w, r)
	})
}

// withCORS wraps a handler with permissive CORS headers for development.
func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
