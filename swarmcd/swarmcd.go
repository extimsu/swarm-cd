package swarmcd

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

const (
	SyncStatusSynced    = "Synced"
	SyncStatusOutOfSync = "OutOfSync"
	SyncStatusUnknown   = "Unknown"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrBadRequest = errors.New("bad request")
)

// mu guards stackStatus, stackStates and desiredManifests. Code that also
// needs a repo lock takes the repo lock first.
var mu sync.Mutex
var stackStatus = map[string]*StackStatus{}
var desiredManifests = map[string]string{}
var stacks []*swarmStack

func Run() {
	logger.Info("starting SwarmCD")
	for {
		logger.Info("starting update loop")
		var waitGroup sync.WaitGroup
		stacksChannel := make(chan *swarmStack, len(stacks))

		// Start worker pool
		logger.Debug(fmt.Sprintf("worker count: %d", config.Concurrency))
		for range config.Concurrency {
			go worker(stacksChannel, &waitGroup)
		}

		// Send stacks to workers
		for _, swarmStack := range stacks {
			logger.Debug(fmt.Sprintf("Queueing stack %s for update", swarmStack.name))
			waitGroup.Add(1)
			stacksChannel <- swarmStack
		}
		close(stacksChannel)

		// Wait for all workers to complete
		waitGroup.Wait()

		logger.Info("waiting for the update interval")
		time.Sleep(time.Duration(config.UpdateInterval) * time.Second)
	}
}

func worker(workerStacks <-chan *swarmStack, waitGroup *sync.WaitGroup) {
	for swarmStack := range workerStacks {
		updateStackThread(swarmStack)
		waitGroup.Done()
	}
}

// updateStackThread refreshes the desired state of a stack and deploys it
// unless auto-sync is off.
func updateStackThread(swarmStack *swarmStack) {
	repoLock := swarmStack.repo.lock
	repoLock.Lock()
	defer repoLock.Unlock()

	logger.Debug(fmt.Sprintf("%s checking if stack needs to be updated", swarmStack.name))
	revision, manifest, err := refreshLocked(swarmStack)
	if err != nil {
		logger.Error(err.Error())
		return
	}

	mu.Lock()
	paused := stateOf(swarmStack.name).Paused
	mu.Unlock()
	if paused {
		logger.Info(fmt.Sprintf("%s auto-sync is off, not deploying", swarmStack.name))
		return
	}

	if err := deployLocked(swarmStack, revision, manifest, TriggerAuto, ""); err != nil {
		logger.Error(err.Error())
		return
	}
	logger.Info(fmt.Sprintf("%s stack updates check done", swarmStack.name))
}

// refreshLocked pulls and renders the stack and stores the result as its
// desired state. The stack's repo lock must be held.
func refreshLocked(swarmStack *swarmStack) (string, []byte, error) {
	revision, manifest, err := swarmStack.refresh()

	mu.Lock()
	defer mu.Unlock()
	status := stackStatus[swarmStack.name]
	if err != nil {
		status.Error = err.Error()
		return "", nil, err
	}
	status.Error = ""
	status.DesiredRevision = revision
	desiredManifests[swarmStack.name] = string(manifest)
	updateSyncStatus(swarmStack.name)
	return revision, manifest, nil
}

// deployLocked deploys a rendered manifest and records it in the history.
// The stack's repo lock must be held.
func deployLocked(swarmStack *swarmStack, revision string, manifest []byte, trigger, user string) error {
	err := swarmStack.deployManifest(manifest)
	deployment := Deployment{
		Time:     time.Now(),
		Revision: revision,
		Message:  swarmStack.repo.commitMessage(revision),
		Trigger:  trigger,
		User:     user,
		Manifest: string(manifest),
	}

	mu.Lock()
	defer mu.Unlock()
	status := stackStatus[swarmStack.name]
	if err != nil {
		deployment.Error = err.Error()
		status.Error = deployment.Error
	} else {
		status.Error = ""
		status.Revision = revision
		status.LastSynced = deployment.Time
	}
	record(swarmStack.name, deployment)
	updateSyncStatus(swarmStack.name)
	return err
}

// updateSyncStatus compares the desired manifest with the last deployed one.
// mu must be held.
func updateSyncStatus(name string) {
	status := stackStatus[name]
	desired, refreshed := desiredManifests[name]
	deployed, found := lastDeployed(name)
	switch {
	case !refreshed:
		status.SyncStatus = SyncStatusUnknown
	case found && deployed.Manifest == desired:
		status.SyncStatus = SyncStatusSynced
	default:
		status.SyncStatus = SyncStatusOutOfSync
	}
}

// setPaused turns auto-sync of a stack off (paused) or on.
func setPaused(name string, paused bool) {
	mu.Lock()
	defer mu.Unlock()
	stateOf(name).Paused = paused
	stackStatus[name].AutoSync = !paused
	saveState()
}

func findStack(name string) (*swarmStack, error) {
	for _, swarmStack := range stacks {
		if swarmStack.name == name {
			return swarmStack, nil
		}
	}
	return nil, fmt.Errorf("%w: no stack named %s", ErrNotFound, name)
}

// GetStackStatus returns a copy of the status of every stack.
func GetStackStatus() map[string]StackStatus {
	mu.Lock()
	defer mu.Unlock()
	result := make(map[string]StackStatus, len(stackStatus))
	for name, status := range stackStatus {
		result[name] = *status
	}
	return result
}

// Refresh pulls the stack's branch and updates its desired state without deploying.
func Refresh(name string) error {
	swarmStack, err := findStack(name)
	if err != nil {
		return err
	}
	swarmStack.repo.lock.Lock()
	defer swarmStack.repo.lock.Unlock()
	_, _, err = refreshLocked(swarmStack)
	return err
}

// Sync deploys the head of the stack's branch now.
func Sync(name, user string) error {
	swarmStack, err := findStack(name)
	if err != nil {
		return err
	}
	swarmStack.repo.lock.Lock()
	defer swarmStack.repo.lock.Unlock()
	revision, manifest, err := refreshLocked(swarmStack)
	if err != nil {
		return err
	}
	return deployLocked(swarmStack, revision, manifest, TriggerSync, user)
}

// Rollback turns auto-sync off and deploys a revision from the stack's history.
func Rollback(name, revision, user string) error {
	swarmStack, err := findStack(name)
	if err != nil {
		return err
	}
	mu.Lock()
	known := revision != "" && slices.ContainsFunc(stateOf(name).History, func(d Deployment) bool { return d.Revision == revision })
	mu.Unlock()
	if !known {
		return fmt.Errorf("%w: revision %q is not in the history of stack %s", ErrBadRequest, revision, name)
	}

	swarmStack.repo.lock.Lock()
	defer swarmStack.repo.lock.Unlock()
	setPaused(name, true)
	if err := swarmStack.repo.checkoutRevision(revision); err != nil {
		return err
	}
	manifest, err := swarmStack.render()
	if err != nil {
		return err
	}
	return deployLocked(swarmStack, revision, manifest, TriggerRollback, user)
}

// Delete turns auto-sync off and removes the stack from the swarm. Sync deploys it again.
func Delete(name, user string) error {
	swarmStack, err := findStack(name)
	if err != nil {
		return err
	}
	swarmStack.repo.lock.Lock()
	defer swarmStack.repo.lock.Unlock()
	setPaused(name, true)
	err = swarmStack.removeStack()

	mu.Lock()
	defer mu.Unlock()
	deployment := Deployment{Time: time.Now(), Trigger: TriggerDelete, User: user}
	status := stackStatus[name]
	if err != nil {
		deployment.Error = err.Error()
		status.Error = deployment.Error
	} else {
		status.Error = ""
		status.Revision = ""
	}
	record(name, deployment)
	updateSyncStatus(name)
	return err
}

// SetAutoSync turns automatic deployment of a stack on or off.
func SetAutoSync(name string, enabled bool) error {
	if _, err := findStack(name); err != nil {
		return err
	}
	setPaused(name, !enabled)
	return nil
}

// History returns the stack's deployments, newest first, without manifests.
func History(name string) ([]Deployment, error) {
	if _, err := findStack(name); err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	history := stateOf(name).History
	result := make([]Deployment, 0, len(history))
	for i := len(history) - 1; i >= 0; i-- {
		deployment := history[i]
		deployment.Manifest = ""
		result = append(result, deployment)
	}
	return result, nil
}

type Diff struct {
	DeployedRevision string
	DesiredRevision  string
	Deployed         string
	Desired          string
	Lines            []string
}

// GetDiff compares the last deployed manifest of a stack with its desired one.
func GetDiff(name string) (Diff, error) {
	if _, err := findStack(name); err != nil {
		return Diff{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	deployed, _ := lastDeployed(name)
	desired := desiredManifests[name]
	return Diff{
		DeployedRevision: deployed.Revision,
		DesiredRevision:  stackStatus[name].DesiredRevision,
		Deployed:         deployed.Manifest,
		Desired:          desired,
		Lines:            diffLines(deployed.Manifest, desired),
	}, nil
}
