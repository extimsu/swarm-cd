package swarmcd

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/api/types/events"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/m-adawi/swarm-cd/util"
)

// isolate gives the test fresh package-level state and restores the old state afterwards.
func isolate(t *testing.T, cfg *util.Config) {
	t.Helper()
	oldConfig, oldRepos, oldStacks, oldStatus, oldCli, oldLogger := config, repos, stacks, stackStatus, dockerCli, logger
	oldStates, oldManifests, oldStatePath := stackStates, desiredManifests, statePath
	t.Cleanup(func() {
		config, repos, stacks, stackStatus, dockerCli, logger = oldConfig, oldRepos, oldStacks, oldStatus, oldCli, oldLogger
		stackStates, desiredManifests, statePath = oldStates, oldManifests, oldStatePath
	})
	config = cfg
	repos = map[string]*stackRepo{}
	stacks = nil
	stackStatus = map[string]*StackStatus{}
	stackStates = map[string]*stackState{}
	desiredManifests = map[string]string{}
	statePath = ""
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))
}

// updateStack pulls, renders and deploys a stack, like one pass of the update loop.
func updateStack(s *swarmStack) (string, error) {
	revision, manifest, err := s.refresh()
	if err != nil {
		return "", err
	}
	return revision, s.deployManifest(manifest)
}

// newRemote creates a git repository whose main branch holds files and returns its path.
func newRemote(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	_, err := git.PlainInitWithOptions(dir, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")},
	})
	if err != nil {
		t.Fatal(err)
	}
	commitFiles(t, dir, files)
	return dir
}

// commitFiles writes files into the repository at dir, commits them and returns the short hash.
func commitFiles(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	workTree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := workTree.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := workTree.Commit("update", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@example.com", When: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return hash.String()[:8]
}

// cloneRemote clones remote into a temp dir as a stackRepo named "app".
func cloneRemote(t *testing.T, remote string) *stackRepo {
	t.Helper()
	repo, err := newStackRepo("app", filepath.Join(t.TempDir(), "app"), remote, nil)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

// unauthorizedServer answers every request with 401, like a private git host without credentials.
func unauthorizedServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/private.git"
}

// fakeDocker is the subset of the Docker Engine API that `docker stack deploy`
// and `docker stack rm` and the cluster views use.
type fakeDocker struct {
	manager bool

	mu       sync.Mutex
	services []swarm.ServiceSpec
	secrets  []swarm.SecretSpec
	configs  []swarm.ConfigSpec
	removed  []string

	// served to the cluster views
	listed []swarm.Service
	tasks  []swarm.Task
	nodes  []swarm.Node
	events []events.Message
	logs   string
}

// startFakeDocker serves the fake API and points the package docker CLI at it.
func startFakeDocker(t *testing.T, manager bool) *fakeDocker {
	t.Helper()
	fake := &fakeDocker{manager: manager}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	t.Setenv("DOCKER_HOST", "tcp://"+srv.Listener.Addr().String())
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_TLS_VERIFY", "")
	t.Setenv("DOCKER_API_VERSION", "")
	if err := initDockerCli(); err != nil {
		t.Fatal(err)
	}
	return fake
}

var apiVersionPrefix = regexp.MustCompile(`^/v[0-9.]+`)

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := apiVersionPrefix.ReplaceAllString(r.URL.Path, "")
	w.Header().Set("Api-Version", "1.45")
	w.Header().Set("Content-Type", "application/json")

	f.mu.Lock()
	defer f.mu.Unlock()
	var target any
	switch {
	case path == "/_ping":
		_, _ = w.Write([]byte("OK"))
		return
	case path == "/info":
		fmt.Fprintf(w, `{"Swarm":{"LocalNodeState":"active","ControlAvailable":%t}}`, f.manager)
		return
	// stack deploy resolves secrets and configs by name after creating them
	case r.Method == http.MethodGet && path == "/secrets":
		writeObjects(w, f.secrets)
		return
	case r.Method == http.MethodGet && path == "/configs":
		writeObjects(w, f.configs)
		return
	case r.Method == http.MethodGet && path == "/services":
		args, err := filters.FromJSON(r.URL.Query().Get("filters"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		listed := []swarm.Service{}
		for _, service := range f.listed {
			if args.MatchKVList("label", service.Spec.Labels) {
				listed = append(listed, service)
			}
		}
		_ = json.NewEncoder(w).Encode(listed)
		return
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/logs"):
		w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
		_, _ = stdcopy.NewStdWriter(w, stdcopy.Stdout).Write([]byte(f.logs))
		return
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/services/"):
		for _, service := range f.listed {
			if path == "/services/"+service.ID {
				_ = json.NewEncoder(w).Encode(service)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"no such service"}`))
		return
	case r.Method == http.MethodGet && path == "/tasks":
		_ = json.NewEncoder(w).Encode(f.tasks)
		return
	case r.Method == http.MethodGet && path == "/nodes":
		_ = json.NewEncoder(w).Encode(f.nodes)
		return
	case r.Method == http.MethodGet && path == "/events":
		for _, event := range f.events {
			_ = json.NewEncoder(w).Encode(event)
		}
		return
	case r.Method == http.MethodGet && path == "/networks":
		_, _ = w.Write([]byte("[]"))
		return
	case r.Method == http.MethodDelete:
		f.removed = append(f.removed, path)
		w.WriteHeader(http.StatusNoContent)
		return
	case path == "/services/create":
		target = &f.services
	case path == "/secrets/create":
		target = &f.secrets
	case path == "/configs/create":
		target = &f.configs
	case path == "/networks/create":
		target = new([]map[string]any)
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
		return
	}
	if err := appendJSON(r.Body, target); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"ID":"fake-id","Id":"fake-id"}`))
}

// writeObjects lists created secrets or configs the way the Engine API does.
func writeObjects[T any](w io.Writer, specs []T) {
	objects := []map[string]any{}
	for i, spec := range specs {
		objects = append(objects, map[string]any{"ID": fmt.Sprintf("id-%d", i), "Spec": spec})
	}
	_ = json.NewEncoder(w).Encode(objects)
}

// appendJSON decodes one JSON value from body and appends it to the slice target points to.
func appendJSON(body io.Reader, target any) error {
	switch list := target.(type) {
	case *[]swarm.ServiceSpec:
		var spec swarm.ServiceSpec
		err := json.NewDecoder(body).Decode(&spec)
		*list = append(*list, spec)
		return err
	case *[]swarm.SecretSpec:
		var spec swarm.SecretSpec
		err := json.NewDecoder(body).Decode(&spec)
		*list = append(*list, spec)
		return err
	case *[]swarm.ConfigSpec:
		var spec swarm.ConfigSpec
		err := json.NewDecoder(body).Decode(&spec)
		*list = append(*list, spec)
		return err
	default:
		_, err := io.Copy(io.Discard, body)
		return err
	}
}

func (f *fakeDocker) serviceNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var names []string
	for _, s := range f.services {
		names = append(names, s.Name)
	}
	return names
}

func mustContain(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to contain %q", err, want)
	}
}
