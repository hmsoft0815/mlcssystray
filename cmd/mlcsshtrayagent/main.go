package main

import (
	"os"

	"github.com/mlc911/mlcsshtrayagent/internal/app"
	"github.com/mlc911/mlcsshtrayagent/internal/monitor"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		app.PrintVersion()
		return
	}
	app.New(monitor.NewProvider()).Run()
}
