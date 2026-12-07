package web

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/m-adawi/swarm-cd/swarmcd"
)

func serve(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestGetStacksSortedByName(t *testing.T) {
	statuses := swarmcd.GetStackStatus()
	statuses["zeta"] = &swarmcd.StackStatus{Revision: "bbbbbbbb", RepoURL: "https://example.com/z.git"}
	statuses["alpha"] = &swarmcd.StackStatus{Error: "boom", Revision: "aaaaaaaa", RepoURL: "https://example.com/a.git"}
	t.Cleanup(func() {
		delete(statuses, "zeta")
		delete(statuses, "alpha")
	})

	rec := serve(t, http.MethodGet, "/stacks")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	var got []map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	want := []map[string]string{
		{"Name": "alpha", "Error": "boom", "Revision": "aaaaaaaa", "RepoURL": "https://example.com/a.git"},
		{"Name": "zeta", "Error": "", "Revision": "bbbbbbbb", "RepoURL": "https://example.com/z.git"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GET /stacks = %v, want %v", got, want)
	}
}

func TestRootRedirectsToUI(t *testing.T) {
	rec := serve(t, http.MethodGet, "/")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/ui" {
		t.Errorf("GET / = %d to %q, want 302 to /ui", rec.Code, rec.Header().Get("Location"))
	}
}

// The UI is served from ./ui relative to the working directory.
func TestServesUIFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ui", "index.html"), "<html>swarm-cd</html>")
	writeFile(t, filepath.Join(dir, "ui", "assets", "app.js"), "console.log('ui')")
	chdir(t, dir)

	tests := []struct {
		target   string
		wantCode int
		wantBody string
	}{
		{"/ui", http.StatusOK, "<html>swarm-cd</html>"},
		{"/assets/app.js", http.StatusOK, "console.log('ui')"},
		{"/assets/missing.js", http.StatusNotFound, ""},
		{"/nope", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			rec := serve(t, http.MethodGet, tt.target)
			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestRunServerServesRequests(t *testing.T) {
	address := freeAddress(t)
	// RunServer only returns on failure; the server lives until the test binary exits.
	go func() { _ = RunServer(address) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get("http://" + address + "/stacks")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /stacks = %d %s", resp.StatusCode, body)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never came up: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRunServerAddressInUse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	err = RunServer(listener.Addr().String())
	if err == nil || !strings.HasPrefix(err.Error(), "router run:") {
		t.Errorf("RunServer() error = %v, want router run error", err)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func writeFile(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// chdir is t.Chdir for Go 1.22, which CI uses.
func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}
