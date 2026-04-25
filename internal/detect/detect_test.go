package detect

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestControllerChoosesFirstWorkingCandidate(t *testing.T) {
	bad := httptest.NewServer(http.NotFoundHandler())
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]any{}})
	}))
	defer good.Close()

	got, err := Controller(context.Background(), []string{bad.URL, good.URL})
	if err != nil {
		t.Fatalf("Controller: %v", err)
	}
	if got != good.URL {
		t.Fatalf("got %q, want %q", got, good.URL)
	}
}

func TestControllerSupportsUnixSocketCandidate(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "mihomo.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer os.Remove(socketPath)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]any{}})
	})}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())

	candidate := "unix://" + socketPath
	got, err := Controller(context.Background(), []string{candidate})
	if err != nil {
		t.Fatalf("Controller: %v", err)
	}
	if got != candidate {
		t.Fatalf("got %q, want %q", got, candidate)
	}
}

func TestProxyChoosesFirstWorkingCandidate(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	goodProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := http.DefaultTransport.RoundTrip(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		w.WriteHeader(res.StatusCode)
	}))
	defer goodProxy.Close()

	got, err := Proxy(context.Background(), []string{"http://127.0.0.1:1", goodProxy.URL}, target.URL)
	if err != nil {
		t.Fatalf("Proxy: %v", err)
	}
	if got != goodProxy.URL {
		t.Fatalf("got %q, want %q", got, goodProxy.URL)
	}
}

func TestProxyFallsBackToOpenLocalPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer listener.Close()
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			conn.Close()
		}
	}()

	candidate := "http://" + listener.Addr().String()
	got, err := Proxy(context.Background(), []string{candidate}, "http://127.0.0.1:1/unreachable")
	if err != nil {
		t.Fatalf("Proxy: %v", err)
	}
	if got != candidate {
		t.Fatalf("got %q, want %q", got, candidate)
	}
}
