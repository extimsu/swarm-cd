package swarmcd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/m-adawi/swarm-cd/util"
)

func TestCreateHTTPBasicAuth(t *testing.T) {
	passwordFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(passwordFile, []byte("  from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	missingFile := filepath.Join(t.TempDir(), "missing")

	tests := []struct {
		name    string
		repo    util.RepoConfig
		want    *http.BasicAuth
		wantErr string
	}{
		{name: "public repo", repo: util.RepoConfig{}, want: nil},
		{name: "password", repo: util.RepoConfig{Username: "bot", Password: "secret"}, want: &http.BasicAuth{Username: "bot", Password: "secret"}},
		{name: "password file is trimmed", repo: util.RepoConfig{Username: "bot", PasswordFile: passwordFile}, want: &http.BasicAuth{Username: "bot", Password: "from-file"}},
		{name: "password wins over file", repo: util.RepoConfig{Username: "bot", Password: "secret", PasswordFile: missingFile}, want: &http.BasicAuth{Username: "bot", Password: "secret"}},
		{name: "password without username", repo: util.RepoConfig{Password: "secret"}, wantErr: "you must set username for the repo app"},
		{name: "password file without username", repo: util.RepoConfig{PasswordFile: passwordFile}, wantErr: "you must set username for the repo app"},
		{name: "username without password", repo: util.RepoConfig{Username: "bot"}, wantErr: "you must set one of password or password_file properties for the repo app"},
		{name: "unreadable password file", repo: util.RepoConfig{Username: "bot", PasswordFile: missingFile}, wantErr: "could not read password file " + missingFile + " for repo app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := tt.repo
			isolate(t, &util.Config{RepoConfigs: map[string]*util.RepoConfig{"app": &repo}})

			got, err := createHTTPBasicAuth("app")
			if tt.wantErr != "" {
				mustContain(t, err, tt.wantErr)
				return
			}
			if err != nil {
				t.Fatalf("createHTTPBasicAuth() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("createHTTPBasicAuth() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestInitRepos(t *testing.T) {
	remote := newRemote(t, map[string]string{"compose.yaml": "services: {}\n"})
	reposPath := t.TempDir()
	isolate(t, &util.Config{
		ReposPath:   reposPath,
		RepoConfigs: map[string]*util.RepoConfig{"app": {Url: remote}},
	})

	if err := initRepos(); err != nil {
		t.Fatalf("initRepos() error = %v", err)
	}
	repo, ok := repos["app"]
	if !ok {
		t.Fatal("repo app not registered")
	}
	if repo.path != filepath.Join(reposPath, "app") || repo.url != remote {
		t.Errorf("repo = %+v", repo)
	}
}

func TestInitReposErrors(t *testing.T) {
	t.Run("invalid auth", func(t *testing.T) {
		isolate(t, &util.Config{
			ReposPath:   t.TempDir(),
			RepoConfigs: map[string]*util.RepoConfig{"app": {Url: "unused", Password: "secret"}},
		})
		mustContain(t, initRepos(), "you must set username for the repo app")
	})
	t.Run("clone failure", func(t *testing.T) {
		isolate(t, &util.Config{
			ReposPath:   t.TempDir(),
			RepoConfigs: map[string]*util.RepoConfig{"app": {Url: filepath.Join(t.TempDir(), "nope")}},
		})
		mustContain(t, initRepos(), "could not clone repo app")
	})
}

func TestInitStacks(t *testing.T) {
	pull := false
	isolate(t, &util.Config{
		SopsSecretsDiscovery: true,
		StackConfigs: map[string]*util.StackConfig{
			"web": {Repo: "app", Branch: "main", ComposeFile: "compose.yaml", SopsFiles: []string{"s.yaml"}, ValuesFile: "values.yaml", AlwaysPullContainers: &pull},
		},
	})
	repos["app"] = &stackRepo{name: "app", url: "https://example.com/app.git"}

	if err := initStacks(); err != nil {
		t.Fatalf("initStacks() error = %v", err)
	}
	want := &swarmStack{
		name: "web", repo: repos["app"], branch: "main", composePath: "compose.yaml",
		sopsFiles: []string{"s.yaml"}, valuesFile: "values.yaml", discoverSecrets: true, alwaysPullContainers: &pull,
	}
	if len(stacks) != 1 || !reflect.DeepEqual(stacks[0], want) {
		t.Errorf("stacks = %+v, want [%+v]", stacks, want)
	}
	if got := stackStatus["web"]; got == nil || *got != (StackStatus{RepoURL: "https://example.com/app.git", SyncStatus: SyncStatusUnknown, AutoSync: true}) {
		t.Errorf("stackStatus[web] = %+v", got)
	}
}

func TestInitStacksUnknownRepo(t *testing.T) {
	isolate(t, &util.Config{StackConfigs: map[string]*util.StackConfig{"web": {Repo: "missing"}}})
	mustContain(t, initStacks(), "error initializing web stack, no such repo: missing")
}

func TestInitDockerCli(t *testing.T) {
	isolate(t, &util.Config{})
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:2375")

	if err := initDockerCli(); err != nil {
		t.Fatalf("initDockerCli() error = %v", err)
	}
	if dockerCli == nil {
		t.Fatal("dockerCli not set")
	}
	if got := dockerCli.DockerEndpoint().Host; got != "tcp://127.0.0.1:2375" {
		t.Errorf("docker host = %q", got)
	}
}

func TestInit(t *testing.T) {
	remote := newRemote(t, map[string]string{"compose.yaml": "services: {}\n"})
	isolate(t, &util.Config{
		ReposPath:    t.TempDir(),
		RepoConfigs:  map[string]*util.RepoConfig{"app": {Url: remote}},
		StackConfigs: map[string]*util.StackConfig{"web": {Repo: "app", Branch: "main", ComposeFile: "compose.yaml"}},
	})
	startFakeDocker(t, true)
	dockerCli = nil

	if err := Init(); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	if repos["app"] == nil || len(stacks) != 1 || stackStatus["web"] == nil || dockerCli == nil {
		t.Errorf("Init() left state incomplete: repos=%v stacks=%v status=%v cli=%v", repos, stacks, stackStatus, dockerCli)
	}
}

func TestInitErrors(t *testing.T) {
	t.Run("repo failure", func(t *testing.T) {
		isolate(t, &util.Config{
			ReposPath:   t.TempDir(),
			RepoConfigs: map[string]*util.RepoConfig{"app": {Url: filepath.Join(t.TempDir(), "nope")}},
		})
		mustContain(t, Init(), "could not clone repo app")
	})
	t.Run("stack failure", func(t *testing.T) {
		isolate(t, &util.Config{StackConfigs: map[string]*util.StackConfig{"web": {Repo: "missing"}}})
		mustContain(t, Init(), "no such repo: missing")
	})
}
