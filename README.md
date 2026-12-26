# GoLink

[![CI](https://github.com/GianlucaProia/golink/actions/workflows/ci.yml/badge.svg)](https://github.com/GianlucaProia/golink/actions/workflows/ci.yml)
[![Coverage](.github/badges/coverage.svg)](#development)
[![Wolfram tests](.github/badges/wolfram-tests.svg)](#development)

**Call Go functions from the Wolfram Language, in the style of J/Link.**

You write ordinary Go functions, register them with one line, and call them
from a notebook as if they were Wolfram Language functions:

```go
func Add(a, b float64) float64 { return a + b }

func main() {
    golink.Export("Add", Add)
    golink.Run()
}
```

```wolfram
Needs["GoLink`"]
link = GoLinkStart["myprogram.exe"];
Add[2, 3]           (* 5. — computed in Go *)
?Add                (* Add[float64, float64] → float64   (Go function) *)
GoLinkStop[link]
```

GoLink provides:

- **Automatic conversion** between Go values and Wolfram Language expressions:
  numbers, strings, lists, packed arrays, `NumericArray`, `ByteArray`,
  associations from maps and structs, big integers, complex numbers, dates
  (`DateObject` ↔ `time.Time`), errors.
- **Automatic symbols** with usage messages that show the Go signature.
- **Interruption and time limits**: *Abort Evaluation*, `TimeConstrained` and
  `TimeConstraint -> t` stop a call; a Go function that takes a
  `context.Context` is actually cancelled.
- **Streams from goroutines**: a Go function can keep sending values (for
  example a sensor or a PLC read every 100 ms) that you can plot live with
  `Dynamic`, with no data lost.
- **Isolation**: the Go program runs in its own process. A panic becomes a
  `Failure` with the Go stack (`failure["Stack"]`: function, file and line);
  a crash cannot take the kernel down.
- **Pure Go, no dependencies**: no cgo, no Wolfram libraries, one static
  executable per platform.

Status: version 0.12.0, tested with Mathematica 12.1.1 and Wolfram Engine 15.0 on
Windows 64-bit.
Other versions and platforms are expected to work but have not been tested yet.

## Install

1. Download `GoLink-0.12.0.paclet` from the
   [releases page](https://github.com/GianlucaProia/golink/releases) and install it once:
   ```wolfram
   PacletInstall["path/to/GoLink-0.12.0.paclet"]
   ```
2. Load it and try the bundled demo program:
   ```wolfram
   Needs["GoLink`"]
   link = GoLinkStart[GoLinkDemoExecutable[]];
   GoFunctions[link]
   ```
3. Open the tutorial: `GoLinkGettingStarted[]`.

The paclet ships the demo for Windows, Linux (x86-64, ARM64) and macOS
(Intel, Apple silicon).

## Writing your own Go program

```go
package main

import (
    "context"
    "errors"

    "github.com/GianlucaProia/golink"
)

type Summary struct {
    N    int
    Mean float64
}

// Plain function: arguments and results are converted automatically.
func Mean(xs []float64) (Summary, error) {
    if len(xs) == 0 {
        return Summary{}, errors.New("empty list")   // becomes a Failure
    }
    s := 0.0
    for _, x := range xs { s += x }
    return Summary{len(xs), s / float64(len(xs))}, nil   // becomes <|"N" -> ..., "Mean" -> ...|>
}

// Interruptible function: the context is supplied by GoLink and cancelled
// when the call is aborted. It is not an argument on the Wolfram side.
func Simulate(ctx context.Context, steps int) (float64, error) { ... }

// Stream: emit values until the Wolfram side stops the stream.
func Sensor(ctx context.Context, emit golink.Emitter, period float64) error { ... }

func main() {
    golink.Export("Mean", Mean)
    golink.Export("Simulate", Simulate)
    golink.Export("Sensor", Sensor)
    golink.Run()
}
```

Add the module with `go get github.com/GianlucaProia/golink`, build your program as
usual (`go build`) and start it with `GoLinkStart["path/to/program"]`.
For other platforms: `GOOS=linux GOARCH=amd64 go build`.

Allowed shapes:

| Go signature | Wolfram Language call |
|---|---|
| `func(args...) T`, `func(args...) (T, error)`, `func(args...) error`, `func(args...)` | `Name[args...]` |
| `func(ctx context.Context, args...) ...` | `Name[args...]`, interruptible |
| `func(args..., rest ...T) ...` | `Name[args..., r1, r2, ...]` |
| `func(ctx context.Context, emit golink.Emitter, args...) error` | `Name[args...]` returns a `GoStreamObject` |

### Documenting functions

Go keeps neither comments nor parameter names in the compiled program, so
`Export` takes them as options:

```go
golink.Export("Sensor", Sensor,
    golink.Doc("Simulates a plant sensor read every period seconds."),
    golink.Args("period"))
```

`?Sensor` in the Wolfram Language then shows

```
Sensor[period float64] → error   (Go stream: returns a GoStreamObject)
Simulates a plant sensor read every period seconds.
```

`GoFunctions[link]` lists the descriptions too, and conversion errors name the
argument (`argument period of Sensor: ...`). `Args` names only the arguments the
caller passes, not the `context.Context` and the `Emitter`; for a variadic
function the last name stands for all the remaining values. Both options are
optional, and `Export` panics at startup if the number of names is wrong.

### Type conversion

| Go | Wolfram Language |
|---|---|
| `nil`, nil pointer | `Null` |
| `bool` | `True`, `False` |
| integers, `*big.Int` | `Integer` |
| `float32`, `float64` | `Real` |
| `complex64`, `complex128` | `Complex[re, im]` |
| `string` | `String` |
| `[]byte` | `ByteArray` |
| `time.Time` | `DateObject` (time zone as an offset in hours) |
| rectangular numeric slices (`[]float64`, `[][]int32`, ...) | packed arrays |
| other slices | `List` |
| maps | `Association` (keys sorted) |
| structs | `Association` of exported fields; tag `` `wxf:"name,omitempty"` ``, `` `wxf:"-"` `` skips |
| `error` | `Failure["GoError", ...]` |
| `wxf.Expr` | any expression, unchanged |

Conversions also work in the other direction, with checks: an `Integer` can be
passed where Go expects a `float64`, a list of numbers where it expects a slice,
an `Association` where it expects a struct or a map.

A `DateObject` argument becomes a `time.Time`. A date with a coarser
granularity (`DateObject[{2026, 12}]`, a month) starts at the beginning of the
period; the time zone can be an offset (`TimeZone -> 1`), an IANA name
(`TimeZone -> "Europe/Rome"`, with summer time) or absent, which means the
local zone. Only the Gregorian calendar is accepted. The time zone database is
embedded in the Go program (`time/tzdata`, about 450 KB), so named zones work
also where Go is not installed. A `time.Time` result comes back as a
`DateObject` with the same wall clock and offset. With a parameter of type
`any` a `DateObject` stays an expression.

## Interruption and time limits

```wolfram
GoCall[link, "Simulate", 10^9, TimeConstraint -> 2]   (* Failure["GoTimeout", ...] after 2 s *)
TimeConstrained[Simulate[10^9], 2]                    (* $Aborted after 2 s *)
Simulate[10^9]                                        (* Evaluation ▸ Abort Evaluation *)
```

In all three cases the kernel returns at once and Go is told to cancel. A
function with a `context.Context` stops; one without it finishes in the
background and its late result is discarded. The link stays usable.

## Streams

```wolfram
s = Sensor[0.1, "MaxItems" -> 300];
Dynamic[ListLinePlot[GoStreamData[s][[All, {"t", "Temperature"}]]]]
GoStreamStatus[s]     (* <|"Status" -> "Running", "Count" -> 1234, "Lost" -> 0, ...|> *)
GoStreamStop[s]
```

Values wait in a buffer in Go (`"Buffer" -> n`, default 10000) and are
collected five times per second while the kernel is free. When the kernel is
busy the buffer keeps filling and nothing is lost unless it overflows, which
`"Lost"` reports. `"Handler" -> f` calls `f` on every value; `GoStreamRead[s]`
collects at once (useful in scripts).

## Output and logs

What a Go program writes on its standard output and standard error — with
`fmt.Println`, the `log` package or inside a library — is collected by GoLink,
one record per line, and printed under the cell that made the call. Before,
that output went nowhere; now a program can also no longer block by writing
more than the pipe to the kernel holds: when too many lines wait, the oldest
are dropped and counted.

For structured logs, `golink.Log` is a standard `*slog.Logger`:

```go
golink.Log.Info("register read", "addr", 40001, "value", v)
golink.Log.Warn("slow answer", "after", 1200*time.Millisecond)
```

Records below the chosen level are discarded in Go at almost no cost. The
others travel with the next message to the kernel, never on their own, and
arrive as associations:

```wolfram
GoLinkLog[link, 2]
(* Dataset of <|"Time" -> DateObject[...], "Level" -> "Info", "Message" -> "register read",
   "addr" -> 40001, "value" -> 217|>, ... *)

GoLinkLogLevel[link, "Debug"]          (* or GoLinkStart[..., "LogLevel" -> "Debug"] *)
GoLinkPrintLog[link, "Info"]           (* or GoLinkStart[..., "PrintLog" -> "Info"] *)
```

`GoLinkLog` keeps the last 1000 records per link. Two settings decide what you
see: the log level, in Go, decides which records are created and sent at all;
the print level, in the kernel, decides which of them are also printed under
the cell (at most 100 lines per message). By default output lines and Warn and
Error records are printed (`"PrintLog" -> True`, the same as `"Warn"`); a level
such as `"Info"` or `"Debug"` prints the records from that level up, and
`False` only collects them. The option
`"LogFile"` is something else: the internal log of GoLink itself, written to a
file, for debugging GoLink.

## Timing and status

Every call measures in Go how long the function ran. `"Timing" -> True`, as a
last argument of a call, returns it with the time of the whole call; the
difference is the cost of the link (sending the arguments and the result):

```wolfram
Mandelbrot[-0.753, -0.739, 0.098, 0.108, 840, 600, 3000, "Timing" -> True]
(* <|"Result" -> {...}, "GoTime" -> Quantity[0.39, "Seconds"], "TotalTime" -> Quantity[0.45, "Seconds"]|> *)
```

`GoLinkStatus[link]` describes the running program: uptime, Go version,
system, goroutines, memory (heap, total, garbage collections), running calls
and streams, waiting log records, log and print level, transport, and for each
function called so far the number of calls, errors and panics and the total,
mean and longest time in Go, as a Dataset.

`GoLinkStop[link]` ends the program and says how it ended:

```wolfram
GoLinkStop[link]
(* <|"Program" -> "golink-demo.exe", "Transport" -> "TCP", "Port" -> 52110,
     "StreamsClosed" -> 0, "Ending" -> "Quit", "ExitCode" -> 0, "SymbolsRemoved" -> 17|> *)
```

If the program had already ended by itself (a panic in a goroutine outside the
calls, which GoLink cannot turn into a `Failure`, a fatal error of the Go
runtime, `os.Exit`), did not end after the quit request and was killed, or
quit with an error, `GoLinkStop` still cleans up, gives a message and returns
a `Failure` with the exit code and the last lines of the standard error of the
program, which are also printed. A link already stopped gives
`GoLinkStop::notlinked`. `GoLinkStop[All]` stops every link.

## GoCompile (experimental)

`GoCompile` translates a typed Wolfram Language function into Go, builds it
and starts it, without writing Go by hand. The function is written as for
`Compile`:

```wolfram
f = GoCompile[{{x, _Real}, {n, _Integer}},
  Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s]];
f[0.5, 1000]
f["Source"]   (* the Go program *)
GoLinkStop[f]
```

The subset is the one of `Compile`: integers (`int64`), reals (`float64`)
and Booleans, and vectors and matrices of numbers (`{v, _Real, 1}`,
`{m, _Integer, 2}`); arithmetic and powers (elementwise on vectors and
matrices, also `a / b` and `v^w`), comparisons, `And`,
`Or`, `Not`; elementary functions and `Abs` (listable on vectors and matrices); `Mod`, `Quotient`,
`Min`, `Max`, `Floor`, `Round`, `Boole`; `Part` (from 1, negative from the
end), `Length`, `Total`, `Dot`, `ConstantArray`, `Table`; `Module` (every
variable with an initial value, which gives its type), `If`, `Do`, `While`,
`For` and assignments, also to parts (`v[[i]] = x`); `Which`, `Switch`
(forms: literal numbers or Booleans, alternatives of them, `_`) and `Return`
(not inside loops); on vectors `Max`, `Min`,
`Mean`, `Variance`, `StandardDeviation`, `Norm`, `Accumulate`, `Differences`,
`Reverse`, `Sort`, and `Range`, `Total` of a matrix, `Transpose`,
`Dimensions`, `IdentityMatrix`; random numbers
(`RandomReal`, `RandomInteger`, `RandomVariate` with `NormalDistribution` and
`UniformDistribution`, `SeedRandom`). Anything else, such as
`Integrate`, fails with a message: no Go code is better than wrong Go code.
Integers are 64-bit, as in Go: there are no big integers. A part that does
not exist gives a `Failure`, as other panics in Go.

Random numbers come from a generator of the call (PCG, from `math/rand/v2`):
random as in the Wolfram Language, but not the same numbers. In
`ParallelTable` every element has a generator of its own, drawn before the
goroutines start, so they never share one; after `SeedRandom[s]` the results
are the same at every call and on any number of cores. A Monte Carlo
estimate of Pi:

```wolfram
piEstimate = GoCompile[{{n, _Integer}},
  4. Total[ParallelTable[
      Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[]^2 <= 1, c++], {n}]; c],
      {16}]]/(16 n)];
piEstimate[10^6]   (* 3.1414... *)
```

The loops (`Do`, `While`, `For`, `Table`, `ParallelTable`) check at every
iteration whether the call was cancelled: Abort Evaluation, `TimeConstrained`
and `TimeConstraint` stop the computation in Go too, not only the wait in the
Wolfram Language. A function with loops takes the context of the call and
returns an error when it is interrupted; the check is one atomic load, not
measurable in a Mandelbrot loop.

What Go does not have, or does differently, the generated code takes from the
package `gocompile` of the golink module, imported as `gc`: `gc.Ix` for `Part`
(from 1, negative from the end), `gc.ModInt` and `gc.QuotInt` with the signs of
the Wolfram Language, arithmetic on vectors, `gc.Dot`, `gc.ConstV`, copies of
lists, `gc.ParallelFor` for `ParallelTable`, `gc.Stop` for interruptions and
`gc.Rand` for random numbers. The package has its own Go
tests; it is not meant to be used by hand, and can change between versions.

`ParallelTable` computes the elements of its first iterator on one goroutine
per core, without subkernels:

```wolfram
mandelbrot = GoCompile[{{w, _Integer}, {h, _Integer}, {maxIter, _Integer}},
  ParallelTable[
   Module[{cr = -2. + 3. (i - 1)/(w - 1), ci = -1. + 2. (j - 1)/(h - 1),
     zr = 0., zi = 0., k = 0, t = 0.},
    While[k < maxIter && zr^2 + zi^2 <= 4.,
     t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];
    k], {j, h}, {i, w}]];
ArrayPlot[mandelbrot[600, 400, 200]]
```

In a script, load GoLink with `Needs["GoLink`"]` as a statement of its own,
before the code that uses `GoCompile`: the Wolfram Language reads a whole
expression (a `Module`, say) before evaluating it, so a `Needs` inside the same
expression comes too late, `GoCompile` is created in `Global`` and its
arguments are evaluated. In a notebook every cell is read when it is
evaluated, and there is no such problem.

Inside `ParallelTable` only the variables of a `Module` inside it can change:
the goroutines never write the same variable.

`make bench-gocompile` measures this function on a 600 x 400 grid with 200
iterations, on Windows with 4 cores. The times go from the call to the
result in the Wolfram Language, transfer included; the results of all the
methods are the same, point by point.

| | 12.1 | 15.0 |
|---|---|---|
| GoCompile, `ParallelTable` (goroutines) | 35 ms | 28 ms |
| GoCompile, `Table` (one core) | 92 ms | 84 ms |
| `Compile` to C, `Listable`, parallel | 259 ms | (no C compiler) |
| `Compile` (WVM), `Listable`, parallel | 1.1 s | 1.2 s |
| `ParallelTable` not compiled, 4 subkernels | 2.1 s | 2.1 s |
| `Table` not compiled | 3.6 s | 3.6 s |

The functions not compiled are measured on 1/16 of the points and scaled; the
4 subkernels take 5-7 s more to start, once per session. Most of the lead
over `Compile` to C comes from the loop over the grid, which runs inside the
Go program instead of one call per point; with little work per point and much
data to transfer the difference is smaller.

Go must be installed (`go` on the path, or the option `"GoExecutable"`).
Every function becomes a program of its own, named by the option `"Name"`
(also the name of the Go function; without it, `Compiled` and the start of a
hash of the function). The build is kept in
`$UserBaseDirectory/ApplicationData/GoLink/compiled` (or the option
`"CacheDirectory"`, or the environment variable `GOLINK_CACHE`) under a hash
of the source, so the same function is built once (`"Rebuild" -> True`
builds it again). `GoCompileClear[]` removes the programs kept, once their
functions are stopped with `GoLinkStop`. The program downloads the golink module of the
same version as the paclet, or uses a local copy given by the option
`"GoLinkModule"` or the environment variable `GOLINK_MODULE`.
`GoCompileSource` gives only the Go source, to keep or to build elsewhere:
the program runs without the Wolfram Language.

## Transports

| | TCP, 12.1 | ZMQ, 12.1 | TCP, 15.0 | ZMQ, 15.0 |
|---|---|---|---|---|
| small call | ~1.2 ms | ~6 ms | ~13 ms | ~14 ms |
| 8 MB round trip | ~1.6 s | ~0.25 s | ~6–7.5 s | ~0.25 s |

Measured by the test suite (`make test-wl`) on Windows 64-bit with
Mathematica 12.1.1 and Wolfram Engine 15.0; the numbers vary from run to run.
`"Transport" -> Automatic`, the default, chooses the faster one: ZMQ from
version 15, where sockets are slower (see below), and TCP before. Versions 13
and 14 are not measured and keep TCP. Choose explicitly with
`"Transport" -> "TCP"` or `"Transport" -> "ZMQ"`.

## How it works

```
Wolfram Language  ⇄  local socket (TCP or ZeroMQ), WXF messages  ⇄  Go program
```

- `GoLinkStart` starts the Go program with `StartProcess`. The program listens
  on `127.0.0.1` only, on a free port, and prints it.
- Every request and response is an association serialized with WXF, the format
  of `BinarySerialize`. The `wxf` package is a complete WXF implementation,
  checked byte for byte against Mathematica and fuzz-tested.
- Calls run concurrently in goroutines and carry an id. During a long call Go
  sends a progress message every 50 ms, so the kernel can check for aborts and
  time limits while waiting with fast blocking reads.
- The program ends when the link is closed or when the kernel quits.

The ZeroMQ side is a small built-in implementation of ZMTP 3.0, so there are no
external dependencies.

## Known limitations of Mathematica 12.1

Found while building GoLink; worked around in the paclet:

- `BinaryWrite` on a ZeroMQ socket sends only the first 1024 bytes of a message
  (GoLink uses `ZeroMQLink`ZMQSocketWriteMessage` instead).
- `ReadByteArray` on a socket blocks.
- `SocketReadyQ` costs about 16 ms on Windows when no data is waiting.
- `SocketListen` drops most of the data when messages arrive quickly, so
  streams are collected by polling instead of being pushed.

## Known limitations of Wolfram Language 15.0

Found on Wolfram Engine 15.0 for Windows; GoLink works around the first two:

- The first socket connection of a kernel crashes the kernel about once in
  seven times with TCP, more rarely with ZMQ. GoLink opens and closes a
  listening socket before its first connection, which prevents it (0 crashes
  in 70 fresh kernels, against 10 without).
- `BinaryWrite` on a TCP socket costs a few milliseconds per call plus about
  7.5 µs per byte: 64 KB take half a second and 8 MB hang. GoLink writes with
  `SocketWriteMessage` when it exists, and goes back to `BinaryWrite` if it
  fails (`SocketWriteMessage` is experimental and documented for web sockets
  only).
- `SocketReadMessage` on a TCP socket returns at most 8 KB at a time, so large
  results arrive more slowly than in 12.1.
- Each call takes about 10-15 ms with either transport, against 0.3-3 ms in
  12.1.
- Opening connections now and then crashes the kernel (0xc0000005) or blocks
  it in `SocketConnect`, mostly with many ZMQ links open at once: the tests of
  GoCompile, with a dozen programs open, stopped at the same point three times
  in seven runs, and never once they stopped each program after its test.
  Stop with `GoLinkStop` the programs you no longer need (GoCompile starts one
  for every function), or use `"Transport" -> "TCP"`. Never seen in 12.1.

## Compared with J/Link

GoLink cannot load arbitrary code at run time: Go is compiled, so the functions
you want to call must be registered with `Export` in a program you build. In
exchange it is small, starts in milliseconds, and its goroutines make
concurrency and live data straightforward.

## Repository

| Path | Contents |
|---|---|
| `export.go` | the Go package: `Export`, `Doc`, `Args`, calling the functions |
| `gocompile/` | the helpers of the programs generated by GoCompile |
| `protocol.go` | the messages exchanged with the Wolfram Language (keys, operations, stream states) |
| `session.go` | serving the requests of a connection: calls, streams, cancellation |
| `serve.go` | `Run`, command-line options, connections |
| `internal/transport/` | the two transports, usable only inside GoLink: TCP with a length prefix (`tcp.go`) and ZeroMQ, ZMTP 3.0 (`zmtp.go`) |
| `wxf/` | WXF encoder and decoder, `Marshal`/`Unmarshal` |
| `cmd/golink-demo/` | the demo program |
| `paclet/GoLink/` | the Wolfram Language paclet |
| `tests/wl/` | Wolfram Language test suite |
| `tools/build_and_test.wl` | makes the `.paclet`, installs it and runs the tests (from the repository or from the CI artifact) |
| `tools/builddemo/` | cross-compiles the demo for all platforms |
| `tools/golden.wl` | generates the WXF reference data used by the Go tests |
| `tools/make_notebook.py` | generates the Getting Started notebook |
| `CHANGELOG.md` | what each release added |

```
go test ./...                                    # Go tests (including byte-exact WXF checks)
go test ./wxf -run=xxx -fuzz=FuzzDeserialize     # fuzzing of the decoder
go run ./tools/builddemo                         # demo for all platforms into paclet/GoLink/Resources/bin
```

### Development

You need [Go](https://go.dev/dl/) and GNU make; the Wolfram Language targets
also need `wolframscript`, which comes with Mathematica and with the free
Wolfram Engine. On Windows: `winget install GoLang.Go` and
`winget install ezwinports.make`. In VS Code, the folder recommends the Go and
Wolfram Language extensions.

| Command | What it does |
|---|---|
| `make` | demo executables for all platforms and `dist/GoLink-<version>.paclet` |
| `make demo` | only the demo executables, into `paclet/GoLink/Resources/bin` |
| `make notebook` | regenerates `paclet/GoLink/Examples/GettingStarted.nb` from `tools/make_notebook.py` (needs Python) |
| `make test` | `test-go` and `test-wl` |
| `make check` | `test-go`, then `test-wl` and `lint-wl` on each version of `WL_ALL` (default `12.1 15.0`); stops at the first failure (`make -k check` goes on) |
| `make test-go` | Go tests with coverage; updates the coverage badge |
| `make test-wl` | builds, installs and tests the paclet with `wolframscript`; updates the Wolfram tests badge |
| `make cover` | opens the coverage report of the last `make test-go` in the browser |
| `make fmt` | formats the Go code |
| `make quality` | gofmt check, `go vet` and [staticcheck](https://staticcheck.dev) |
| `make lint-wl` | [CodeInspector](https://github.com/WolframResearch/codeinspector) on `GoLink.wl`, the tests and the scripts; fails on findings of severity Scoping, Warning, Error or Fatal |
| `make security` | [govulncheck](https://go.dev/doc/security/vuln/) (known vulnerabilities in the code and its dependencies) and [gosec](https://github.com/securego/gosec) |
| `make clean` | removes the build and test outputs |

CodeInspector comes with recent versions of the Wolfram Language. For
Mathematica 12.1, install it once in a notebook with
`PacletInstall["CodeParser"]; PacletInstall["CodeFormatter"]; PacletInstall["CodeInspector"]`.

`make help` lists them. Useful variables:

- `WL` to use an installed version of the Wolfram Language instead of the one
  `wolframscript` chooses: `make test-wl WL=12.1`, `make test-wl WL=15.0`. The
  version is looked for in the standard folders of Mathematica, Wolfram and
  the Wolfram Engine (on Windows `C:/Program Files/Wolfram Research/<product>/<version>`,
  on Linux `/usr/local/Wolfram/<product>/<version>`), and works with
  `test-wl`, `paclet` and `lint-wl`. For an installation elsewhere set
  `WOLFRAM_DIR` to the folder that holds the version folders, or `KERNEL` to
  the full path of the kernel; `go run ./tools/dev kernel 15.0` shows where
  it looks;
- `WOLFRAMSCRIPT` when `wolframscript` is not on the PATH:
  `make test-wl WOLFRAMSCRIPT="C:/Program Files/Wolfram Research/WolframScript/wolframscript.exe"`;
- `RACE=-race` to run the Go tests with the race detector, which needs a C
  compiler (the CI always uses it).

The two badges `coverage` and `Wolfram tests` are SVG files in
`.github/badges`, written by `make test-go` and `make test-wl` on your computer:
commit them together with the change they measure. The coverage counts the
statements of the packages `golink`, `wxf` and `internal/transport` covered by
the Go tests,
including the transports (over real loopback connections, with a ZMTP peer
written from the specification) and whole GoLink programs started as separate
processes, as `GoLinkStart` does. The Wolfram Language tests are not counted.

`tools/build_and_test.wl` also works without make: from a terminal with
`wolframscript -file tools/build_and_test.wl` (add `paclet` to build the
archive only), or in a fresh Mathematica kernel by opening and running it.

Without Go, push the change: the CI workflow builds the demo and publishes the
folder `GoLink-paclet-folder` as an artifact of the run (GitHub ▸ Actions ▸
the run ▸ Artifacts). Unzip it and run its `build_and_test.wl`.

Changes to `paclet/GoLink/Kernel/GoLink.wl` alone need no rebuild of the demo.

The Getting Started notebook is generated, not saved from Mathematica, so that
it stays small and readable on GitHub. To change it, edit the cells in
`tools/make_notebook.py` and run `make notebook`; the CI checks that the
committed notebook matches the script. Python is needed only for this (on
Windows: `winget install Python.Python.3.12`).

### Making a release

1. Update the version in `paclet/GoLink/PacletInfo.m`, `$GoLinkVersion` in
   `paclet/GoLink/Kernel/GoLink.wl` and `CHANGELOG.md`; commit and push.
2. Run `make quality`, `make test` and `make` (or test the CI artifact of that
   commit) and check that all tests pass.
3. Tag the commit: `git tag v0.13.0` and `git push origin v0.13.0`. The Release
   workflow runs the tests again and creates the GitHub release.
4. Attach `GoLink-<version>.paclet` to the release.

GitHub Actions runs `go vet`, `go test -race` and a short fuzzing session on
Linux, Windows and macOS for every push, with the latest Go release, and the
tests once more with Go 1.24, the minimum version in `go.mod`. The demo
executables of the CI artifact are built with the latest Go release.

## License

MIT, see [LICENSE](LICENSE).
