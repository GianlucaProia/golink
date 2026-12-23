# Roadmap

What may come next in GoLink. Nothing here is a promise: the order can
change, and an item is done only when it has its tests on Mathematica 12.1
and Wolfram Engine 15.0. What is already released is in
[CHANGELOG.md](CHANGELOG.md).

Utility: how much an item helps in real uses (simulations, data analysis,
numerical models). Effort: *low* is a rule in the translator of GoCompile,
*medium* also needs a helper in Go, *high* more than that.

## 0.11.0 (planned)

Released in 0.10.0: the helpers of GoCompile in a Go package
(`golink/gocompile`), imported by the generated programs instead of being
appended to every source.

1. Done: interruption of long loops in compiled functions: `Abort` and
   `TimeConstrained` stop the loop in Go too, through the context of the call.
2. Done: random numbers in GoCompile (section 1 below).
3. Reductions on lists: `Max`/`Min` of a vector, `Mean`, `Norm`, `Range`,
   `Accumulate` (section 2).
4. Arithmetic on matrices and `Transpose` (section 3).
5. `Which`, `Switch`, `Return` (section 4).
6. Several functions in one program, with one call of GoCompile.

With these, a parallel Monte Carlo simulation is a natural example.

## GoCompile: functions of the Wolfram Language

### 1. Random numbers (done for 0.11.0, with `UniformDistribution` too)

| Function | Utility | Effort | Notes |
|---|---|---|---|
| `RandomReal[]`, `RandomReal[{a, b}]`, `RandomReal[{a, b}, n]` | high | medium | Monte Carlo and stochastic simulations; in `ParallelTable` every goroutine needs its own generator |
| `RandomInteger[{a, b}]`, `RandomInteger[{a, b}, n]` | high | medium | as above |
| `RandomVariate[NormalDistribution[m, s]]` | medium | medium | Gaussian noise, with `rand.NormFloat64` |
| `SeedRandom[n]` | medium | low | repeatable results |

The numbers are random as in the Wolfram Language, but not the same: the
generator of Go is another one. The tests compare statistics, not values.

### 2. Reductions and statistics on lists

| Function | Utility | Effort |
|---|---|---|
| `Max[v]`, `Min[v]` (now only between numbers) | high | low |
| `Mean[v]`, `Norm[v]` | high | low |
| `Range[n]`, `Range[a, b, d]` | high | low |
| `Accumulate[v]`, `Differences[v]`, `Reverse[v]` | medium | low |
| `Total[m]` of a matrix (sums of the columns) | medium | low |
| `Variance`, `StandardDeviation` | medium | low |
| `Sort[v]`, `Ordering[v]` | medium | medium |

### 3. Matrices

| Function | Utility | Effort | Notes |
|---|---|---|---|
| elementwise arithmetic on matrices (`m + n`, `2 m`, `m - 1`) | high | medium | |
| `Transpose`, `Dimensions`, `IdentityMatrix` | high | low | |
| powers and functions of vectors and matrices (`v^2`, `Abs[v]`, `Exp[m]`) | high | medium | |
| `LinearSolve`, `Inverse`, `Det` | medium | high | numerically delicate: the Wolfram Language is better at them |

### 4. Control flow and functions

| Function | Utility | Effort | Notes |
|---|---|---|---|
| `Which`, `Switch` | high | low | |
| `Return` | medium | low | |
| `Nest`, `NestWhile`, `FixedPoint` with pure functions | high | medium | iterations until convergence |
| `Map[f, v]` and `Fold` with pure functions (`#^2 &`) | medium | medium | |
| `Piecewise`, `Clip`, `Sign`, `UnitStep` | medium | low | |

### 5. Special functions

| Function | Utility | Effort | Notes |
|---|---|---|---|
| `ArcSinh`, `ArcCosh`, `ArcTanh`, `Log2`, `Log10` | medium | low | |
| `Gamma`, `LogGamma`, `Erf`, `Erfc` | medium | low | in the `math` package of Go |
| `BesselJ[n, x]` | low | low | integer `n`, with `math.Jn` |

### 6. Left out on purpose

Complex numbers, lists of Booleans or strings, ragged lists, patterns and
rules, and all the symbolic functions (`Integrate`, `Solve`, `DSolve`). They
would make the translator much larger for few uses; for them the Wolfram
Language is the right tool. The results of symbolic functions can be
compiled: a closed form found by `Integrate` or `DSolve` is a numerical
expression.

## GoCompile: infrastructure

| Item | Utility | Effort |
|---|---|---|
| interruption of long loops (`Abort`, `TimeConstrained`) through the context (done for 0.11.0) | high | medium |
| several functions in one program; calls between them | high | medium (high for the calls) |
| helpers in a Go package (`golink/gocompile`) with their own Go tests (done in 0.10.0) | high | low |
| error messages that show the part not supported and suggest a way | medium | low |
| compiled functions that send values as a stream (progress of a simulation) | medium | high |

## GoLink

| Item | Utility | Effort | Notes |
|---|---|---|---|
| object handles: Go values with a state (connections, clients, simulations) kept in Go and used from the Wolfram Language through a reference | high | high | the main piece still missing to compare with J/Link |
| asynchronous calls: `GoSubmit` gives a future at once, `GoWait` collects the result; the notebook stays free | high | medium | the Go side already runs calls in parallel |
| a client in Go for the Wolfram Language: a Go service that uses a pool of Wolfram kernels, restarting the ones that fail | medium | high | a project of its own, perhaps a separate package |
| publication in the Wolfram Language Paclet Repository | medium | low | needs a desktop version 13 or later with notebooks |
| an industrial example: Modbus or S7 data streamed into the Wolfram Language | medium | medium | |
| profiling of Go programs (pprof) | low | low | |

## Wolfram Language 15.0 on Windows

The slow TCP sockets and the crash at the first `SocketConnect` (see
[Known limitations of Wolfram Language 15.0](README.md#known-limitations-of-wolfram-language-150))
were reported to Wolfram. GoLink works around them; the workarounds can go
when they are fixed.
