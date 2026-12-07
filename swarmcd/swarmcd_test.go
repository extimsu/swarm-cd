package swarmcd

import (
	"log/slog"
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
}

func TestUpdateStackThreadSuccess(t *testing.T) {
	isolate(t, &util.Config{AutoRotate: true})
	startFakeDocker(t, true)
	stack, head := newDemoStack(t)
	stackStatus["demo"] = &StackStatus{Error: "previous failure", RepoURL: "url"}

	updateStackThread(stack)

	if got := *stackStatus["demo"]; got != (StackStatus{Revision: head, RepoURL: "url"}) {
		t.Errorf("status = %+v, want revision %s and no error", got, head)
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
