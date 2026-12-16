package swarmcd

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/docker/docker/api/types/events"
	"github.com/docker/docker/api/types/swarm"
	"github.com/m-adawi/swarm-cd/util"
)

func service(id, stack string, running, desired uint64) swarm.Service {
	s := swarm.Service{ID: id, ServiceStatus: &swarm.ServiceStatus{RunningTasks: running, DesiredTasks: desired}}
	s.Spec.Name = stack + "_" + id
	s.Spec.Labels = map[string]string{stackLabel: stack}
	s.Spec.TaskTemplate.ContainerSpec = &swarm.ContainerSpec{Image: "nginx:1.27"}
	return s
}

func TestStackHealth(t *testing.T) {
	isolate(t, &util.Config{})
	docker := startFakeDocker(t, true)
	updating := service("api", "other", 1, 1)
	updating.UpdateStatus = &swarm.UpdateStatus{State: swarm.UpdateStateUpdating}
	job := service("job", "third", 0, 1)
	job.Spec.Mode.ReplicatedJob = &swarm.ReplicatedJob{}
	docker.listed = []swarm.Service{service("web", "demo", 2, 2), service("db", "demo", 0, 1), updating, job}

	got, err := StackHealth(context.Background())
	if err != nil {
		t.Fatalf("StackHealth() error = %v", err)
	}
	want := map[string]string{"demo": HealthDegraded, "other": HealthProgressing, "third": HealthHealthy}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("StackHealth() = %v, want %v", got, want)
	}
}

func TestStackServices(t *testing.T) {
	isolate(t, &util.Config{})
	docker := startFakeDocker(t, true)
	stacks = []*swarmStack{localStack(t, "compose.yaml", nil)}
	old, recent := time.Now().Add(-time.Hour).UTC(), time.Now().UTC()
	docker.listed = []swarm.Service{service("web", "demo", 1, 2), service("api", "other", 1, 1)}
	docker.nodes = []swarm.Node{{ID: "n1", Description: swarm.NodeDescription{Hostname: "node-1"}}}
	docker.tasks = []swarm.Task{
		{ID: "t1", ServiceID: "web", NodeID: "n1", Slot: 1, DesiredState: swarm.TaskStateRunning,
			Status: swarm.TaskStatus{State: swarm.TaskStateRunning, Message: "started", Timestamp: old}},
		{ID: "t2", ServiceID: "web", NodeID: "gone", Slot: 2, DesiredState: swarm.TaskStateShutdown,
			Status: swarm.TaskStatus{State: swarm.TaskStateFailed, Err: "boom", Timestamp: recent}},
		{ID: "t3", ServiceID: "api", NodeID: "n1"},
	}

	got, err := StackServices(context.Background(), "demo")
	if err != nil {
		t.Fatalf("StackServices() error = %v", err)
	}
	want := []ServiceInfo{{
		ID: "web", Name: "demo_web", Image: "nginx:1.27", Mode: "replicated", Running: 1, Desired: 2, Health: HealthDegraded,
		Tasks: []TaskInfo{
			{ID: "t2", Slot: 2, Node: "gone", State: "failed", DesiredState: "shutdown", Error: "boom", Timestamp: recent},
			{ID: "t1", Slot: 1, Node: "node-1", State: "running", DesiredState: "running", Message: "started", Timestamp: old},
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("StackServices() =\n%+v\nwant\n%+v", got, want)
	}

	docker.listed = nil
	if got, err := StackServices(context.Background(), "demo"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("StackServices() without services = %v, %v, want empty list", got, err)
	}
}

func TestClusterViewErrors(t *testing.T) {
	isolate(t, &util.Config{})
	stacks = []*swarmStack{localStack(t, "compose.yaml", nil)}
	ctx := context.Background()

	if _, err := StackServices(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown stack: error = %v, want ErrNotFound", err)
	}
	if _, err := StackHealth(ctx); !errors.Is(err, ErrNoDocker) {
		t.Errorf("StackHealth() without docker: error = %v, want ErrNoDocker", err)
	}
	if _, err := StackEvents(ctx, "demo"); !errors.Is(err, ErrNoDocker) {
		t.Errorf("StackEvents() without docker: error = %v, want ErrNoDocker", err)
	}
	if _, err := ServiceLogs(ctx, "demo", "web", "10"); !errors.Is(err, ErrNoDocker) {
		t.Errorf("ServiceLogs() without docker: error = %v, want ErrNoDocker", err)
	}
}

func TestServiceLogs(t *testing.T) {
	isolate(t, &util.Config{})
	docker := startFakeDocker(t, true)
	stacks = []*swarmStack{localStack(t, "compose.yaml", nil)}
	docker.listed = []swarm.Service{service("web", "demo", 1, 1), service("api", "other", 1, 1)}
	docker.logs = "2026-12-14T10:00:00Z hello\n"

	got, err := ServiceLogs(context.Background(), "demo", "web", "10")
	if err != nil || string(got) != docker.logs {
		t.Errorf("ServiceLogs() = %q, %v, want %q", got, err, docker.logs)
	}
	// a service of another stack is not readable through this one
	if _, err := ServiceLogs(context.Background(), "demo", "api", "10"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ServiceLogs() of another stack: error = %v, want ErrNotFound", err)
	}
}

func TestStackEvents(t *testing.T) {
	isolate(t, &util.Config{})
	docker := startFakeDocker(t, true)
	stacks = []*swarmStack{localStack(t, "compose.yaml", nil)}
	at := func(seconds int64) int64 { return time.Unix(1_800_000_000+seconds, 0).UnixNano() }
	docker.events = []events.Message{
		{Type: events.ServiceEventType, Action: events.ActionUpdate, TimeNano: at(1),
			Actor: events.Actor{Attributes: map[string]string{"name": "demo_web"}}},
		{Type: events.ContainerEventType, Action: events.ActionStart, TimeNano: at(2),
			Actor: events.Actor{Attributes: map[string]string{"name": "demo_web.1.abc", stackLabel: "demo"}}},
		{Type: events.ContainerEventType, Action: events.ActionExecStart, TimeNano: at(3),
			Actor: events.Actor{Attributes: map[string]string{"name": "demo_web.1.abc", stackLabel: "demo"}}},
		{Type: events.ContainerEventType, Action: events.ActionDie, TimeNano: at(4),
			Actor: events.Actor{Attributes: map[string]string{"name": "other_api.1.xyz", stackLabel: "other"}}},
		{Type: events.ServiceEventType, Action: events.ActionRemove, TimeNano: at(5),
			Actor: events.Actor{Attributes: map[string]string{"name": "demonstration_api"}}},
	}

	got, err := StackEvents(context.Background(), "demo")
	if err != nil {
		t.Fatalf("StackEvents() error = %v", err)
	}
	want := []Event{
		{Time: time.Unix(0, at(2)), Type: "container", Action: "start", Name: "demo_web.1.abc"},
		{Time: time.Unix(0, at(1)), Type: "service", Action: "update", Name: "demo_web"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("StackEvents() = %+v, want %+v", got, want)
	}
}
