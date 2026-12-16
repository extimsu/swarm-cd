// Package e2e builds the swarm-cd binary and runs it as a user would.
// cmd/main.go loads configuration in init() and calls os.Exit, so it can only
// be exercised from outside the process.
package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"golang.org/x/crypto/bcrypt"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "swarm-cd-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, "swarm-cd")
	build := exec.Command("go", "build", "-o", binary, "../cmd")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "building swarm-cd:", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// writeConfigs creates a configuration directory holding files.
func writeConfigs(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func command(configsPath string) *exec.Cmd {
	cmd := exec.Command(binary)
	cmd.Env = append(os.Environ(),
		"CONFIGS_PATH="+configsPath,
		"DOCKER_HOST=tcp://127.0.0.1:1", // nothing listens there: deploys fail fast
		"DOCKER_CONTEXT=",
	)
	return cmd
}

func runToExit(t *testing.T, configsPath string) (string, int) {
	t.Helper()
	cmd := command(configsPath)
	// a hung process is killed and reports exit code -1
	timer := time.AfterFunc(30*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	out, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("swarm-cd exited cleanly or failed to start: %v\n%s", err, out)
	}
	return string(out), exitErr.ExitCode()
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

func TestExitsWhenConfigCannotBeLoaded(t *testing.T) {
	out, code := runToExit(t, writeConfigs(t, nil))
	if code != 1 || !strings.Contains(out, "could not read repos file") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

func TestExitsWhenStackReferencesUnknownRepo(t *testing.T) {
	out, code := runToExit(t, writeConfigs(t, map[string]string{
		"repos.yaml":  "",
		"stacks.yaml": "web:\n  repo: missing\n",
	}))
	if code != 1 || !strings.Contains(out, "error initializing web stack, no such repo: missing") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

func TestExitsWhenAddressIsTaken(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	out, code := runToExit(t, writeConfigs(t, map[string]string{
		"config.yaml": "address: " + listener.Addr().String() + "\nrepos_path: " + t.TempDir() + "\n",
		"repos.yaml":  "",
		"stacks.yaml": "",
	}))
	if code != 1 || !strings.Contains(out, "router run") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

// newRemote creates a git repository with a compose file on its main branch.
func newRemote(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInitWithOptions(dir, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	workTree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workTree.Add("compose.yaml"); err != nil {
		t.Fatal(err)
	}
	_, err = workTree.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "test@example.com", When: time.Now()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestClonesRepoRunsUpdateLoopAndReportsStatus(t *testing.T) {
	remote := newRemote(t)
	address := freeAddress(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	cmd := command(writeConfigs(t, map[string]string{
		"config.yaml": fmt.Sprintf("address: %s\nrepos_path: %s\nusers:\n  ops:\n    password_hash: %q\n    role: admin\n",
			address, t.TempDir(), hash),
		"repos.yaml":  "app:\n  url: " + remote + "\n",
		"stacks.yaml": "web:\n  repo: app\n  branch: main\n  compose_file: compose.yaml\n",
	}))
	var output strings.Builder
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	// No Docker daemon is reachable, so the first update cycle ends in a deploy error.
	deadline := time.Now().Add(30 * time.Second)
	for {
		stacks, err := getStacks(address)
		if err == nil && len(stacks) == 1 && stacks[0]["Error"] != "" {
			want := map[string]any{"Name": "web", "RepoURL": remote, "AutoSync": true, "Health": "Unknown", "SyncStatus": "OutOfSync"}
			for key, value := range want {
				if stacks[0][key] != value {
					t.Errorf("stack %s = %v, want %v", key, stacks[0][key], value)
				}
			}
			if !strings.Contains(stacks[0]["Error"].(string), "could not deploy stack web") {
				t.Errorf("stack error = %q, want deploy error", stacks[0]["Error"])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stack status never reported (last: %v, %v); output:\n%s", stacks, err, output.String())
		}
		time.Sleep(100 * time.Millisecond)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/ui" {
		t.Errorf("GET / = %d to %q, want 302 to /ui", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func getStacks(address string) ([]map[string]any, error) {
	req, err := http.NewRequest(http.MethodGet, "http://"+address+"/stacks", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("ops", "secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /stacks = %d", resp.StatusCode)
	}
	var stacks []map[string]any
	return stacks, json.NewDecoder(resp.Body).Decode(&stacks)
}
