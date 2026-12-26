# Changelog

## 0.13.0 — unreleased

- GoCompile: `Which`, `Switch` and `Return`. `Which` and `Switch` work as
  values and as statements, as chains of `if` (so `Break` inside them still
  leaves the loop, as in the Wolfram Language); every test is computed only
  when the ones before are false, and the expression of `Switch` once. The
  forms of `Switch` are literal numbers or Booleans, alternatives of them and
  `_`. A value for which no test or form matches gives a `Failure`.
  `Return[x]` leaves the function, with `x` converted to the type of the
  result (`Return[0]` in a function of reals); it is refused inside loops,
  where in the Wolfram Language it leaves only the loop.

## 0.12.0 — 2026-12-27

- GoCompile: reductions and sequences on lists, as in the Wolfram Language.
  `Max` and `Min` of a vector, `Mean`, `Variance`, `StandardDeviation`
  (n - 1 in the denominator), `Norm`, `Total` of a matrix (the sums of the
  columns), `Range` of integers or reals (every element a + k d, so
  `Range[0., 1., 0.1]` has 11 elements), `Accumulate`, `Differences`,
  `Reverse`, `Sort`. An empty list where the Wolfram Language gives a
  message (`Max[{}]`, `Mean[{}]`) gives a `Failure`.
- GoCompile: arithmetic on matrices and powers of lists. `+`, `*`, `-` and
  `/` elementwise on matrices of the same shape and with numbers, division
  of a vector or matrix by another (`Differences[y]/Differences[t]`),
  elementwise powers (`v^2`, `v^0.5`, `2^v`, `v^w`, `1/v`, `E^m`), `Abs`
  and the elementary functions on matrices, `Transpose`, `Dimensions`,
  `IdentityMatrix`. A matrix of integers stays of integers (`p^3`, `2 p`).
- README: the crashes and blocks of Wolfram Language 15.0 with many ZMQ
  links open at once; the tests of GoCompile stop each program after its
  test, which avoids them.

## 0.11.0 — 2026-12-23

- GoCompile: random numbers. `RandomReal`, `RandomInteger` and
  `RandomVariate` with `NormalDistribution` and `UniformDistribution`, with
  ranges and dimensions as in the Wolfram Language, and `SeedRandom`. Every
  call has a generator of its own (`gc.Rand`, a PCG of `math/rand/v2`), and in
  `ParallelTable` every element too, so goroutines never share one and after
  `SeedRandom` the results do not depend on the number of cores. The numbers
  are not those of the Wolfram Language. A random value that the Go code would
  use twice (`x^2` as `x * x`, the middle of `a < b < c`) is drawn once.
- GoCompile: an interrupted call stops in Go too. Abort Evaluation,
  `TimeConstrained` and `TimeConstraint` used to stop only the wait in the
  Wolfram Language, while the loop went on in Go until the end. Now every
  loop (`Do`, `While`, `For`, `Table`, `ParallelTable`) checks at each
  iteration whether the call was cancelled (`gc.Stop`, one atomic load), and
  a function with loops takes the context of the call and returns an error
  when interrupted. Functions without loops are unchanged.
- `GoLinkStop` gives its messages again (`GoLinkStop::ended` and the others):
  in 0.9.1 and 0.10.0 they came out as `Message::name`, with the `Failure`
  right but no readable message.
- GoCompile of this version needs golink v0.11.0, or a local copy with
  `GOLINK_MODULE`: v0.10.0 does not have `gc.Stop` and `gc.Rand`.

## 0.10.0 — 2026-12-23

- The helpers of GoCompile are a Go package, `gocompile` in the golink
  module, with its own tests, instead of 250 lines appended to every
  generated program. The generated programs import it as `gc`
  (`gc.Ix`, `gc.ParallelFor`, ...), and `math` only when they use it: the
  source of a compiled function is now the function and a `main`.
  `Resources/GoCompile/helpers.go.txt` is gone. GoCompile of this version
  needs golink v0.10.0, or a local copy with `GOLINK_MODULE`.

## 0.9.1 — 2026-12

- `GoLinkStop` says how the program ended: an Association (program,
  transport, port, `"Ending" -> "Quit"`, exit code, streams closed, symbols
  removed) when it quit on request, otherwise a message and a `Failure` with
  the exit code and the last lines of the standard error of the program, also
  printed: when it had already ended by itself (a panic outside the calls, a
  fatal error, `os.Exit`), ended without answering, or was killed after 2 s.
  A link already stopped gives `GoLinkStop::notlinked` instead of being
  stopped again. `GoLinkStop[All]` stops every link.
- Demo: `Crash` ends the program with a panic outside the call, to see what
  `GoLinkStop` reports.

## 0.9.0 — 2026-12

GoCompile: typed Wolfram Language functions compiled into Go, with
ParallelTable on goroutines.


- Experimental `GoCompileSource[{{x, _Real}, {n, _Integer}}, body]`, written
  as for `Compile`: translates a typed Wolfram Language function into the source of a Go
  program that exports it with golink. The subset is the one of `Compile`:
  numbers and Booleans, arithmetic, comparisons, logic, elementary functions,
  `Module`, `If`, `Do`, `While`, `For`, assignments. Anything else fails with
  `GoCompileSource::unsupported`.
- Experimental `GoCompile`: the same translation, built with `go build`
  (kept under a hash of the source, so built once) and started; it gives a
  `GoCompiledFunction` to call as `f[x, n]`. Go must be installed.
  `GOLINK_MODULE` or the option `"GoLinkModule"` use a local copy of the
  golink module; `make test-wl` sets it to the repository.
- GoCompile names the program after `"Name"`, or `Compiled` and the start of
  a hash of the function, so that two functions never have programs of the
  same name. `"CacheDirectory"` and `GOLINK_CACHE` choose where the programs
  are kept; `GoCompileClear[]` removes them. The tests keep theirs in a
  temporary directory, removed at the end.
- GoCompile with lists: vectors and matrices of numbers as arguments, values
  and results; `Part` (also negative, also assigned), `Length`, `Total`,
  `Dot`, `ConstantArray`, `Table`, elementwise arithmetic and listable
  elementary functions on vectors. Lists are copied when assigned, as in the
  Wolfram Language. The helpers in Go are in
  `Resources/GoCompile/helpers.go.txt`.
- `ParallelTable` in GoCompile: the elements on one goroutine per core; a
  panic in a goroutine becomes a `Failure`. `make bench-gocompile` compares
  the Mandelbrot set written in the Wolfram Language with Go written by hand
  and with `Compile`.
- `make check` runs `lint-wl` on every version of `WL_ALL`; `lint-wl` goes
  through `tools/dev`, which reads the summary line, since with 12.1 the exit
  code of wolframscript is always 0.
- The analysis tools have fixed versions (staticcheck v0.8.2, govulncheck
  v1.11.0, gosec v2.31.0) instead of `@latest`.

## 0.8.1 — 2026-12

- `GoLinkStart` removes a symbol with the name of a Go function left without
  definitions in `Global`` (or the current context), for example by
  evaluating a cell before `GoLinkStart` or after `GoLinkStop`: it came first
  in `$ContextPath` and hid the Go function, which then returned unevaluated.
  A symbol with definitions is kept, with the message `GoLinkStart::hidden`.
- Release binaries built with Go 1.27.5.
- `make check`: Go tests, Wolfram tests on every version of `WL_ALL`
  (default `12.1 15.0`) and the Wolfram lint, one after the other.

## 0.8.0 — 2026-12

Automatic choice of the transport, timing of calls and status of the
program, dates. Go programs must be rebuilt with this version of the Go
package for `"Timing"` and `GoLinkStatus`.

- `"Transport" -> Automatic` is the new default of `GoLinkStart`: ZMQ from
  Wolfram Language 15, where an 8 MB round trip takes 0.25 s against 6–7 s
  with TCP (same latency), and TCP before, where it is faster for small calls.
  `"TCP"` and `"ZMQ"` work as before.
- Every call measures in Go how long the function ran. `"Timing" -> True` as
  a last argument of a call (`GoCall` or the symbol of the function) returns
  `<|"Result" -> ..., "GoTime" -> ..., "TotalTime" -> ...|>`.
- `GoLinkStatus[link]`: uptime, Go version, system, goroutines, memory,
  running calls and streams, waiting log records, log and print level,
  transport, and the statistics of each function called so far (calls,
  errors, panics, total, mean and longest time in Go).
- Dates: a `DateObject` argument converts to `time.Time` (any granularity,
  offset or IANA time zone, Gregorian calendar) and a `time.Time` result to a
  `DateObject` in the same time zone. The time zone database is embedded in
  Go programs (`time/tzdata`, about 450 KB). New demo function `AddHours`.
- Protocol 0.6.0: `"elapsed"` in the responses of calls, and the `status`
  request.

## 0.7.1 — 2026-12

Wolfram Language 15.0: no more crashes at the first connection, fast TCP
writes. In 12.1 nothing changes.

- Before its first connection GoLink opens and closes a listening socket, once
  per kernel, from version 13. In Wolfram Language 15.0 on Windows the first
  socket connection of a kernel crashed the kernel about once in seven times
  (0 crashes in 70 fresh kernels with this, against 10 without).
- TCP messages are written with `SocketWriteMessage`, in blocks of 1 MB, when
  it exists: in 15.0 `BinaryWrite` on a TCP socket writes about 130 KB/s, so an
  8 MB argument took about a minute or hung. If `SocketWriteMessage` fails,
  the link goes back to `BinaryWrite`.
- The 8 MB round-trip test fails above 20 s, so a slowdown like this one shows
  up as a failure.
- README: known limitations of Wolfram Language 15.0, and tested versions.
- `make test-wl`, `make paclet` and `make lint-wl` accept `WL=<version>` to
  run on an installed version of the Wolfram Language, such as `WL=12.1`,
  instead of the one `wolframscript` chooses. The version is looked for in
  the standard folders of Mathematica, Wolfram and the Wolfram Engine;
  `WOLFRAM_DIR` and `KERNEL` change the folder or give the full path of the
  kernel. `make test-wl` deletes the results of the previous run first, so a
  run that stops early is reported as such.

## 0.7.0 — 2026-12

Print level for the logs, and a new Getting Started notebook.

- `"PrintLog"` accepts a level as well as True and False: `"Debug"`, `"Info"`,
  `"Warn"` or `"Error"` prints the output of the program and the records from
  that level up. True is the same as `"Warn"`, as before; False prints nothing.
  A wrong value makes `GoLinkStart` fail before starting the program.
- `GoLinkPrintLog[link]` gives the print level of a link and
  `GoLinkPrintLog[link, setting]` changes it while the program runs, as
  `GoLinkLogLevel` does for the log level in Go. Debug and Info records are
  printed in gray and blue.
- The Getting Started notebook rewritten as a complete guide, in eleven
  sections: every feature with its Go code next to the Wolfram Language call,
  including panics and their stack, parallel computation (Mandelbrot), logs
  analysed as data, a second link with ZeroMQ and the options of GoLinkStart,
  how GoLink works, and how to write and build a program.

## 0.6.0 — 2026-12

Stack traces of panics.

- When a Go function panics, the Failure has the key `"Stack"`: the functions
  of the program from the panic to the exported function, each with
  `"Function"`, `"File"` and `"Line"`. The frames of the Go runtime that raise
  the panic and those of GoLink that make the call are left out. The message
  does not change. A returned error, which is an expected outcome, has no stack.
- The same for streams: `GoStreamStatus` has `"Stack"` when the stream
  function panicked.
- Protocol 0.5.0: error responses of a panic carry `"stack"`; compatible both
  ways (older paclets ignore it, and with older programs there is no stack).

## 0.5.0 — 2026-12

Output and logs of the Go program.

- What the program writes on its standard output and standard error
  (`fmt.Println`, the `log` package, libraries) is collected, one record per
  line, and printed under the evaluating cell. Before, it was never read: a
  program writing more than the pipe holds could block. Now the lines wait in
  a bounded buffer in Go; when it is full the oldest are dropped and counted.
  Before a call answers, the lines it printed are collected, so that they
  travel with its response and appear under its cell.
- `golink.Log`, a standard `*slog.Logger` with levels Debug, Info, Warn and
  Error. Records below the level are discarded in Go; the others arrive as
  associations with time (`DateObject`), level, message and attributes
  (durations as `Quantity[seconds, "Seconds"]`, errors as their text).
- `GoLinkLog[link]` and `GoLinkLog[link, n]`: the latest records as a Dataset.
  `GoLinkLogLevel[link]` and `GoLinkLogLevel[link, level]`: the minimum level.
  New `GoLinkStart` options `"LogLevel"` (default `"Info"`) and `"PrintLog"`
  (default `True`).
- The records travel with the next message to the kernel (responses,
  heartbeats, stream collections), never in a message of their own, so a busy
  log cannot block the program. Protocol 0.4.0: keys `"log"` and `"logLost"`,
  operations `"log"` and `"loglevel"`, option `-golink-log-level`. Compatible
  both ways: older paclets ignore the records, and with programs built with
  older versions `GoLinkLog` stays empty.
- Demo functions `Chatter` and `LogDemo`; a section on logs in the Getting
  Started notebook.

## 0.4.2 — 2026-12

Maintenance release: fixes, a refactoring of the Go package, many more tests
and tools for development. No new features; the protocol and the behaviour do
not change, and programs built with 0.4.1 keep working with this paclet and
the other way round.

### Fixes

- Values quoted in conversion errors are cut at a character boundary, so that
  the message sent to the Wolfram Language stays valid UTF-8 (before, a value
  with accented letters could be cut in the middle of a character).
- The function list (`GoFunctions`, usage messages) read the registry of
  exported functions after releasing its lock.
- `GoLink.wl`: an unused pattern name in `request`, and the operator character
  `\[RightArrow]` inside the usage strings (now built from its character
  code); both found by CodeInspector.

### Go package

- `golink.go` (770 lines) split into `export.go`, `protocol.go`, `session.go`
  and `serve.go`; the transports moved to the package `internal/transport`
  (`tcp.go`, `zmtp.go`), which other modules cannot import.
- Named constants instead of literals: keys, operations and stream states of
  the protocol (with a `streamStatus` type), the ZMTP greeting layout, frame
  flags, socket types and commands, the command-line options, the heartbeat
  interval and the read buffer size.
- Calls and streams share one helper for their cancellation; the formatting of
  argument types is shared by the usage messages and the function list; an
  unused WaitGroup removed; a variable named `max` no longer hides the builtin.
- The two's complement conversions of the WXF codec are collected in
  `wxf/bits.go`; every intentional case flagged by gosec or staticcheck
  carries a comment with its reason.

### Tests

- Go tests for the transports (TCP framing; the ZMTP handshake for REQ, DEALER
  and PAIR peers, long and multi-part frames, PING, malformed input), for
  `serve` on both transports, and for whole programs started as separate
  processes, as `GoLinkStart` does (call, quit, stdin closed, log file,
  unknown transport). Coverage of the Go tests from 68% to 80%.
- A test checks that `GoLink.wl` uses the same protocol names as the Go
  package, so that a name changed on one side only fails in CI.
- A test of unexported struct fields now really checks them.

### Development

- `Makefile`: `make` (demo and paclet), `make test`, `make test-go`,
  `make test-wl`, `make cover`, `make fmt`, `make quality`, `make lint-wl`,
  `make security`, `make notebook`, `make clean`; it works with cmd.exe on
  Windows as well as with sh. Helpers in `tools/dev`.
- `make quality`: gofmt, `go vet`, staticcheck. `make security`: govulncheck
  and gosec. `make lint-wl`: CodeInspector on the Wolfram Language code.
- `tools/build_and_test.wl` runs from a terminal with `wolframscript`, with an
  exit code, and with a `paclet` argument to build the archive only.
- Coverage and Wolfram tests badges (SVG files written by `make test-go` and
  `make test-wl`) and the CI badge at the top of the README.
- The Getting Started notebook is generated by `tools/make_notebook.py`
  (`make notebook`); a CI job checks that the committed notebook matches it.
- CI and release use the latest Go release instead of Go 1.24, which no longer
  receives security fixes; the tests also run once with Go 1.24, the minimum
  version in `go.mod`.
- `.gitattributes` keeps Unix line endings; VS Code recommends the Go and
  Wolfram Language extensions; `tools/setmodule` removed.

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
