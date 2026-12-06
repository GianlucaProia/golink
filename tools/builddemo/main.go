// builddemo cross-compiles cmd/golink-demo for every platform supported by
// the paclet and writes the executables to paclet/GoLink/Resources/bin.
//
//	go run ./tools/builddemo
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// target maps a Wolfram Language $SystemID to a Go GOOS/GOARCH pair.
type target struct {
	systemID, goos, goarch string
}

var targets = []target{
	{"Windows-x86-64", "windows", "amd64"},
	{"Linux-x86-64", "linux", "amd64"},
	{"Linux-ARM64", "linux", "arm64"},
	{"MacOSX-x86-64", "darwin", "amd64"},
	{"MacOSX-ARM64", "darwin", "arm64"},
}

func main() {
	failed := false
	for _, t := range targets {
		name := "golink-demo"
		if t.goos == "windows" {
			name += ".exe"
		}
		out := filepath.Join("paclet", "GoLink", "Resources", "bin", t.systemID, name)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/golink-demo")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.goos, "GOARCH="+t.goarch)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Printf("FAIL %-16s %v\n", t.systemID, err)
			failed = true
			continue
		}
		fmt.Printf("ok   %-16s %s\n", t.systemID, out)
	}
	if failed {
		os.Exit(1)
	}
}
