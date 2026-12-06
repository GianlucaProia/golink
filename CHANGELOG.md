# Changelog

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
