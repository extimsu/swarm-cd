package swarmcd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/m-adawi/swarm-cd/util"
)

func TestNewStackRepoClones(t *testing.T) {
	remote := newRemote(t, map[string]string{"compose.yaml": "services: {}\n"})
	path := filepath.Join(t.TempDir(), "app")
	auth := &http.BasicAuth{Username: "u", Password: "p"}

	repo, err := newStackRepo("app", path, remote, auth)
	if err != nil {
		t.Fatalf("newStackRepo() error = %v", err)
	}
	if repo.name != "app" || repo.path != path || repo.url != remote || repo.auth != auth {
		t.Errorf("newStackRepo() = %+v", repo)
	}
	if repo.lock == nil || repo.gitRepoObject == nil {
		t.Error("newStackRepo() left lock or git repo unset")
	}
	if _, err := os.Stat(filepath.Join(path, "compose.yaml")); err != nil {
		t.Errorf("cloned file missing: %v", err)
	}
}

// A restart finds the repo already cloned and opens it instead.
func TestNewStackRepoOpensExistingClone(t *testing.T) {
	remote := newRemote(t, map[string]string{"compose.yaml": "services: {}\n"})
	path := filepath.Join(t.TempDir(), "app")
	if _, err := newStackRepo("app", path, remote, nil); err != nil {
		t.Fatal(err)
	}

	repo, err := newStackRepo("app", path, remote, nil)
	if err != nil {
		t.Fatalf("newStackRepo() on existing clone error = %v", err)
	}
	if repo.gitRepoObject == nil {
		t.Error("existing repo not opened")
	}
}

func TestNewStackRepoCloneErrors(t *testing.T) {
	t.Run("missing remote", func(t *testing.T) {
		_, err := newStackRepo("app", filepath.Join(t.TempDir(), "app"), filepath.Join(t.TempDir(), "nope"), nil)
		mustContain(t, err, "could not clone repo app")
	})
	t.Run("authentication required", func(t *testing.T) {
		_, err := newStackRepo("app", filepath.Join(t.TempDir(), "app"), unauthorizedServer(t), nil)
		mustContain(t, err, "could not clone repo app: authentication failed")
	})
}

func TestPullChangesUpToDate(t *testing.T) {
	isolate(t, &util.Config{})
	remote := newRemote(t, map[string]string{"compose.yaml": "v1\n"})
	head := commitFiles(t, remote, map[string]string{"compose.yaml": "v2\n"})
	repo := cloneRemote(t, remote)

	revision, err := repo.pullChanges("main")
	if err != nil {
		t.Fatalf("pullChanges() error = %v", err)
	}
	if revision != head {
		t.Errorf("pullChanges() = %q, want %q", revision, head)
	}
}

func TestPullChangesFetchesNewCommits(t *testing.T) {
	isolate(t, &util.Config{})
	remote := newRemote(t, map[string]string{"compose.yaml": "v1\n"})
	repo := cloneRemote(t, remote)
	head := commitFiles(t, remote, map[string]string{"compose.yaml": "v2\n"})

	revision, err := repo.pullChanges("main")
	if err != nil {
		t.Fatalf("pullChanges() error = %v", err)
	}
	if revision != head {
		t.Errorf("pullChanges() = %q, want %q", revision, head)
	}
	content, err := os.ReadFile(filepath.Join(repo.path, "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "v2\n" {
		t.Errorf("worktree content = %q, want v2", content)
	}
}

// Local edits (e.g. decrypted secrets from the last run) are discarded.
func TestPullChangesDiscardsLocalChanges(t *testing.T) {
	isolate(t, &util.Config{})
	remote := newRemote(t, map[string]string{"secret.yaml": "encrypted\n"})
	repo := cloneRemote(t, remote)
	if err := os.WriteFile(filepath.Join(repo.path, "secret.yaml"), []byte("decrypted\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.pullChanges("main"); err != nil {
		t.Fatalf("pullChanges() error = %v", err)
	}
	content, _ := os.ReadFile(filepath.Join(repo.path, "secret.yaml"))
	if string(content) != "encrypted\n" {
		t.Errorf("local change kept: %q", content)
	}
}

func TestPullChangesErrors(t *testing.T) {
	isolate(t, &util.Config{})

	t.Run("bare repo has no worktree", func(t *testing.T) {
		bare, err := git.PlainInit(t.TempDir(), true)
		if err != nil {
			t.Fatal(err)
		}
		repo := &stackRepo{name: "app", gitRepoObject: bare}
		_, err = repo.pullChanges("main")
		mustContain(t, err, "could not get app repo worktree")
	})

	t.Run("unknown branch", func(t *testing.T) {
		repo := cloneRemote(t, newRemote(t, map[string]string{"a": "a"}))
		_, err := repo.pullChanges("does-not-exist")
		mustContain(t, err, "could not checkout branch does-not-exist in app")
	})

	t.Run("remote gone", func(t *testing.T) {
		remote := newRemote(t, map[string]string{"a": "a"})
		repo := cloneRemote(t, remote)
		if err := os.RemoveAll(remote); err != nil {
			t.Fatal(err)
		}
		_, err := repo.pullChanges("main")
		mustContain(t, err, "could not pull main branch in app repo")
	})

	t.Run("authentication required", func(t *testing.T) {
		repo := cloneRemote(t, newRemote(t, map[string]string{"a": "a"}))
		if err := repo.gitRepoObject.DeleteRemote("origin"); err != nil {
			t.Fatal(err)
		}
		_, err := repo.gitRepoObject.CreateRemote(&gitconfig.RemoteConfig{Name: "origin", URLs: []string{unauthorizedServer(t)}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = repo.pullChanges("main")
		mustContain(t, err, "could not pull main branch in app repo: authentication failed")
	})
}
