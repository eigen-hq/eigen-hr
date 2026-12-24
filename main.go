// Eigen HR: people, time off, working time, contracts, applicants, coming and
// going. Run it in a cell, or alone with made-up data: go run . demo
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/eigen-hq/eigen-hr/internal/ops"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/scan"
)

//go:embed all:dist
var dist embed.FS

// Version is the release this program came from.
var Version = "0.1.0"

func main() {
	if len(os.Args) > 1 && os.Args[1] == scan.Command {
		if err := scan.Main(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	ui, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	app.Main(ops.App(ui, Version))
}
