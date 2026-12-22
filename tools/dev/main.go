// dev holds the helper commands used by the Makefile. They are written in Go
// so that the Makefile works the same way with cmd.exe on Windows and with
// sh on Linux and macOS.
//
//	go run ./tools/dev fmtcheck                      fail if a .go file is not gofmt-formatted
//	go run ./tools/dev coverage <profile> <badge>    print the coverage and write its badge
//	go run ./tools/dev test-wl <badge>               run the Wolfram Language tests, write their badge
//	go run ./tools/dev lint-wl                       run tools/lint.wl, fail on findings that count
//	go run ./tools/dev kernel <version> [dir]        print the path of an installed Wolfram kernel
//	go run ./tools/dev clean                         remove build and test outputs
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "fmtcheck":
		err = fmtcheck(".")
	case "coverage":
		if len(os.Args) != 4 {
			usage()
		}
		err = coverage(os.Args[2], os.Args[3])
	case "test-wl":
		if len(os.Args) != 3 {
			usage()
		}
		err = testWL(os.Args[2])
	case "lint-wl":
		err = lintWL()
	case "kernel":
		if len(os.Args) < 3 || len(os.Args) > 4 {
			usage()
		}
		dir := ""
		if len(os.Args) == 4 {
			dir = os.Args[3]
		}
		err = kernel(os.Args[2], dir)
	case "clean":
		err = clean()
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dev:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: go run ./tools/dev fmtcheck | coverage <profile> <badge.svg> | test-wl <badge.svg> | kernel <version> [dir] | clean")
	os.Exit(2)
}

// fmtcheck reports the .go files that gofmt would change. Windows line endings
// are ignored, so a checkout with core.autocrlf=true does not fail.
func fmtcheck(root string) error {
	var bad []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "dist" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
		out, err := format.Source(src)
		if err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
		if !bytes.Equal(src, out) {
			bad = append(bad, path)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return fmt.Errorf("not formatted (run make fmt):\n  %s", strings.Join(bad, "\n  "))
	}
	fmt.Println("gofmt: all files formatted")
	return nil
}

// coverage reads a profile written by go test -coverprofile and computes the
// percentage of statements covered. With -coverpkg the same block can appear
// once for every test binary: a block counts as covered if any run covered it.
func coverage(profile, badge string) error {
	f, err := os.Open(profile)
	if err != nil {
		return err
	}
	defer f.Close()
	type block struct{ stmts, count int }
	blocks := map[string]block{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "mode:") || line == "" {
			continue
		}
		// file.go:12.34,15.2 3 1
		sp := strings.LastIndexByte(line, ' ')
		if sp < 0 {
			return fmt.Errorf("bad profile line %q", line)
		}
		sp2 := strings.LastIndexByte(line[:sp], ' ')
		if sp2 < 0 {
			return fmt.Errorf("bad profile line %q", line)
		}
		stmts, err1 := strconv.Atoi(line[sp2+1 : sp])
		count, err2 := strconv.Atoi(line[sp+1:])
		if err1 != nil || err2 != nil {
			return fmt.Errorf("bad profile line %q", line)
		}
		key := line[:sp2]
		b := blocks[key]
		b.stmts = stmts
		if count > 0 {
			b.count = 1
		}
		blocks[key] = b
	}
	if err := sc.Err(); err != nil {
		return err
	}
	var total, covered int
	for _, b := range blocks {
		total += b.stmts
		covered += b.stmts * b.count
	}
	if total == 0 {
		return fmt.Errorf("%s: no statements", profile)
	}
	pct := 100 * float64(covered) / float64(total)
	fmt.Printf("coverage: %.1f%% of statements (%d of %d)\n", pct, covered, total)
	color := "#e05d44" // red
	switch {
	case pct >= 90:
		color = "#4c1"
	case pct >= 80:
		color = "#97ca00"
	case pct >= 70:
		color = "#a4a61d"
	case pct >= 60:
		color = "#dfb317"
	case pct >= 50:
		color = "#fe7d37"
	}
	return writeBadge(badge, "coverage", fmt.Sprintf("%.0f%%", pct), color)
}

// lintWL runs tools/lint.wl with wolframscript and fails if its summary line
// counts findings of a failing severity. The exit code of wolframscript is not
// enough: with Mathematica 12.1 it is 0 even after Exit[1].
func lintWL() error {
	ws := strings.Trim(os.Getenv("WOLFRAMSCRIPT"), `"' `)
	if ws == "" {
		ws = "wolframscript"
	}
	args := []string{"-file", filepath.Join("tools", "lint.wl")}
	if kernel := strings.Trim(os.Getenv("KERNEL"), `"' `); kernel != "" {
		args = append(args, "-local", kernel)
	}
	var out bytes.Buffer
	cmd := exec.Command(ws, args...)
	cmd.Stdout = io.MultiWriter(os.Stdout, &out)
	cmd.Stderr = os.Stderr
	runErr := cmd.Run()
	if _, ok := runErr.(*exec.Error); ok {
		return fmt.Errorf("cannot run %s: %v (install it or set WOLFRAMSCRIPT to its path)", ws, runErr)
	}
	m := regexp.MustCompile(`(\d+) files, (\d+) findings, (\d+) of severity`).FindSubmatch(out.Bytes())
	if m == nil {
		return fmt.Errorf("the lint did not finish (wolframscript: %v)", runErr)
	}
	if bad, _ := strconv.Atoi(string(m[3])); bad > 0 {
		return fmt.Errorf("lint: %d findings of a failing severity", bad)
	}
	return runErr
}

// testWL runs tools/build_and_test.wl with wolframscript (WOLFRAMSCRIPT
// overrides the command, KERNEL chooses the kernel, GOLINK_MODULE is set to
// the repository for GoCompile), then writes a badge from
// the summary line of tests/wl/golink_tests_results.txt. It fails if the
// tests failed.
func testWL(badge string) error {
	ws := strings.Trim(os.Getenv("WOLFRAMSCRIPT"), `"' `)
	if ws == "" {
		ws = "wolframscript"
	}
	args := []string{"-file", filepath.Join("tools", "build_and_test.wl")}
	if kernel := strings.Trim(os.Getenv("KERNEL"), `"' `); kernel != "" {
		if _, err := os.Stat(kernel); err != nil {
			return fmt.Errorf("kernel not found: %s (set WL to an installed version, or WOLFRAM_DIR or KERNEL)", kernel)
		}
		args = append(args, "-local", kernel)
	}
	// the results of an earlier run must not pass for these
	results := filepath.Join("tests", "wl", "golink_tests_results.txt")
	if err := os.Remove(results); err != nil && !os.IsNotExist(err) {
		return err
	}
	cmd := exec.Command(ws, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// GoCompile in the tests builds against this repository, not the
	// published module
	if root, err := os.Getwd(); err == nil {
		cmd.Env = append(os.Environ(), "GOLINK_MODULE="+root)
	}
	runErr := cmd.Run()
	if _, ok := runErr.(*exec.Error); ok {
		return fmt.Errorf("cannot run %s: %v (install it or set WOLFRAMSCRIPT to its path)", ws, runErr)
	}
	data, err := os.ReadFile(results)
	if err != nil {
		if runErr != nil {
			return fmt.Errorf("the tests did not finish (wolframscript: %v)", runErr)
		}
		return err
	}
	m := regexp.MustCompile(`(\d+) passed, (\d+) failed`).FindSubmatch(data)
	if m == nil {
		return fmt.Errorf("%s: no summary line", results)
	}
	pass, _ := strconv.Atoi(string(m[1]))
	fail, _ := strconv.Atoi(string(m[2]))
	value, color := fmt.Sprintf("%d passed", pass), "#4c1"
	if fail > 0 {
		value, color = fmt.Sprintf("%d passed, %d failed", pass, fail), "#e05d44"
	}
	if err := writeBadge(badge, "Wolfram tests", value, color); err != nil {
		return err
	}
	if runErr != nil {
		return fmt.Errorf("tests in the Wolfram Language: %d passed, %d failed, but wolframscript ended with an error: %v", pass, fail, runErr)
	}
	if fail > 0 {
		return fmt.Errorf("tests in the Wolfram Language: %d passed, %d failed", pass, fail)
	}
	return nil
}

// kernelCandidates lists where the kernel of a version may be installed: in
// dir if given, otherwise in the standard folders of Mathematica, Wolfram
// (the name of Mathematica since 14.1) and the Wolfram Engine.
func kernelCandidates(goos, version, dir string) []string {
	exe := filepath.Join("Executables", "WolframKernel")
	bases := []string{"/usr/local/Wolfram/Mathematica", "/usr/local/Wolfram/Wolfram", "/usr/local/Wolfram/WolframEngine"}
	if goos == "windows" {
		exe = "WolframKernel.exe"
		root := `C:\Program Files\Wolfram Research`
		bases = []string{root + `\Mathematica`, root + `\Wolfram`, root + `\Wolfram Engine`}
	}
	if dir != "" {
		bases = []string{dir}
	}
	var out []string
	for _, b := range bases {
		out = append(out, filepath.Join(b, version, exe))
	}
	return out
}

// kernel prints the path of the kernel of an installed version, or fails
// listing where it looked.
func kernel(version, dir string) error {
	cands := kernelCandidates(runtime.GOOS, version, dir)
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			fmt.Println(c)
			return nil
		}
	}
	return fmt.Errorf("no Wolfram Language %s in:\n  %s", version, strings.Join(cands, "\n  "))
}

func clean() error {
	for _, p := range []string{"dist", "coverage.out", "coverage.html",
		filepath.Join("paclet", "GoLink", "Resources", "bin"),
		filepath.Join("tests", "wl", "golink_tests_results.txt")} {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
		fmt.Println("removed", p)
	}
	return nil
}

// writeBadge writes a badge in the flat style of shields.io. Text widths are
// estimated from the average width of Verdana 11 px, which is close enough
// for short labels.
func writeBadge(path, label, value, color string) error {
	w := func(s string) int { return 10 + int(6.5*float64(len(s))+0.5) }
	lw, vw := w(label), w(value)
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" role="img" aria-label="%[3]s: %[4]s">
<title>%[3]s: %[4]s</title>
<linearGradient id="s" x2="0" y2="100%%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>
<clipPath id="r"><rect width="%[1]d" height="20" rx="3" fill="#fff"/></clipPath>
<g clip-path="url(#r)"><rect width="%[2]d" height="20" fill="#555"/><rect x="%[2]d" width="%[5]d" height="20" fill="%[6]s"/><rect width="%[1]d" height="20" fill="url(#s)"/></g>
<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">
<text x="%[7]d" y="15" fill="#010101" fill-opacity=".3">%[3]s</text><text x="%[7]d" y="14">%[3]s</text>
<text x="%[8]d" y="15" fill="#010101" fill-opacity=".3">%[4]s</text><text x="%[8]d" y="14">%[4]s</text>
</g>
</svg>
`, lw+vw, lw, label, value, vw, color, lw/2, lw+vw/2)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
		return err
	}
	fmt.Println("badge:", path)
	return nil
}
