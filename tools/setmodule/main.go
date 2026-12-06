// setmodule changes the Go module path of the repository: it rewrites go.mod
// and every import of the old path in the .go files.
//
//	go run ./tools/setmodule github.com/<owner>/golink
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Println("usage: go run ./tools/setmodule <new module path>")
		os.Exit(2)
	}
	newPath := os.Args[1]
	mod, err := os.ReadFile("go.mod")
	check(err)
	var oldPath string
	for _, line := range strings.Split(string(mod), "\n") {
		if strings.HasPrefix(line, "module ") {
			oldPath = strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	if oldPath == "" {
		fmt.Println("go.mod has no module line")
		os.Exit(1)
	}
	if oldPath == newPath {
		fmt.Println("module path is already", newPath)
		return
	}
	check(os.WriteFile("go.mod", bytes.Replace(mod, []byte("module "+oldPath), []byte("module "+newPath), 1), 0o644))

	n := 0
	err = filepath.Walk(".", func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		// replace "old" and "old/..." import paths
		out := bytes.ReplaceAll(src, []byte(`"`+oldPath+`"`), []byte(`"`+newPath+`"`))
		out = bytes.ReplaceAll(out, []byte(`"`+oldPath+`/`), []byte(`"`+newPath+`/`))
		if !bytes.Equal(src, out) {
			n++
			return os.WriteFile(p, out, info.Mode())
		}
		return nil
	})
	check(err)
	fmt.Printf("module %s -> %s (%d files updated)\n", oldPath, newPath, n)
}

func check(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
