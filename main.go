// Eigen HR: people, time off, working time, contracts, applicants, coming and
// going. Run it in a cell, or alone with made-up data: go run . demo
package main

import (
	"embed"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/eigen-hq/eigen-hr/internal/ops"
	"github.com/eigen-hq/eigen-hr/internal/pdf"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/scan"
)

//go:embed all:dist
var dist embed.FS

// Version is the release this program came from.
var Version = "0.1.0"

func main() {
	// What opens a PDF from outside runs as a process of its own.
	readers := map[string]func(io.Reader, io.Writer) error{scan.Command: scan.Main, pdf.Command: pdf.Main}
	if len(os.Args) > 1 && readers[os.Args[1]] != nil {
		if err := readers[os.Args[1]](os.Stdin, os.Stdout); err != nil {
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
