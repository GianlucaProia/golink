# Changelog

## Unreleased

- `make lint-wl`: static analysis of the Wolfram Language code with
  CodeInspector (`tools/lint.wl`). It found an unused pattern name in
  `request` (now `GoLinkObject[_]`), the operator character `\[RightArrow]`
  inside the usage strings (now built from its character code) and a
  shadowed `With` variable in the tests.

## Unreleased

Refactoring of the Go package; the behaviour and the protocol do not change.

- `golink.go` (770 lines) split into `export.go`, `protocol.go`, `session.go`
  and `serve.go`; the transports moved to the package `internal/transport`
  (`tcp.go`, `zmtp.go`), which other modules cannot import, with their tests.
- Named constants instead of literals: the keys, operations and stream states
  of the protocol (with a `streamStatus` type), the ZMTP greeting layout,
  frame flags, socket types and commands, the command-line options, the
  heartbeat interval and the read buffer size.
- Calls and streams share one helper to register and release their
  cancellation; the formatting of argument types is shared by the usage
  messages and the function list.
- A test checks that `GoLink.wl` uses the same protocol names as the Go
  package, so that a name changed on one side only fails in CI.
- Fixes: the function list read the registry after releasing its lock; an
  unused WaitGroup removed; a variable named `max` no longer hides the builtin;
  values quoted in conversion errors are cut at a character boundary, so that
  the message stays valid UTF-8.

## Unreleased

Development tools only; the paclet does not change.

- Go tests for the transports: TCP framing, the ZMTP handshake for REQ,
  DEALER and PAIR peers, long and multi-part frames, PING, malformed input;
  `serve` end to end on both transports; whole programs started as separate
  processes (call, quit, stdin closed, log file, unknown transport). Coverage
  from 68% to 80%.
- `serve` receives the action for a closed stdin as a parameter and the
  command-line options are read by `parseOptions`, so that both can be tested;
  connections are closed through their transport. No change in behaviour.
- `tools/setmodule` removed: it set the module path once, before the
  repository existed, and is no longer needed.
- `make notebook` regenerates the Getting Started notebook from
  `tools/make_notebook.py`; the script works from any folder and writes Unix
  line endings. A CI job checks that the committed notebook matches it
  (`python tools/make_notebook.py --check`).
- `Makefile` with `make` (demo and paclet), `make test`, `make test-go`,
  `make test-wl`, `make cover`, `make fmt`, `make quality`, `make security`
  and `make clean`. The recipes call Go and `wolframscript` directly, so they
  work with cmd.exe on Windows as well as with sh.
- `tools/dev`: gofmt check, coverage badge, Wolfram tests badge, clean.
- `tools/build_and_test.wl` runs from a terminal with `wolframscript`, with an
  exit code for the test result and a `paclet` argument to build the archive only.
- CI, coverage and Wolfram tests badges at the top of the README; the last
  two are SVG files in `.github/badges`.
- `.gitattributes` keeps Unix line endings; VS Code recommends the Go and
  Wolfram Language extensions.
- CI and release workflows use the latest Go release (`stable`) instead of
  Go 1.24, which no longer receives security fixes; the tests also run once
  with Go 1.24, the minimum version in `go.mod`.
- Findings of staticcheck and gosec reviewed: none was a bug. The two's
  complement conversions of the WXF codec are collected in `wxf/bits.go`, and
  every intentional case carries a `#nosec` or `lint:ignore` comment with its
  reason. A test of unexported struct fields now really checks them.

## 0.4.1 — 2026-12

Demo program only.

- New demo function `Mandelbrot`: escape-time values of the Mandelbrot set,
  computed in parallel by one goroutine per core, interruptible. An example of
  a loop-heavy computation that suits Go.

## 0.4.0 — 2026-12

Documentation of Go functions, visible in the Wolfram Language.

- `golink.Export` takes options: `golink.Doc(text)` sets a description and
  `golink.Args(names...)` names the arguments.
- Usage messages of the automatic symbols show argument names, Go types and the
  description: `?Sensor` gives `Sensor[period float64] → error` followed by the text.
- `GoFunctions` shows the description next to the name, and the argument names.
- Error messages name the argument (`argument b of Add: ...`); a wrong number of
  arguments also shows the expected call form.
- Protocol 0.3.0: the function list carries `ArgumentNames` and `Description`.
  Compatible both ways: older paclets ignore the new fields, and programs built
  with older versions of the Go package show the usage as before.
- Every function of the demo program is documented.

## 0.3.1 — 2026-12

Tooling only; no change to the Go package or to the paclet functions.

- `tools/build_and_test.wl` runs both from `tools/` in the repository and from
  the paclet-folder artifact, and explains what is missing (demo not built,
  wrong folder, kernel already using GoLink).
- The CI workflow publishes the paclet folder with the demo for every platform
  as an artifact of each run, so a change can be tested without installing Go.
- Releases no longer carry the paclet-folder zip: only the `.paclet`.
- README: how to try a change and how to make a release.

## 0.3.0 — 2026-12

First public version.

- Go package `golink`: `Export` any Go function, `Run` the service.
- Automatic conversion between Go values and Wolfram Language expressions
  (package `wxf`, checked byte for byte against Mathematica 12.1 and fuzz-tested).
- Wolfram Language paclet `GoLink`: `GoLinkStart`, `GoCall`, automatic symbols
  with usage messages, `GoFunctions`, `GoLinkStop`.
- Interruption and time limits (Abort Evaluation, `TimeConstrained`,
  `TimeConstraint`), with real cancellation of Go functions that take a
  `context.Context`.
- Streams from goroutines (`golink.Emitter`, `GoStreamStart`, `GoStreamData`,
  `GoStreamStatus`, `GoStreamStop`), buffered in Go and collected without loss.
- Two transports: TCP with length prefix (default) and ZeroMQ (built-in ZMTP 3.0).
- Demo program for Windows, Linux and macOS; Getting Started notebook.
- Tested with Mathematica 12.1.1 on Windows 64-bit.
