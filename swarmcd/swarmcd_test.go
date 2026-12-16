package swarmcd

import (
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/m-adawi/swarm-cd/util"
)

// brokenStack returns a stack whose update always fails (its repo has no worktree).
func brokenStack(t *testing.T, name string) *swarmStack {
	t.Helper()
	bare, err := git.PlainInit(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	repo := &stackRepo{name: name, lock: &sync.Mutex{}, gitRepoObject: bare}
	stackStatus[name] = &StackStatus{}
	return newSwarmStack(name, repo, "main", "compose.yaml", nil, "", false, nil)
}

func TestGetStackStatus(t *testing.T) {
	isolate(t, &util.Config{})
	stackStatus["web"] = &StackStatus{Revision: "abc"}

	got := GetStackStatus()
	if len(got) != 1 || got["web"].Revision != "abc" {
		t.Errorf("GetStackStatus() = %v", got)
	}
	got["web"] = StackStatus{Revision: "changed"}
	if stackStatus["web"].Revision != "abc" {
		t.Error("GetStackStatus() returned the live status instead of a copy")
	}
}

func TestUpdateStackThreadSuccess(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	startFakeDocker(t, true)
	stack, head := newDemoStack(t)
	stackStatus["demo"] = &StackStatus{Error: "previous failure", RepoURL: "url"}

	updateStackThread(stack)

	got := *stackStatus["demo"]
	if got.Error != "" || got.Revision != head || got.DesiredRevision != head || got.SyncStatus != SyncStatusSynced || got.LastSynced.IsZero() {
		t.Errorf("status = %+v, want revision %s, synced and no error", got, head)
	}
	if history := stackStates["demo"].History; len(history) != 1 || history[0].Trigger != TriggerAuto || history[0].Message != "update" {
		t.Errorf("history = %+v, want one auto deployment", history)
	}
	if !stack.repo.lock.TryLock() {
		t.Error("repo lock not released")
	}
}

func TestUpdateStackThreadFailure(t *testing.T) {
	isolate(t, &util.Config{})
	stack := brokenStack(t, "web")
	stackStatus["web"].Revision = "keep-me"

	updateStackThread(stack)

	if got := stackStatus["web"]; !strings.Contains(got.Error, "could not get web repo worktree") || got.Revision != "keep-me" {
		t.Errorf("status = %+v, want worktree error and unchanged revision", got)
	}
	if !stack.repo.lock.TryLock() {
		t.Error("repo lock not released")
	}
}

func TestWorker(t *testing.T) {
	isolate(t, &util.Config{})
	queue := make(chan *swarmStack, 2)
	queue <- brokenStack(t, "one")
	queue <- brokenStack(t, "two")
	close(queue)
	var wg sync.WaitGroup
	wg.Add(2)

	worker(queue, &wg)
	wg.Wait()

	for name, status := range stackStatus {
		if status.Error == "" {
			t.Errorf("stack %s was not processed", name)
		}
	}
}

// blockingWriter reports when a log line containing marker is written, then
// blocks that write forever, parking Run before its next iteration.
type blockingWriter struct {
	marker  string
	reached chan struct{}
}

func (w *blockingWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.marker) {
		close(w.reached)
		select {}
	}
	return len(p), nil
}

func TestRunUpdatesEveryStackWithWorkerPool(t *testing.T) {
	isolate(t, &util.Config{Concurrency: 2, UpdateInterval: 3600})
	for _, name := range []string{"one", "two", "three"} {
		stacks = append(stacks, brokenStack(t, name))
	}
	writer := &blockingWriter{marker: "waiting for the update interval", reached: make(chan struct{})}
	logger = slog.New(slog.NewTextHandler(writer, nil))

	go Run() // never returns: parks in the logger after the first cycle

	select {
	case <-writer.reached:
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not finish its first update cycle")
	}
	for name, status := range stackStatus {
		if !strings.Contains(status.Error, "worktree") {
			t.Errorf("stack %s status = %+v, want worktree error", name, status)
		}
	}
}

// managedDemoStack registers the demo stack the way Init does.
func managedDemoStack(t *testing.T) (*swarmStack, string) {
	t.Helper()
	stack, head := newDemoStack(t)
	stacks = []*swarmStack{stack}
	stackStatus["demo"] = &StackStatus{AutoSync: true, SyncStatus: SyncStatusUnknown}
	return stack, head
}

func TestAutoSyncOffRefreshesWithoutDeploying(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	docker := startFakeDocker(t, true)
	stack, head := managedDemoStack(t)
	if err := SetAutoSync("demo", false); err != nil {
		t.Fatal(err)
	}

	updateStackThread(stack)

	if names := docker.serviceNames(); len(names) != 0 {
		t.Errorf("deployed %v with auto-sync off", names)
	}
	got := GetStackStatus()["demo"]
	if got.AutoSync || got.DesiredRevision != head || got.SyncStatus != SyncStatusOutOfSync {
		t.Errorf("status = %+v, want auto-sync off, desired %s, out of sync", got, head)
	}
}

func lastImage(docker *fakeDocker) string {
	docker.mu.Lock()
	defer docker.mu.Unlock()
	return docker.services[len(docker.services)-1].TaskTemplate.ContainerSpec.Image
}

func TestSyncRollbackAndDelete(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	docker := startFakeDocker(t, true)
	stack, first := managedDemoStack(t)

	if err := Sync("demo", "alice"); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	second := commitFiles(t, stack.repo.url, map[string]string{"stack/values.yaml": "tag: \"1.28\"\n"})
	if err := Sync("demo", "alice"); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if got := lastImage(docker); got != "nginx:1.28" {
		t.Fatalf("image after sync = %s, want nginx:1.28", got)
	}

	if err := Rollback("demo", first, "bob"); err != nil {
		t.Fatalf("Rollback() error = %v", err)
	}
	if got := lastImage(docker); got != "nginx:1.27" {
		t.Errorf("image after rollback = %s, want nginx:1.27", got)
	}
	status := GetStackStatus()["demo"]
	if status.AutoSync || status.Revision != first || status.DesiredRevision != second || status.SyncStatus != SyncStatusOutOfSync {
		t.Errorf("status after rollback = %+v", status)
	}
	diff, err := GetDiff("demo")
	if err != nil || diff.DeployedRevision != first || diff.DesiredRevision != second ||
		!slices.Contains(diff.Lines, "-    image: nginx:1.27") || !slices.Contains(diff.Lines, "+    image: nginx:1.28") {
		t.Errorf("GetDiff() = %+v, %v", diff, err)
	}

	if err := Delete("demo", "carol"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if len(docker.removed) == 0 {
		t.Error("Delete() removed nothing")
	}
	if status := GetStackStatus()["demo"]; status.Revision != "" || status.SyncStatus != SyncStatusOutOfSync {
		t.Errorf("status after delete = %+v", status)
	}

	history, err := History("demo")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range history {
		got = append(got, d.Trigger+" "+d.User+" "+d.Revision)
		if d.Manifest != "" {
			t.Errorf("History() includes manifests")
		}
	}
	want := []string{"delete carol ", "rollback bob " + first, "sync alice " + second, "sync alice " + first}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("History() = %q, want %q", got, want)
	}

	if err := SetAutoSync("demo", true); err != nil || !GetStackStatus()["demo"].AutoSync {
		t.Errorf("SetAutoSync(true) = %v, status %+v", err, GetStackStatus()["demo"])
	}
}

func TestActionErrors(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	startFakeDocker(t, true)
	managedDemoStack(t)

	if err := Rollback("demo", "deadbeef", "bob"); !errors.Is(err, ErrBadRequest) {
		t.Errorf("Rollback() to unknown revision: error = %v, want ErrBadRequest", err)
	}
	for name, action := range map[string]func() error{
		"Refresh":     func() error { return Refresh("missing") },
		"Sync":        func() error { return Sync("missing", "") },
		"Rollback":    func() error { return Rollback("missing", "a", "") },
		"Delete":      func() error { return Delete("missing", "") },
		"SetAutoSync": func() error { return SetAutoSync("missing", true) },
		"History":     func() error { _, err := History("missing"); return err },
		"GetDiff":     func() error { _, err := GetDiff("missing"); return err },
	} {
		if err := action(); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s() of unknown stack: error = %v, want ErrNotFound", name, err)
		}
	}
	if err := Refresh("demo"); err != nil {
		t.Errorf("Refresh() error = %v", err)
	}
}
