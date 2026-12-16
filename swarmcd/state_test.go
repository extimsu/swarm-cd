package swarmcd

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/m-adawi/swarm-cd/util"
)

func TestRecordSkipsRepeatedAutoDeployments(t *testing.T) {
	isolate(t, &util.Config{})
	record("web", Deployment{Revision: "a", Trigger: TriggerAuto})
	record("web", Deployment{Revision: "a", Trigger: TriggerAuto})                // same: skipped
	record("web", Deployment{Revision: "a", Trigger: TriggerAuto, Error: "boom"}) // error: kept
	record("web", Deployment{Revision: "a", Trigger: TriggerAuto})                // recovered: kept
	record("web", Deployment{Revision: "a", Trigger: TriggerSync})                // manual: kept

	if got := len(stackStates["web"].History); got != 4 {
		t.Errorf("history has %d entries, want 4: %+v", got, stackStates["web"].History)
	}
}

func TestRecordKeepsLastEntries(t *testing.T) {
	isolate(t, &util.Config{})
	for i := range historyLimit + 2 {
		record("web", Deployment{Revision: fmt.Sprint(i), Trigger: TriggerSync})
	}
	history := stackStates["web"].History
	if len(history) != historyLimit || history[0].Revision != "2" {
		t.Errorf("history = %+v, want the last %d entries", history, historyLimit)
	}
}

func TestStateSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	isolate(t, &util.Config{ReposPath: dir})
	if err := loadState(); err != nil {
		t.Fatalf("loadState() without a file: error = %v", err)
	}
	record("web", Deployment{Revision: "a", Trigger: TriggerSync, Manifest: "services: {}\n"})
	stateOf("web").Paused = true
	saveState()

	stackStates = map[string]*stackState{}
	if err := loadState(); err != nil {
		t.Fatalf("loadState() error = %v", err)
	}
	want := &stackState{Paused: true, History: []Deployment{{Revision: "a", Trigger: TriggerSync, Manifest: "services: {}\n"}}}
	if got := stackStates["web"]; !reflect.DeepEqual(got, want) {
		t.Errorf("state after reload = %+v, want %+v", got, want)
	}
	if info, err := os.Stat(filepath.Join(dir, stateFileName)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("state file = %v, %v, want mode 0600", info, err)
	}
}

func TestLoadStateRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	isolate(t, &util.Config{ReposPath: dir})
	if err := os.WriteFile(filepath.Join(dir, stateFileName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustContain(t, loadState(), "could not parse state file")
}

func TestDiffLines(t *testing.T) {
	got := diffLines("a\nb\nc\n", "a\nB\nc\nd\n")
	want := []string{" a", "-b", "+B", " c", "+d"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("diffLines() = %q, want %q", got, want)
	}
	if got := diffLines("", ""); got == nil || len(got) != 0 {
		t.Errorf("diffLines() of nothing = %q, want empty list", got)
	}
}
