# Changelog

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
