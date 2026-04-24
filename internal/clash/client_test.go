package clash

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGroupsFiltersSelectableGroupsAndSendsAuth(t *testing.T) {
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]any{
			"Proxy": map[string]any{"type": "Selector", "now": "a", "all": []string{"a", "b"}},
			"One":   map[string]any{"type": "Selector", "now": "a", "all": []string{"a"}},
			"Node":  map[string]any{"type": "Shadowsocks", "now": "", "all": []string{}},
		}})
	}))
	defer server.Close()

	groups, err := New(server.URL, "secret", server.Client()).Groups(context.Background())
	if err != nil {
		t.Fatalf("Groups: %v", err)
	}
	if auth != "Bearer secret" {
		t.Fatalf("auth = %q", auth)
	}
	if len(groups) != 1 || groups[0].Name != "Proxy" || len(groups[0].Options) != 2 {
		t.Fatalf("groups = %#v", groups)
	}
}

func TestGroupAndSelect(t *testing.T) {
	var selected string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proxies/Proxy":
			json.NewEncoder(w).Encode(map[string]any{"type": "Selector", "now": "a", "all": []string{"a", "b"}})
		case r.Method == http.MethodPut && r.URL.Path == "/proxies/Proxy":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			selected = body["name"]
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := New(server.URL, "", server.Client())
	group, err := client.Group(context.Background(), "Proxy")
	if err != nil {
		t.Fatalf("Group: %v", err)
	}
	if group.Now != "a" || len(group.Options) != 2 {
		t.Fatalf("group = %#v", group)
	}
	if err := client.Select(context.Background(), "Proxy", "b"); err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selected != "b" {
		t.Fatalf("selected = %q", selected)
	}
}

func TestMissingGroupMentionsName(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	_, err := New(server.URL, "", server.Client()).Group(context.Background(), "Missing")
	if err == nil || !strings.Contains(err.Error(), "Missing") {
		t.Fatalf("err = %v", err)
	}
}

func TestUnixSocketController(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "mihomo.sock")
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatalf("Listen unix: %v", err)
	}
	defer os.Remove(socketPath)
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxies" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"proxies": map[string]any{
			"AI": map[string]any{"type": "Selector", "now": "a", "all": []string{"a", "b"}},
		}})
	})}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())

	groups, err := New("unix://"+socketPath, "", nil).Groups(context.Background())
	if err != nil {
		t.Fatalf("Groups: %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "AI" {
		t.Fatalf("groups = %#v", groups)
	}
}
