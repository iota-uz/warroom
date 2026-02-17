package web

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"time"
)

const viteDevURL = "http://localhost:5173"

// viteProxy returns an HTTP handler that reverse-proxies to the Vite dev server,
// and a cleanup function. If Vite isn't already running, it spawns `npx vite`
// as a child process.
func viteProxy() (http.Handler, func(), error) {
	target, _ := url.Parse(viteDevURL)
	proxy := httputil.NewSingleHostReverseProxy(target)

	// Customize the director to preserve WebSocket upgrade headers (for HMR).
	origDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		origDirector(r)
		r.Host = target.Host
	}

	// Check if Vite is already running.
	if isViteRunning() {
		log.Printf("Vite dev server already running at %s", viteDevURL)
		return proxy, nil, nil
	}

	// Spawn Vite.
	cmd, err := spawnVite()
	if err != nil {
		return nil, nil, err
	}

	cleanup := func() {
		if cmd.Process != nil {
			log.Printf("Stopping Vite dev server (pid %d)", cmd.Process.Pid)
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}

	// Wait for Vite to become ready.
	if err := waitForVite(10 * time.Second); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("vite did not start: %w", err)
	}

	log.Printf("Vite dev server started at %s", viteDevURL)
	return proxy, cleanup, nil
}

// isViteRunning checks if Vite is responding on its dev port.
func isViteRunning() bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(viteDevURL)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// spawnVite starts the Vite dev server as a child process.
func spawnVite() (*exec.Cmd, error) {
	cmd := exec.Command("npx", "vite")
	cmd.Dir = "web"
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start vite: %w", err)
	}
	return cmd, nil
}

// waitForVite polls until the Vite dev server responds or the timeout expires.
func waitForVite(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if isViteRunning() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("vite not ready after %v", timeout)
}
