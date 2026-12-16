package swarmcd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/events"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

const stackLabel = "com.docker.stack.namespace"

const (
	HealthHealthy     = "Healthy"
	HealthProgressing = "Progressing"
	HealthDegraded    = "Degraded"
	HealthMissing     = "Missing"
	HealthUnknown     = "Unknown"
)

var ErrNoDocker = errors.New("docker is not available")

type ServiceInfo struct {
	ID          string
	Name        string
	Image       string
	Mode        string
	Running     uint64
	Desired     uint64
	UpdateState string
	Health      string
	Tasks       []TaskInfo
}

type TaskInfo struct {
	ID           string
	Slot         int
	Node         string
	State        string
	DesiredState string
	Error        string
	Message      string
	Timestamp    time.Time
}

type Event struct {
	Time   time.Time
	Type   string
	Action string
	Name   string
}

func dockerClient() (client.APIClient, error) {
	if dockerCli == nil {
		return nil, ErrNoDocker
	}
	return dockerCli.Client(), nil
}

func stackFilter(name string) filters.Args {
	return filters.NewArgs(filters.Arg("label", stackLabel+"="+name))
}

// StackHealth returns the health of every stack that has services in the swarm.
func StackHealth(ctx context.Context) (map[string]string, error) {
	cli, err := dockerClient()
	if err != nil {
		return nil, err
	}
	services, err := cli.ServiceList(ctx, types.ServiceListOptions{
		Status:  true,
		Filters: filters.NewArgs(filters.Arg("label", stackLabel)),
	})
	if err != nil {
		return nil, err
	}
	health := map[string]string{}
	for _, service := range services {
		name := service.Spec.Labels[stackLabel]
		health[name] = worseHealth(health[name], serviceHealth(service))
	}
	return health, nil
}

var healthOrder = []string{"", HealthHealthy, HealthProgressing, HealthDegraded}

func worseHealth(a, b string) string {
	if slices.Index(healthOrder, b) > slices.Index(healthOrder, a) {
		return b
	}
	return a
}

func serviceHealth(service swarm.Service) string {
	if service.UpdateStatus != nil {
		switch service.UpdateStatus.State {
		case swarm.UpdateStateUpdating, swarm.UpdateStateRollbackStarted:
			return HealthProgressing
		}
	}
	// ponytail: jobs count as healthy; finished job tasks are never "running"
	if service.Spec.Mode.ReplicatedJob != nil || service.Spec.Mode.GlobalJob != nil {
		return HealthHealthy
	}
	if service.ServiceStatus != nil && service.ServiceStatus.RunningTasks < service.ServiceStatus.DesiredTasks {
		return HealthDegraded
	}
	return HealthHealthy
}

func serviceMode(mode swarm.ServiceMode) string {
	switch {
	case mode.Global != nil:
		return "global"
	case mode.ReplicatedJob != nil:
		return "replicated-job"
	case mode.GlobalJob != nil:
		return "global-job"
	default:
		return "replicated"
	}
}

// StackServices returns the services of a stack with their tasks.
func StackServices(ctx context.Context, name string) ([]ServiceInfo, error) {
	if _, err := findStack(name); err != nil {
		return nil, err
	}
	cli, err := dockerClient()
	if err != nil {
		return nil, err
	}
	services, err := cli.ServiceList(ctx, types.ServiceListOptions{Status: true, Filters: stackFilter(name)})
	if err != nil {
		return nil, err
	}
	result := []ServiceInfo{}
	if len(services) == 0 {
		return result, nil
	}

	taskFilter := filters.NewArgs()
	for _, service := range services {
		taskFilter.Add("service", service.ID)
	}
	tasks, err := cli.TaskList(ctx, types.TaskListOptions{Filters: taskFilter})
	if err != nil {
		return nil, err
	}
	nodes, err := cli.NodeList(ctx, types.NodeListOptions{})
	if err != nil {
		return nil, err
	}
	hostnames := map[string]string{}
	for _, node := range nodes {
		hostnames[node.ID] = node.Description.Hostname
	}

	for _, service := range services {
		info := ServiceInfo{
			ID:     service.ID,
			Name:   service.Spec.Name,
			Mode:   serviceMode(service.Spec.Mode),
			Health: serviceHealth(service),
			Tasks:  []TaskInfo{},
		}
		if spec := service.Spec.TaskTemplate.ContainerSpec; spec != nil {
			info.Image = spec.Image
		}
		if service.ServiceStatus != nil {
			info.Running, info.Desired = service.ServiceStatus.RunningTasks, service.ServiceStatus.DesiredTasks
		}
		if service.UpdateStatus != nil {
			info.UpdateState = string(service.UpdateStatus.State)
		}
		for _, task := range tasks {
			if task.ServiceID != service.ID {
				continue
			}
			node := hostnames[task.NodeID]
			if node == "" {
				node = task.NodeID
			}
			info.Tasks = append(info.Tasks, TaskInfo{
				ID:           task.ID,
				Slot:         task.Slot,
				Node:         node,
				State:        string(task.Status.State),
				DesiredState: string(task.DesiredState),
				Error:        task.Status.Err,
				Message:      task.Status.Message,
				Timestamp:    task.Status.Timestamp,
			})
		}
		slices.SortFunc(info.Tasks, func(a, b TaskInfo) int { return b.Timestamp.Compare(a.Timestamp) })
		result = append(result, info)
	}
	slices.SortFunc(result, func(a, b ServiceInfo) int { return strings.Compare(a.Name, b.Name) })
	return result, nil
}

// ServiceLogs returns the last tail lines of a service's logs. The service
// must belong to the stack.
func ServiceLogs(ctx context.Context, stackName, serviceID, tail string) ([]byte, error) {
	if _, err := findStack(stackName); err != nil {
		return nil, err
	}
	cli, err := dockerClient()
	if err != nil {
		return nil, err
	}
	service, _, err := cli.ServiceInspectWithRaw(ctx, serviceID, types.ServiceInspectOptions{})
	if err != nil || service.Spec.Labels[stackLabel] != stackName {
		return nil, fmt.Errorf("%w: no service %s in stack %s", ErrNotFound, serviceID, stackName)
	}
	reader, err := cli.ServiceLogs(ctx, service.ID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Timestamps: true,
		Tail:       tail,
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = reader.Close() }()

	var logs bytes.Buffer
	if spec := service.Spec.TaskTemplate.ContainerSpec; spec != nil && spec.TTY {
		_, err = io.Copy(&logs, reader)
	} else {
		_, err = stdcopy.StdCopy(&logs, &logs, reader)
	}
	return logs.Bytes(), err
}

// StackEvents returns the service and container events of a stack from the
// last hour, newest first. Container events only come from the node swarm-cd
// talks to.
func StackEvents(ctx context.Context, name string) ([]Event, error) {
	if _, err := findStack(name); err != nil {
		return nil, err
	}
	cli, err := dockerClient()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	now := time.Now()
	messages, errs := cli.Events(ctx, events.ListOptions{
		Since:   strconv.FormatInt(now.Add(-time.Hour).Unix(), 10),
		Until:   strconv.FormatInt(now.Unix(), 10),
		Filters: filters.NewArgs(filters.Arg("type", "service"), filters.Arg("type", "container")),
	})

	result := []Event{}
	for {
		select {
		case message := <-messages:
			if event, ok := stackEvent(name, message); ok {
				result = append(result, event)
			}
		case err := <-errs:
			if !errors.Is(err, io.EOF) {
				return nil, err
			}
			slices.Reverse(result)
			return result, nil
		}
	}
}

func stackEvent(name string, message events.Message) (Event, bool) {
	attributes := message.Actor.Attributes
	switch {
	// health checks run an exec every few seconds
	case strings.HasPrefix(string(message.Action), "exec_"):
		return Event{}, false
	case message.Type == events.ContainerEventType && attributes[stackLabel] != name:
		return Event{}, false
	case message.Type == events.ServiceEventType && !strings.HasPrefix(attributes["name"], name+"_"):
		return Event{}, false
	}
	return Event{
		Time:   time.Unix(0, message.TimeNano),
		Type:   string(message.Type),
		Action: string(message.Action),
		Name:   attributes["name"],
	}, true
}
