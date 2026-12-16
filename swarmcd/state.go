package swarmcd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/sergi/go-diff/diffmatchpatch"
)

const (
	historyLimit  = 10
	stateFileName = ".swarm-cd-state.json"

	TriggerAuto     = "auto"
	TriggerSync     = "sync"
	TriggerRollback = "rollback"
	TriggerDelete   = "delete"
)

// Deployment is one entry of a stack's sync history.
type Deployment struct {
	Time     time.Time
	Revision string
	Message  string
	Trigger  string
	User     string
	Error    string
	// Compose file after template rendering, before secrets are decrypted.
	Manifest string `json:",omitempty"`
}

// stackState is what survives restarts, kept in stateFileName under repos_path.
type stackState struct {
	Paused  bool `json:",omitempty"`
	History []Deployment
}

var stackStates = map[string]*stackState{}

// statePath is empty in tests, which turns persistence off.
var statePath string

func loadState() error {
	statePath = path.Join(config.ReposPath, stateFileName)
	data, err := os.ReadFile(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not read state file %s: %w", statePath, err)
	}
	if err := json.Unmarshal(data, &stackStates); err != nil {
		return fmt.Errorf("could not parse state file %s: %w", statePath, err)
	}
	return nil
}

// saveState must be called with mu held.
func saveState() {
	if statePath == "" {
		return
	}
	data, err := json.Marshal(stackStates)
	if err == nil {
		err = os.MkdirAll(path.Dir(statePath), 0o750)
	}
	if err == nil {
		err = os.WriteFile(statePath, data, 0o600)
	}
	if err != nil {
		logger.Error("could not save state", "file", statePath, "error", err)
	}
}

// stateOf must be called with mu held.
func stateOf(name string) *stackState {
	st, ok := stackStates[name]
	if !ok {
		st = &stackState{}
		stackStates[name] = st
	}
	return st
}

// record appends d to the stack's history. The update loop deploys every
// interval, so an automatic deployment is only kept when its revision or
// error differs from the last entry. Must be called with mu held.
func record(name string, d Deployment) {
	st := stateOf(name)
	if n := len(st.History); n > 0 && d.Trigger == TriggerAuto {
		last := st.History[n-1]
		if last.Revision == d.Revision && last.Error == d.Error {
			return
		}
	}
	st.History = append(st.History, d)
	if len(st.History) > historyLimit {
		st.History = st.History[len(st.History)-historyLimit:]
	}
	saveState()
}

// lastDeployed returns the newest successful entry. Must be called with mu held.
func lastDeployed(name string) (Deployment, bool) {
	history := stateOf(name).History
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Error == "" {
			return history[i], true
		}
	}
	return Deployment{}, false
}

// diffLines returns every line of to, prefixed with "+" when added, "-" when
// removed from from, or " " when unchanged.
func diffLines(from, to string) []string {
	dmp := diffmatchpatch.New()
	a, b, lines := dmp.DiffLinesToChars(from, to)
	diffs := dmp.DiffCharsToLines(dmp.DiffMain(a, b, false), lines)
	prefixes := map[diffmatchpatch.Operation]string{
		diffmatchpatch.DiffEqual:  " ",
		diffmatchpatch.DiffInsert: "+",
		diffmatchpatch.DiffDelete: "-",
	}
	result := []string{}
	for _, d := range diffs {
		for _, line := range strings.SplitAfter(d.Text, "\n") {
			if line != "" {
				result = append(result, prefixes[d.Type]+strings.TrimSuffix(line, "\n"))
			}
		}
	}
	return result
}
