//go:build screenshots

// Command screenshots regenerates the README screenshots:
//
//	go run -tags screenshots ./cmd/screenshots docs/screenshots
package main

import (
	"fmt"
	"os"
	"path/filepath"

	fyneuipkg "runttd/internal/ui/fyne"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: screenshots <output-dir>")
		os.Exit(2)
	}
	out, err := filepath.Abs(os.Args[1])
	if err == nil {
		err = fyneuipkg.GenerateReadmeScreenshots(out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "screenshots:", err)
		os.Exit(1)
	}
	fmt.Println("wrote screenshots to", out)
}
