package web

import (
	"errors"
	"net/http"
	"sort"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/m-adawi/swarm-cd/swarmcd"
)

// stackStatuses is a variable so that tests can provide statuses.
var stackStatuses = swarmcd.GetStackStatus

type stackView struct {
	Name string
	swarmcd.StackStatus
	Health string
}

func getStacks(ctx *gin.Context) {
	health, err := swarmcd.StackHealth(ctx)
	stacks := []stackView{}
	for name, status := range stackStatuses() {
		view := stackView{Name: name, StackStatus: status, Health: swarmcd.HealthUnknown}
		if err == nil {
			view.Health = health[name]
			if view.Health == "" {
				view.Health = swarmcd.HealthMissing
			}
		}
		stacks = append(stacks, view)
	}
	sort.Slice(stacks, func(i, j int) bool {
		return stacks[i].Name < stacks[j].Name
	})
	ctx.JSON(http.StatusOK, stacks)
}

// respond writes result as JSON, or the error with a status matching its kind.
func respond(ctx *gin.Context, result any, err error) {
	switch {
	case err == nil && result == nil:
		ctx.Status(http.StatusNoContent)
	case err == nil:
		ctx.JSON(http.StatusOK, result)
	case errors.Is(err, swarmcd.ErrNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, swarmcd.ErrBadRequest):
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, swarmcd.ErrNoDocker):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func getServices(ctx *gin.Context) {
	services, err := swarmcd.StackServices(ctx, ctx.Param("name"))
	respond(ctx, services, err)
}

func getDiff(ctx *gin.Context) {
	diff, err := swarmcd.GetDiff(ctx.Param("name"))
	respond(ctx, diff, err)
}

func getHistory(ctx *gin.Context) {
	history, err := swarmcd.History(ctx.Param("name"))
	respond(ctx, history, err)
}

func getEvents(ctx *gin.Context) {
	events, err := swarmcd.StackEvents(ctx, ctx.Param("name"))
	respond(ctx, events, err)
}

func getLogs(ctx *gin.Context) {
	tail := ctx.DefaultQuery("tail", "200")
	if n, err := strconv.Atoi(tail); err != nil || n < 1 || n > 10000 {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "tail must be a number from 1 to 10000"})
		return
	}
	logs, err := swarmcd.ServiceLogs(ctx, ctx.Param("name"), ctx.Query("service"), tail)
	if err != nil {
		respond(ctx, nil, err)
		return
	}
	ctx.Data(http.StatusOK, "text/plain; charset=utf-8", logs)
}

func refreshStack(ctx *gin.Context) {
	respond(ctx, nil, swarmcd.Refresh(ctx.Param("name")))
}

func syncStack(ctx *gin.Context) {
	respond(ctx, nil, swarmcd.Sync(ctx.Param("name"), ctx.GetString("user")))
}

func rollbackStack(ctx *gin.Context) {
	var body struct{ Revision string }
	if err := ctx.ShouldBindJSON(&body); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	respond(ctx, nil, swarmcd.Rollback(ctx.Param("name"), body.Revision, ctx.GetString("user")))
}

func setAutoSync(ctx *gin.Context) {
	var body struct{ Enabled *bool }
	if err := ctx.ShouldBindJSON(&body); err != nil || body.Enabled == nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "body must be {\"Enabled\": true|false}"})
		return
	}
	respond(ctx, nil, swarmcd.SetAutoSync(ctx.Param("name"), *body.Enabled))
}

func deleteStack(ctx *gin.Context) {
	respond(ctx, nil, swarmcd.Delete(ctx.Param("name"), ctx.GetString("user")))
}
