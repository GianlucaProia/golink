# Changelog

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
