package web

import (
	"github.com/gin-gonic/gin"
	"github.com/m-adawi/swarm-cd/util"
	"github.com/pkg/errors"
	sloggin "github.com/samber/slog-gin"
)

var router *gin.Engine = gin.New()

func init() {
	router.Use(sloggin.New(util.Logger))
	router.StaticFile("/ui", "ui/index.html")
	router.Static("/assets", "ui/assets")
	router.GET("/", func(c *gin.Context) {
		c.Redirect(302, "/ui")
	})
	router.POST("/login", requireJSON, login)
	router.POST("/logout", logout)

	api := router.Group("/", authenticate)
	api.GET("/me", me)
	api.GET("/stacks", getStacks)
	api.GET("/stacks/:name/services", getServices)
	api.GET("/stacks/:name/diff", getDiff)
	api.GET("/stacks/:name/history", getHistory)
	api.GET("/stacks/:name/logs", getLogs)
	api.GET("/stacks/:name/events", getEvents)

	admin := api.Group("/", requireAdmin, requireJSON)
	admin.POST("/stacks/:name/refresh", refreshStack)
	admin.POST("/stacks/:name/sync", syncStack)
	admin.POST("/stacks/:name/rollback", rollbackStack)
	admin.PUT("/stacks/:name/autosync", setAutoSync)
	admin.DELETE("/stacks/:name", deleteStack)
}

func RunServer(address string) error {
	if err := setupAuth(&util.Configs); err != nil {
		util.Logger.Error("auth setup", "error", err)
		return errors.Wrap(err, "auth setup")
	}
	if err := router.Run(address); err != nil {
		util.Logger.Error("router run", "address", address)
		return errors.Wrap(err, "router run")
	}
	return nil
}
