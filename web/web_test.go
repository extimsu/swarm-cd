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
	"github.com/m-adawi/swarm-cd/util"
	"golang.org/x/crypto/bcrypt"
)

// withAuth configures an admin and a readonly user, both with password "secret".
func withAuth(t *testing.T) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	original, originalDelay := util.Configs, failureDelay
	t.Cleanup(func() { util.Configs, failureDelay = original, originalDelay })
	failureDelay = 0
	util.Configs = util.Config{
		ReposPath: t.TempDir(),
		Users: map[string]*util.UserConfig{
			"admin":  {PasswordHash: string(hash), Role: util.RoleAdmin},
			"viewer": {PasswordHash: string(hash), Role: util.RoleReadonly},
		},
	}
	if err := setupAuth(&util.Configs); err != nil {
		t.Fatal(err)
	}
}

type request struct {
	method, target, body, contentType, user string
	cookie                                  *http.Cookie
}

func (r request) serve(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(r.method, r.target, strings.NewReader(r.body))
	if r.contentType != "" {
		req.Header.Set("Content-Type", r.contentType)
	}
	if r.user != "" {
		req.SetBasicAuth(r.user, "secret")
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func serve(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	return request{method: method, target: target}.serve(t)
}

func TestGetStacksSortedByName(t *testing.T) {
	withAuth(t)
	original := stackStatuses
	t.Cleanup(func() { stackStatuses = original })
	stackStatuses = func() map[string]swarmcd.StackStatus {
		return map[string]swarmcd.StackStatus{
			"zeta":  {Revision: "bbbbbbbb", RepoURL: "https://example.com/z.git", AutoSync: true, SyncStatus: swarmcd.SyncStatusSynced},
			"alpha": {Error: "boom", Revision: "aaaaaaaa", RepoURL: "https://example.com/a.git", SyncStatus: swarmcd.SyncStatusUnknown},
		}
	}

	rec := request{method: http.MethodGet, target: "/stacks", user: "viewer"}.serve(t)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	if len(got) != 2 || got[0]["Name"] != "alpha" || got[1]["Name"] != "zeta" {
		t.Fatalf("GET /stacks = %v, want alpha then zeta", got)
	}
	// without a docker connection the health is unknown
	want := map[string]any{
		"Name": "alpha", "Error": "boom", "Revision": "aaaaaaaa", "RepoURL": "https://example.com/a.git",
		"DesiredRevision": "", "SyncStatus": "Unknown", "AutoSync": false, "LastSynced": "0001-01-01T00:00:00Z", "Health": "Unknown",
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("GET /stacks[0] = %v, want %v", got[0], want)
	}
}

func TestRoutesRequireAuthentication(t *testing.T) {
	withAuth(t)
	for _, target := range []string{"/me", "/stacks", "/stacks/web/history", "/stacks/web/logs"} {
		if rec := serve(t, http.MethodGet, target); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without credentials = %d, want 401", target, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.SetBasicAuth("admin", "wrong")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me with a wrong password = %d, want 401", rec.Code)
	}
}

func sessionFrom(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie
		}
	}
	t.Fatalf("no session cookie in %v", rec.Header())
	return nil
}

func TestLoginSession(t *testing.T) {
	withAuth(t)
	login := request{method: http.MethodPost, target: "/login", contentType: "application/json", body: `{"Username":"viewer","Password":"secret"}`}

	rec := login.serve(t)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /login = %d %s", rec.Code, rec.Body)
	}
	cookie := sessionFrom(t, rec)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Secure {
		t.Errorf("cookie = %+v, want HttpOnly, SameSite=Strict, not Secure over plain HTTP", cookie)
	}

	rec = request{method: http.MethodGet, target: "/me", cookie: cookie}.serve(t)
	if rec.Code != http.StatusOK || rec.Body.String() != `{"Role":"readonly","Username":"viewer"}` {
		t.Errorf("GET /me = %d %s", rec.Code, rec.Body)
	}

	tampered := *cookie
	tampered.Value = strings.Replace(cookie.Value, ".", ".9", 1)
	if rec := (request{method: http.MethodGet, target: "/me", cookie: &tampered}).serve(t); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me with a tampered cookie = %d, want 401", rec.Code)
	}

	// changing the password ends the session
	users["viewer"] = util.UserConfig{PasswordHash: users["admin"].PasswordHash + "x", Role: util.RoleReadonly}
	if rec := (request{method: http.MethodGet, target: "/me", cookie: cookie}).serve(t); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me after a password change = %d, want 401", rec.Code)
	}

	rec = serve(t, http.MethodPost, "/logout")
	if c := sessionFrom(t, rec); rec.Code != http.StatusNoContent || c.MaxAge >= 0 {
		t.Errorf("POST /logout = %d, cookie %+v, want it cleared", rec.Code, c)
	}
}

func TestLoginErrors(t *testing.T) {
	withAuth(t)
	tests := []struct {
		name, contentType, body string
		want                    int
	}{
		{"wrong password", "application/json", `{"Username":"admin","Password":"nope"}`, http.StatusUnauthorized},
		{"unknown user", "application/json", `{"Username":"ghost","Password":"secret"}`, http.StatusUnauthorized},
		{"form post", "application/x-www-form-urlencoded", "Username=admin&Password=secret", http.StatusUnsupportedMediaType},
		{"invalid JSON", "application/json", "{", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := request{method: http.MethodPost, target: "/login", contentType: tt.contentType, body: tt.body}.serve(t)
			if rec.Code != tt.want {
				t.Errorf("POST /login = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestActionsRequireAdminAndJSON(t *testing.T) {
	withAuth(t)
	tests := []struct {
		name string
		req  request
		want int
	}{
		{"readonly user", request{method: http.MethodPost, target: "/stacks/web/sync", contentType: "application/json", user: "viewer"}, http.StatusForbidden},
		{"readonly delete", request{method: http.MethodDelete, target: "/stacks/web", contentType: "application/json", user: "viewer"}, http.StatusForbidden},
		{"no JSON", request{method: http.MethodPost, target: "/stacks/web/sync", user: "admin"}, http.StatusUnsupportedMediaType},
		{"unknown stack", request{method: http.MethodPost, target: "/stacks/web/sync", contentType: "application/json", user: "admin"}, http.StatusNotFound},
		{"rollback without body", request{method: http.MethodPost, target: "/stacks/web/rollback", contentType: "application/json", user: "admin"}, http.StatusBadRequest},
		{"autosync without value", request{method: http.MethodPut, target: "/stacks/web/autosync", contentType: "application/json", body: "{}", user: "admin"}, http.StatusBadRequest},
		{"bad log tail", request{method: http.MethodGet, target: "/stacks/web/logs?tail=all", user: "viewer"}, http.StatusBadRequest},
		{"unknown stack history", request{method: http.MethodGet, target: "/stacks/web/history", user: "viewer"}, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := tt.req.serve(t); rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.req.method, tt.req.target, rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestGeneratesAdminWhenNoUsersAreConfigured(t *testing.T) {
	original := util.Configs
	t.Cleanup(func() { util.Configs = original })
	util.Configs = util.Config{ReposPath: filepath.Join(t.TempDir(), "repos")}

	if err := setupAuth(&util.Configs); err != nil {
		t.Fatalf("setupAuth() error = %v", err)
	}
	admin, ok := users["admin"]
	if !ok || admin.Role != util.RoleAdmin || len(users) != 1 {
		t.Fatalf("users = %v, want a generated admin", users)
	}
	file := filepath.Join(util.Configs.ReposPath, authFileName)
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("auth file = %v, %v, want mode 0600", info, err)
	}

	// a restart keeps the password and the session key
	key := sessionKey
	if err := setupAuth(&util.Configs); err != nil {
		t.Fatal(err)
	}
	if users["admin"].PasswordHash != admin.PasswordHash || string(sessionKey) != string(key) {
		t.Error("restart generated a new admin password or session key")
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
	withAuth(t)
	address := freeAddress(t)
	// RunServer only returns on failure; the server lives until the test binary exits.
	go func() { _ = RunServer(address) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get("http://" + address + "/stacks")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("GET /stacks = %d %s, want 401", resp.StatusCode, body)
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
	withAuth(t)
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
