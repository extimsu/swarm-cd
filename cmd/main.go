package main

import (
	"os"

	"github.com/m-adawi/swarm-cd/swarmcd"
	"github.com/m-adawi/swarm-cd/util"
	"github.com/m-adawi/swarm-cd/web"
)

func init() {
	err := util.LoadConfigs()
	handleInitError(err)
	err = swarmcd.Init()
	handleInitError(err)
}

func main() {
	go swarmcd.Run()
	if err := web.RunServer(util.Configs.Address); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func handleInitError(err error) {
	if err != nil {
		println("initialization failed")
		os.Exit(1)
	}
}
