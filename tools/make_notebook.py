"""Generates paclet/GoLink/Examples/GettingStarted.nb.

The notebook is generated instead of being saved from Mathematica, so that the
file stays small and readable on GitHub, without the cache, the window settings
and the change times that the front end adds. Edit the cells here, then run

    make notebook            (or: python tools/make_notebook.py)

    python tools/make_notebook.py --check

only checks that the committed notebook matches this script (the CI runs it).
"""

import os
import sys

cells = [
 ("Title", "GoLink — Getting Started"),
 ("Subtitle", "Call Go functions from the Wolfram Language"),
 ("Text", "GoLink connects the Wolfram Language to programs written in Go, in the style of J/Link. You write ordinary Go functions; GoLink starts the program, and every function becomes a Wolfram Language symbol. Arguments and results are converted automatically, calls can be interrupted, Go can send streams of values, and the output and logs of the program appear in the notebook."),
 ("Text", "This notebook uses the demo program included in the paclet, already compiled for Windows, Linux and macOS: you do not need Go to run it. Evaluate the cells in order. Next to each example is the Go code of the demo function it calls, so you can see both sides."),

 ("Section", "1. Start a Go program"),
 ("Input", 'Needs["GoLink`"]\n$GoLinkVersion'),
 ("Text", "GoLinkStart starts the program, connects to it over a local socket and defines a symbol for every function it exports. GoLinkDemoExecutable[] gives the path of the demo program for this computer."),
 ("Input", "link = GoLinkStart[GoLinkDemoExecutable[]]"),
 ("Text", "GoFunctions lists what the program offers: description, argument names and Go types, results, and whether a function can be interrupted or is a stream."),
 ("Input", "GoFunctions[link]"),
 ("Text", "The symbols live in a context named after the program, here GolinkDemo`, which is added to $ContextPath. GoLink never redefines a built-in symbol: a function with the name of one is left to GoCall, with a message. A symbol with the same name in Global` would come first: if it has no definitions, as one left by evaluating Greet before GoLinkStart, it is removed; if it has definitions, it is kept, with a message."),
 ("Input", "Context[Add]"),

 ("Section", "2. Call Go functions"),
 ("Input", "Add[2, 3]"),
 ("Text", "Every symbol has a usage message, built from the Go signature and the documentation written in the program:"),
 ("Input", "?Add"),
 ("Text", "On the Go side this is all the code: an ordinary function, registered with Export, with a description and the names of its arguments."),
 ("Program", """func Add(a, b float64) float64 { return a + b }

func main() {
    golink.Export("Add", Add,
        golink.Doc("Adds two numbers."),
        golink.Args("a", "b"))
    // ... the other functions ...
    golink.Run()
}"""),
 ("Text", "GoCall is the explicit form of a call, useful when symbols are not defined, or with a time limit (section 5):"),
 ("Input", 'GoCall[link, "Add", 2, 3]'),

 ("Section", "3. From Go values to Wolfram Language expressions"),
 ("Text", "Arguments and results are converted in both directions:"),
 ("Item", "numbers, strings (any language), booleans, and lists of them;"),
 ("Item", "slices of numbers ↔ packed arrays, without conversion element by element;"),
 ("Item", "structs → associations, with the field names as keys (renamed with wxf tags);"),
 ("Item", "maps ↔ associations;"),
 ("Item", "time.Time ↔ DateObject, with the time zone;"),
 ("Item", "errors → Failure objects;"),
 ("Item", "wxf.Expr ↔ any expression, unchanged."),
 ("Input", 'Greet["Wolfram"]'),
 ("Text", "A struct comes back as an Association:"),
 ("Program", """type Summary struct {
    N    int
    Mean float64
    Min  float64
    Max  float64
}

func Stats(xs []float64) (Summary, error) {
    if len(xs) == 0 {
        return Summary{}, errors.New("empty list")
    }
    // ... count, mean, minimum and maximum ...
}"""),
 ("Input", "Stats[RandomReal[{0, 10}, 10^5]]"),
 ("Text", "A slice of slices of numbers comes back as a packed matrix:"),
 ("Input", "m = Matrix[4];\nMatrixForm[m]\nDeveloper`PackedArrayQ[m]"),
 ("Text", "A variadic function takes any number of arguments, and a map comes back as an Association:"),
 ("Program", """func TallyWords(words ...string) map[string]int"""),
 ("Input", 'TallyWords["go", "Go", "wolfram", "GO", "mathematica"]'),
 ("Text", "A DateObject arrives in Go as a time.Time, and a time.Time comes back as a DateObject in the same time zone. Dates with a coarser granularity, such as a day or a month, start at the beginning of the period; a named time zone such as \"Europe/Rome\" knows summer time:"),
 ("Program", """func AddHours(date time.Time, hours float64) time.Time {
    return date.Add(time.Duration(hours * float64(time.Hour)))
}"""),
 ("Input", 'AddHours[Now, 36]'),
 ("Input", 'AddHours[DateObject[{2026, 3, 28, 12, 0, 0}, TimeZone -> "Europe/Rome"], 24]'),
 ("Text", "Mirror takes and returns a wxf.Expr, so any expression makes the round trip unchanged: big integers, rationals, complex and arbitrary precision numbers, symbols, nested associations, byte arrays, packed and numeric arrays."),
 ("Input", 'expr = <|"a" -> {2^100, 1/3, 1 + 2 I, N[Pi, 30]}, "b" -> f[x, {y, z}],\n   "c" -> ByteArray[{1, 2, 3}], "d" -> NumericArray[{1, 2, 255}, "UnsignedInteger8"]|>;\nMirror[expr] === expr'),

 ("Section", "4. Errors and panics"),
 ("Text", "A Go function that returns an error gives a Failure:"),
 ("Program", """func SafeDivide(a, b float64) (float64, error) {
    if b == 0 {
        return 0, errors.New("division by zero")
    }
    return a / b, nil
}"""),
 ("Input", "SafeDivide[1, 0]"),
 ("Text", "An argument that cannot be converted to the Go type gives a Failure that names it:"),
 ("Input", 'Add["one", 1]'),
 ("Text", "A panic, the Go equivalent of an unhandled exception, is a bug. It also becomes a Failure, the program keeps running, and the Failure tells where the panic happened:"),
 ("Program", """func Panic() string {
    var m map[string]int
    m["boom"] = 1 // assignment to entry in nil map: panic
    return "never"
}"""),
 ("Input", "f = Panic[]"),
 ("Input", 'Dataset[f["Stack"]]'),
 ("Text", "The stack lists the functions of the program, from the panic to the exported function, with file and line; the frames of the Go runtime and of GoLink are left out. A returned error has no stack: it is an expected outcome, not a bug."),
 ("Input", "Add[1, 1]"),

 ("Section", "5. Stop a Go function"),
 ("Text", "A function whose first parameter is a context.Context can be interrupted: GoLink cancels the context when the evaluation is aborted or a time limit expires. The context is not an argument on the Wolfram Language side: BusyWork[10] calls a Go function with two parameters."),
 ("Program", """func BusyWork(ctx context.Context, seconds float64) (string, error) {
    end := time.Now().Add(time.Duration(seconds * float64(time.Second)))
    steps := 0
    for time.Now().Before(end) {
        select {
        case <-ctx.Done(): // aborted
            return "", fmt.Errorf("interrupted after %d steps", steps)
        case <-time.After(10 * time.Millisecond): // one step of work
            steps++
        }
    }
    return fmt.Sprintf("completed in %d steps", steps), nil
}"""),
 ("Input", "AbsoluteTiming[TimeConstrained[BusyWork[10], 1]]"),
 ("Text", "With GoCall the time limit is an option, and the result is a Failure that says why:"),
 ("Input", 'GoCall[link, "BusyWork", 10, TimeConstraint -> 1]'),
 ("Text", "Try Evaluation ▸ Abort Evaluation while the next cell runs. The link stays usable afterwards."),
 ("Input", "BusyWork[30]"),
 ("Text", "SleepFor has no context. An abort returns at once in the notebook, but the Go function cannot know it: it finishes in the background, and its late result is discarded."),
 ("Input", "AbsoluteTiming[TimeConstrained[SleepFor[3], 0.5]]"),
 ("Input", "Add[2, 2]"),

 ("Section", "6. Goroutines on all the cores"),
 ("Text", "Mandelbrot computes the escape time of every point of a grid, sharing the rows among one goroutine for each core. It is a computation made of loops, where every point needs a different number of iterations: the kind of code that suits Go. (The Wolfram Language has MandelbrotSetPlot, of course: this is only an example.)"),
 ("Program", """func Mandelbrot(ctx context.Context, xmin, xmax, ymin, ymax float64,
    width, height, maxIter int) ([][]float64, error) {

    img := make([][]float64, height)
    rows := make(chan int)                    // the rows still to compute
    var wg sync.WaitGroup
    for w := 0; w < runtime.NumCPU(); w++ {  // one worker for each core
        wg.Add(1)
        go func() {
            defer wg.Done()
            for j := range rows {
                img[j] = mandelbrotRow(/* row j */)
            }
        }()
    }
    var err error
    for j := 0; j < height; j++ {
        if err = ctx.Err(); err != nil {      // aborted: stop giving out rows
            break
        }
        rows <- j
    }
    close(rows)
    wg.Wait()                                 // wait for all the workers
    return img, err
}"""),
 ("Input", '{t, img} = AbsoluteTiming[Mandelbrot[-0.753, -0.739, 0.098, 0.108, 840, 600, 3000]];\nt'),
 ("Input", 'ArrayPlot[Log[1. + img], ColorFunction -> "SunsetColors", Frame -> False,\n PlotRangePadding -> None, ImageSize -> 600]'),
 ("Text", "It takes a context too, so even a computation that would last hours stops at the time limit, together with all its goroutines:"),
 ("Input", "AbsoluteTiming[TimeConstrained[Mandelbrot[-2.2, 0.8, -1.2, 1.2, 4000, 3200, 10^6], 2]]"),
 ("Text", "Where does the time go? With \"Timing\" -> True a call also gives the time the function ran in Go and the time of the whole call: the difference is the cost of the link, here mostly the 4 MB of the image."),
 ("Input", 'KeyDrop[Mandelbrot[-0.753, -0.739, 0.098, 0.108, 840, 600, 3000, "Timing" -> True], "Result"]'),

 ("Section", "7. Streams: values arriving while Go works"),
 ("Text", "A stream function receives, after the context, a function emit that sends a value to the Wolfram Language. Sensor simulates a plant sensor read every period seconds, until the stream is stopped:"),
 ("Program", """type Sample struct {
    T           float64 `wxf:"t"`
    Temperature float64 `wxf:"Temperature"`
    Pressure    float64 `wxf:"Pressure"`
}

func Sensor(ctx context.Context, emit golink.Emitter, period float64) error {
    tick := time.NewTicker(time.Duration(period * float64(time.Second)))
    defer tick.Stop()
    for {
        select {
        case <-ctx.Done():   // GoStreamStop
            return ctx.Err()
        case <-tick.C:
            if err := emit(readSample()); err != nil {
                return err
            }
        }
    }
}"""),
 ("Text", "Sensor[0.1] returns at once with a GoStreamObject, and the notebook stays free. The values wait in a buffer in Go and are collected every 0.2 s while the kernel is free; none is lost. GoStreamData gives the latest values received (here the last 300), so it fits in Dynamic:"),
 ("Input", 's = Sensor[0.1, "MaxItems" -> 300]'),
 ("Input", "Dynamic[GoStreamStatus[s]]"),
 ("Input", 'Dynamic[ListLinePlot[GoStreamData[s][[All, {"t", "Temperature"}]], PlotRange -> All,\n  ImageSize -> 500, AxesLabel -> {"t (s)", "\\[Degree]C"}, PlotLabel -> "Temperature (simulated in Go)"]]'),
 ("Input", 'Dynamic[ListLinePlot[GoStreamData[s][[All, {"t", "Pressure"}]], PlotRange -> All,\n  ImageSize -> 500, AxesLabel -> {"t (s)", "bar"}, PlotLabel -> "Pressure (simulated in Go)",\n  PlotStyle -> Orange]]'),
 ("Input", "GoStreamStop[s];\nGoStreamStatus[s]"),
 ("Text", "Countdown ends by itself. A handler is called for every value; GoStreamRead collects the values at once, which is what a script needs, since there the kernel is never free:"),
 ("Program", """func Countdown(ctx context.Context, emit golink.Emitter, n int, period float64) error {
    for i := n; i >= 1; i-- {
        if err := emit(i); err != nil {
            return err
        }
        // ... wait period seconds, or stop if ctx is cancelled ...
    }
    return nil
}"""),
 ("Input", 'seen = {};\nc = Countdown[5, 0.2, "Handler" -> (AppendTo[seen, #] &)];\nPause[1.5];\nGoStreamRead[c]\nseen\nGoStreamStatus[c]'),

 ("Section", "8. Output and logs of the Go program"),
 ("Text", "What the program writes with fmt.Println, the log package or inside a library appears under the cell that made the call:"),
 ("Program", """func Chatter(n int) int {
    for i := 1; i <= n; i++ {
        fmt.Println("line", i, "of", n)
    }
    return n
}"""),
 ("Input", "Chatter[3]"),
 ("Text", "Even a lot of output cannot block the program: at most 100 lines are printed per message, and the rest stays in the log."),
 ("Input", "Chatter[100000]"),
 ("Text", "For structured logs, golink.Log is the standard log/slog logger of Go, with levels Debug, Info, Warn and Error. By default only the Warn and Error records are printed, the ones that need attention:"),
 ("Program", """func LogDemo() {
    dev := golink.Log.With("device", "PLC-1")
    dev.Debug("polling", "interval", 500*time.Millisecond)
    dev.Info("register read", "addr", 40001, "value", 217)
    dev.Warn("slow answer", "after", 1200*time.Millisecond)
    dev.Error("read failed", "addr", 40002, "err", errors.New("timeout"))
}"""),
 ("Input", "LogDemo[]"),
 ("Text", "All the records arrive in GoLinkLog, with their time, level, message and attributes: times as DateObject, durations as Quantity, errors as text."),
 ("Input", "GoLinkLog[link, 4]"),
 ("Text", "The log is data, so the Wolfram Language can analyse it:"),
 ("Input", 'GoLinkLog[link][Select[MemberQ[{"Warn", "Error"}, #Level] &]]'),
 ("Input", 'Counts[Normal[GoLinkLog[link]][[All, "Level"]]]'),
 ("Text", "Debug records are discarded in Go, at almost no cost, unless the level is lowered: at start with the option \"LogLevel\" of GoLinkStart, or at any time:"),
 ("Input", 'GoLinkLogLevel[link, "Debug"];\nLogDemo[];\nGoLinkLog[link, 4]'),
 ("Text", "The Debug record is now in the log, yet still only two records were printed. Two separate settings decide what you see:"),
 ("Item", "GoLinkLogLevel (option \"LogLevel\"), in Go: which records are created and sent at all;"),
 ("Item", "GoLinkPrintLog (option \"PrintLog\"), in the Wolfram Language: which of the records received are also printed under the cell. True, the default, means \"Warn\"; False prints nothing."),
 ("Text", "To watch every record as it happens, lower both:"),
 ("Input", 'GoLinkPrintLog[link, "Debug"];\nLogDemo[]'),
 ("Text", "Back to the defaults:"),
 ("Input", 'GoLinkPrintLog[link, True];\nGoLinkLogLevel[link, "Info"]'),

 ("Section", "9. Options: more links, ZeroMQ, quiet output"),
 ("Text", "Several programs, or several copies of one, can run at the same time. This second link asks for ZeroMQ explicitly, defines no symbols (so it calls with GoCall) and only collects the output instead of printing it:"),
 ("Input", 'link2 = GoLinkStart[GoLinkDemoExecutable[], "Transport" -> "ZMQ",\n  "DefineSymbols" -> False, "PrintLog" -> False]'),
 ("Input", 'GoCall[link2, "Chatter", 3]\nGoLinkLog[link2, 3]'),
 ("Input", "GoLinks[]"),
 ("Input", "GoLinkStop[link2]"),
 ("Text", "GoLinkStatus describes a running program: process, memory, activity, and the statistics of every function called so far, measured in Go:"),
 ("Input", "GoLinkStatus[link]"),
 ("Text", "The options of GoLinkStart:"),
 ("Item", "\"Transport\": \"TCP\" or \"ZMQ\"; Automatic, the default, chooses ZMQ from version 15, where it is much faster for large data, and TCP before, where it is faster for small calls;"),
 ("Item", "\"Context\": the context of the symbols (Automatic: from the name of the program);"),
 ("Item", "\"DefineSymbols\": False to use only GoCall and GoStreamStart;"),
 ("Item", "\"LogLevel\": \"Debug\", \"Info\" (default), \"Warn\" or \"Error\";"),
 ("Item", "\"PrintLog\": what to print under the cell: True (default: the output and the Warn and Error records), a level such as \"Info\" or \"Debug\" (the records from that level up), or False (nothing: all stays in GoLinkLog);"),
 ("Item", "\"LogFile\": a file for the internal log of GoLink, to investigate GoLink itself."),

 ("Section", "10. How it works"),
 ("Input", r"""Module[{box, txt},
 txt[s_, p_] := Text[Style[s, 13, FontFamily -> "Helvetica"], p];
 box[{x0_, y0_}, {x1_, y1_}, col_] := {EdgeForm[{GrayLevel[0.4], Thickness[0.003]}], col,
    Rectangle[{x0, y0}, {x1, y1}, RoundingRadius -> 0.15]};
 Graphics[{
   box[{0, 0}, {3.4, 3}, RGBColor[1, 0.93, 0.85]],
   txt[Style["Wolfram Language", Bold], {1.7, 2.6}], txt["GoLink paclet", {1.7, 2.15}],
   txt["Add[2, 3]\nGoStreamStart, GoLinkLog\nAbort, TimeConstrained", {1.7, 1.0}],
   box[{6.8, 0}, {10.2, 3}, RGBColor[0.85, 0.95, 1]],
   txt[Style["Go program", Bold], {8.5, 2.6}], txt["package golink", {8.5, 2.15}],
   txt["one goroutine per call\nheartbeat every 50 ms\nbuffers: streams, log", {8.5, 1.0}],
   {GrayLevel[0.3], Thickness[0.004], Arrowheads[0.02],
    Arrow[{{3.5, 1.95}, {6.7, 1.95}}], Arrow[{{6.7, 1.05}, {3.5, 1.05}}]},
   txt["call, cancel, collect", {5.1, 2.25}], txt["results, heartbeats, values, log", {5.1, 0.75}],
   txt[Style["local socket\nWXF messages", Italic, GrayLevel[0.35]], {5.1, 1.5}]},
  PlotRange -> {{-0.2, 10.4}, {-0.2, 3.2}}, ImageSize -> 720]]"""),
 ("Item", "GoLinkStart starts the program with StartProcess. The program listens on the local computer only (127.0.0.1) and writes its port; the kernel connects to it."),
 ("Item", "Every request and response is an Association serialized as WXF, the format of BinarySerialize. The Go side has its own WXF encoder and decoder, written with the Go standard library only."),
 ("Item", "Every call runs in its own goroutine and has an id, so calls can run in parallel and finish in any order."),
 ("Item", "While a call runs, Go sends a heartbeat every 50 ms. The kernel can wait with fast blocking reads and still notice an abort; on abort it sends a cancel request, which cancels the context of the call."),
 ("Item", "Stream values and log records wait in bounded buffers in Go and travel with the messages the kernel asks for, so neither a fast stream nor a busy log can block the program."),

 ("Section", "11. Write your own Go program"),
 ("Text", "Install Go from https://go.dev, then in a new folder:"),
 ("Program", """go mod init example.com/mytools
go get github.com/GianlucaProia/golink"""),
 ("Text", "Write the functions and export them. The accepted signatures: an optional context.Context first (the function can be interrupted), a golink.Emitter second (a stream), any number of arguments of convertible types (variadic too), and as results nothing, one value, an error, or a value and an error."),
 ("Program", """package main

import (
    "context"
    "errors"

    "github.com/GianlucaProia/golink"
)

// a normal function: arguments and results are converted automatically
func Mean(xs []float64) (float64, error) {
    if len(xs) == 0 {
        return 0, errors.New("empty list") // becomes a Failure
    }
    s := 0.0
    for _, x := range xs {
        s += x
    }
    golink.Log.Debug("mean computed", "n", len(xs))
    return s / float64(len(xs)), nil
}

// a function that can be interrupted: the context is supplied by GoLink
func Simulate(ctx context.Context, steps int) (float64, error) { /* ... */ }

// a stream: it sends values with emit until it is stopped
func Monitor(ctx context.Context, emit golink.Emitter, period float64) error { /* ... */ }

func main() {
    golink.Export("Mean", Mean,
        golink.Doc("Mean of a list of numbers."), golink.Args("xs"))
    golink.Export("Simulate", Simulate, golink.Args("steps"))
    golink.Export("Monitor", Monitor, golink.Args("period"))
    golink.Run()
}"""),
 ("Text", "Build it with go build (with GOOS and GOARCH, also for another system, such as a Raspberry Pi from Windows) and start it with GoLinkStart[\"path/to/program\"]."),
 ("Text", "Documentation, source code and examples: https://github.com/GianlucaProia/golink"),

 ('Section', '12. GoCompile: Wolfram Language functions compiled into Go (experimental)'),
 ('Text', 'GoCompile translates a typed Wolfram Language function into Go, builds it with go build and starts it as a GoLink program: you write no Go. The function is written as for Compile: a list of arguments with their types, and a body. The subset is numerical, as in Compile; what cannot be translated stops with a message, never with wrong Go code.'),
 ('Subsection', 'Before you start'),
 ('Text', 'GoCompile needs Go installed (https://go.dev/dl). This should give its version:'),
 ('Input', 'Quiet[RunProcess[{"go", "version"}]["StandardOutput"]]'),
 ('Text', 'The programs import the golink module: go downloads the one of the same version as the paclet. To use a local copy of the GoLink repository instead, as when you develop GoLink or try a version not yet published, give its directory here; the cell sets GOLINK_MODULE for the session, and every GoCompile below uses it. With a directory that does not exist, it does nothing.'),
 ('Input', 'golinkRepo = "C:\\\\path\\\\to\\\\golink";   (* a local copy of github.com/GianlucaProia/golink *)\nIf[DirectoryQ[golinkRepo], SetEnvironment["GOLINK_MODULE" -> golinkRepo]]; Environment["GOLINK_MODULE"]'),
 ('Subsection', 'A first compiled function'),
 ('Text', 'The first build takes a few seconds; the program is kept, and the same function starts at once the next time:'),
 ('Input', 'sinSum = GoCompile[{{x, _Real}, {n, _Integer}},\n  Module[{s = 0.}, Do[s += Sin[x i], {i, n}]; s],\n  "Name" -> "SinSum"]'),
 ('Input', 'sinSum[0.5, 1000]'),
 ('Text', 'The same in the Wolfram Language, for comparison:'),
 ('Input', 'Module[{s = 0.}, Do[s += Sin[0.5 i], {i, 1000}]; s]'),
 ('Text', 'An integer is accepted where a real is expected, as in Compile; "Timing" -> True works as for every GoCall:'),
 ('Input', 'sinSum[1, 10]'),
 ('Input', 'sinSum[0.5, 10^6, "Timing" -> True]'),
 ('Text', 'A GoCompiledFunction has properties: its name, its arguments, the program and its Go source. The source is short: the function the body became and a main that exports it. The helpers it calls as gc.Ix, gc.Dot, gc.ParallelFor and so on are in the package gocompile of the golink module:'),
 ('Input', '{sinSum["Name"], sinSum["Arguments"], sinSum["Executable"]}'),
 ('Input', 'sinSum["Source"]'),
 ('Subsection', 'Types: numbers, Booleans and lists'),
 ('Item', '{x, _Real}: a real, float64 in Go; {n, _Integer}: an integer, int64 (64 bits: no big integers);'),
 ('Item', '{v, _Real, 1}, {v, _Integer, 1}: a vector; {m, _Real, 2}, {m, _Integer, 2}: a matrix;'),
 ('Item', 'results: a number, a Boolean, a vector or a matrix. The type of every Module variable comes from its initial value.'),
 ('Text', 'A Boolean result:'),
 ('Input', 'inUnitDisk = GoCompile[{{x, _Real}, {y, _Real}}, x^2 + y^2 <= 1, "Name" -> "InUnitDisk"];\n{inUnitDisk[0.3, 0.4], inUnitDisk[0.9, 0.9]}'),
 ('Text', 'Integers, While, If as a value, Mod and Quotient (with the signs of the Wolfram Language): the steps of the Collatz sequence.'),
 ('Input', 'collatz = GoCompile[{{n, _Integer}},\n  Module[{m = n, steps = 0},\n   While[m != 1, m = If[Mod[m, 2] == 0, Quotient[m, 2], 3 m + 1]; steps++];\n   steps], "Name" -> "Collatz"];\ncollatz /@ {1, 7, 27, 97}'),
 ('Text', 'Vectors: arithmetic works on every element, and Dot gives the scalar product.'),
 ('Input', 'normalize = GoCompile[{{v, _Real, 1}}, v/Sqrt[v.v], "Name" -> "Normalize"];\nnormalize[{3., 4.}]'),
 ('Text', 'Table, Part and Length: a moving average, compared with MovingAverage.'),
 ('Input', 'movingAverage = GoCompile[{{v, _Real, 1}, {k, _Integer}},\n  Table[Total[Table[v[[j]], {j, i, i + k - 1}]]/k, {i, Length[v] - k + 1}],\n  "Name" -> "MovingAverage"];\n{movingAverage[N[Range[10]], 3], MovingAverage[N[Range[10]], 3]}'),
 ('Text', 'Matrices: a matrix times a vector, repeated, gives the eigenvector of the largest eigenvalue (the power iteration). A list assigned to a variable is a copy, as in the Wolfram Language.'),
 ('Input', 'powerIteration = GoCompile[{{m, _Real, 2}, {v, _Real, 1}, {n, _Integer}},\n  Module[{w = v}, Do[w = m.w; w = w/Sqrt[w.w], {n}]; w],\n  "Name" -> "PowerIteration"];\n{powerIteration[{{2., 1.}, {1., 3.}}, {1., 1.}, 50], First[Eigenvectors[{{2., 1.}, {1., 3.}}]]}'),
 ('Text', 'ConstantArray and assignments to parts: a histogram of 100000 numbers, compared with BinCounts.'),
 ('Input', 'histogram = GoCompile[{{data, _Real, 1}, {bins, _Integer}},\n  Module[{c = ConstantArray[0, bins], b = 0},\n   Do[b = Min[bins, 1 + Floor[bins data[[i]]]]; c[[b]] += 1, {i, Length[data]}];\n   c], "Name" -> "Histogram"];\ndata = RandomReal[1, 10^5];\n{histogram[data, 10], BinCounts[data, {0, 1, 0.1}]}'),
 ('Text', 'Elementary functions are listable on vectors:'),
 ('Input', 'wave = GoCompile[{{t, _Real, 1}}, Sin[2. Pi t] + 0.5 Sin[6. Pi t], "Name" -> "Wave"];\nListLinePlot[wave[Subdivide[0., 1., 200]], ImageSize -> 400]'),
 ('Subsection', 'ParallelTable: goroutines on all the cores'),
 ('Text', 'Inside GoCompile, ParallelTable is not the one of the Wolfram Language: it starts no subkernels, it splits the elements of its first iterator among goroutines, one per core, in the Go program. The Mandelbrot set of section 6, written this time in the Wolfram Language:'),
 ('Input', 'mandelbrot = GoCompile[{{w, _Integer}, {h, _Integer}, {maxIter, _Integer}},\n  ParallelTable[\n   Module[{cr = -2. + 3. (i - 1)/(w - 1), ci = -1. + 2. (j - 1)/(h - 1),\n     zr = 0., zi = 0., k = 0, t = 0.},\n    While[k < maxIter && zr^2 + zi^2 <= 4.,\n     t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];\n    k], {j, h}, {i, w}], "Name" -> "Mandelbrot"]'),
 ('Input', '{time, escape} = AbsoluteTiming[mandelbrot[600, 400, 200]]; time'),
 ('Input', 'ArrayPlot[escape, ColorFunction -> "SunsetColors", Frame -> False,\n PlotRangePadding -> None, ImageSize -> 600]'),
 ('Text', 'The same loop with Compile, Listable and parallel: the time, and the points equal to those of GoCompile.'),
 ('Input', 'cf = Compile[{{cr, _Real}, {ci, _Real}},\n   Module[{zr = 0., zi = 0., k = 0, t = 0.},\n    While[k < 200 && zr^2 + zi^2 <= 4.,\n     t = zr^2 - zi^2 + cr; zi = 2. zr zi + ci; zr = t; k++];\n    k], RuntimeAttributes -> {Listable}, Parallelization -> True];\ncr = Table[-2. + 3. (i - 1)/599, {j, 400}, {i, 600}];\nci = Table[-1. + 2. (j - 1)/399, {j, 400}, {i, 600}];\n{timeCompile, escapeCompile} = AbsoluteTiming[cf[cr, ci]];\n{timeCompile, Count[Flatten[escapeCompile - escape], 0]}'),
 ('Text', 'On a computer with 4 cores (tools/bench_gocompile.wl in the repository) GoCompile takes about 30 ms, Compile to C about 260 ms, Compile about 1.1 s, and ParallelTable not compiled on 4 subkernels about 2 s, with the same results. Inside ParallelTable only the variables of a Module inside it can change, so that two goroutines never write the same variable.'),
 ('Subsection', 'Which, Switch and Return'),
 ('Text', 'Which and Switch choose among several cases, as values or as statements. A Which with a last test True has a default; without one, a value for which no test is True gives a Failure. The forms of Switch are literal numbers or Booleans, alternatives of them (1 | 2) and _ for anything else:'),
 ('Input', 'piecewise = GoCompile[{{x, _Real}}, Which[x < -1, -1., x < 1, x^3, True, 1.], "Name" -> "Piecewise"];\nPlot[piecewise[x], {x, -2, 2}]'),
 ('Input', 'fizzBuzz = GoCompile[{{n, _Integer}},\n   Table[Switch[Mod[k, 15], 0, 3, 3 | 6 | 9 | 12, 1, 5 | 10, 2, _, 0], {k, n}], "Name" -> "FizzBuzz"];\nfizzBuzz[30] /. {0 -> "-", 1 -> "Fizz", 2 -> "Buzz", 3 -> "FizzBuzz"}'),
 ('Text', 'Return[x] leaves the function at once, with x converted to the type of the result. It is not supported inside loops, where in the Wolfram Language it leaves only the loop: there use Break with a variable.'),
 ('Input', 'firstPositive = GoCompile[{{v, _Real, 1}},\n   Module[{i = 1}, While[i <= Length[v] && v[[i]] <= 0, i++]; If[i > Length[v], Return[-1]]; i],\n   "Name" -> "FirstPositive"];\n{firstPositive[{-3., 0., 2., 5.}], firstPositive[{-1., -2.}]}'),
 ('Subsection', 'Random numbers and Monte Carlo'),
 ('Text', 'GoCompile has RandomReal, RandomInteger, RandomVariate with NormalDistribution and UniformDistribution, and SeedRandom, with ranges and dimensions as in the Wolfram Language (RandomReal[{a, b}, n], RandomInteger[6, {n, m}]). Every call has a generator of its own, a PCG of Go: the numbers are random as in the Wolfram Language, but not the same numbers. The classic estimate of Pi, from the points of the unit square that fall in the quarter of a disk:'),
 ('Input', 'mcPi = GoCompile[{{n, _Integer}},\n   Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[]^2 <= 1, c++], {n}]; 4. c/n],\n   "Name" -> "MonteCarloPi"];\nmcPi[10^7, "Timing" -> True]'),
 ('Text', 'In ParallelTable every element has a generator of its own, so the goroutines never share one. After SeedRandom the result is the same at every call and on any number of cores; another seed gives another estimate:'),
 ('Input', 'parallelPi = GoCompile[{{seed, _Integer}, {n, _Integer}},\n   (SeedRandom[seed];\n    4. Total[ParallelTable[\n        Module[{c = 0}, Do[If[RandomReal[]^2 + RandomReal[]^2 <= 1, c++], {n}]; c],\n        {16}]]/(16 n)),\n   "Name" -> "ParallelPi"];\n{parallelPi[1, 10^6], parallelPi[1, 10^6], parallelPi[2, 10^6]}'),
 ('Text', 'Random walks: 20000 walkers take 1000 steps of +1 or -1. Their final positions follow a normal distribution with standard deviation Sqrt[1000]:'),
 ('Input', 'walks = GoCompile[{{walkers, _Integer}, {steps, _Integer}},\n   ParallelTable[Module[{x = 0}, Do[x += 2 RandomInteger[] - 1, {steps}]; x], {walkers}],\n   "Name" -> "RandomWalks"];\nends = walks[20000, 1000];\nShow[Histogram[ends, {-120, 120, 8}, "PDF"],\n Plot[PDF[NormalDistribution[0, Sqrt[1000]], x], {x, -120, 120}, PlotStyle -> Thick]]'),
 ('Text', 'Gaussian noise on a signal, a vector of random numbers as long as the vector of times:'),
 ('Input', 'noisy = GoCompile[{{t, _Real, 1}, {sigma, _Real}},\n   Sin[2. Pi t] + RandomVariate[NormalDistribution[0, sigma], Length[t]], "Name" -> "Noisy"];\nListPlot[noisy[Subdivide[0., 2., 400], 0.2]]'),
 ('Subsection', 'Statistics and sequences on lists'),
 ('Text', 'Max and Min of a vector, Mean, Variance, StandardDeviation, Norm, Total (also of a matrix: the sums of the columns), Range, Accumulate, Differences, Reverse and Sort work as in the Wolfram Language. With them a simulation can summarize its results in Go and send back only a few numbers. Here 100000 random walks of 1000 steps, and their statistics:'),
 ('Input', 'walkStats = GoCompile[{{walkers, _Integer}, {steps, _Integer}},\n   Module[{ends = ParallelTable[Module[{x = 0}, Do[x += 2 RandomInteger[] - 1, {steps}]; x], {walkers}]},\n    {Mean[ends], StandardDeviation[ends], Min[ends], Max[ends]}],\n   "Name" -> "WalkStats"];\nwalkStats[100000, 1000]'),
 ('Text', 'The standard deviation should be close to Sqrt[1000], about 31.6. One walk as a path: Accumulate gives the running sums of the steps.'),
 ('Input', 'walkPath = GoCompile[{{steps, _Integer}}, Accumulate[2 RandomInteger[1, steps] - 1], "Name" -> "WalkPath"];\nListLinePlot[walkPath[2000]]'),
 ('Text', 'Range gives integers, or reals when a bound is real. Differences of the samples of a function divided by the differences of the times approximates its derivative:'),
 ('Input', 'derivative = GoCompile[{{t, _Real, 1}}, Differences[Sin[t]]/Differences[t], "Name" -> "Derivative"];\nts = Range[0., 2. Pi, 0.05];\nListPlot[{Cos[Most[ts]], derivative[ts]}, Joined -> {True, False}]'),
 ('Subsection', 'Vectors and matrices'),
 ('Text', 'Arithmetic, powers and the elementary functions work elementwise on vectors and on matrices of the same shape, as in the Wolfram Language: m + n, 2 m - 1, m/n, v^2, 2^v, v^w, Sin[m], Abs[v]. Dot is the matrix product; Transpose, Dimensions and IdentityMatrix are there too. A matrix of integers stays of integers:'),
 ('Input', 'intMatrix = GoCompile[{{p, _Integer, 2}}, p^2 - IdentityMatrix[Length[p]] + 2 Transpose[p], "Name" -> "IntegerMatrix"];\nintMatrix[{{1, 2}, {3, 4}}]'),
 ('Text', 'The points of a polygon, one per column, rotated by an angle with a rotation matrix:'),
 ('Input', 'rotate = GoCompile[{{pts, _Real, 2}, {a, _Real}},\n   {{Cos[a], -Sin[a]}, {Sin[a], Cos[a]}} . pts, "Name" -> "Rotate"];\nstar = Transpose[Table[(2 + Cos[5 k Pi/5]) {Cos[k Pi/5], Sin[k Pi/5]}, {k, 0, 10}]];\nGraphics[Table[{Hue[a/(2 Pi)], Line[Transpose[rotate[N[star], N[a]]]]}, {a, 0, 2 Pi, Pi/8}]]'),
 ('Text', 'A Gaussian bump on a grid, with matrices of coordinates:'),
 ('Input', 'bump = GoCompile[{{x, _Real, 2}, {y, _Real, 2}, {s, _Real}}, E^(-(x^2 + y^2)/(2 s^2)), "Name" -> "Bump"];\n{xs, ys} = Transpose[Table[{x, y}, {y, -2., 2., 0.05}, {x, -2., 2., 0.05}], {2, 3, 1}];\nListPlot3D[bump[xs, ys, 0.6], DataRange -> {{-2, 2}, {-2, 2}}]'),
 ('Subsection', 'Interrupting a long computation'),
 ('Text', 'The loops of a compiled function (Do, While, For, Table, ParallelTable) check at every iteration whether the call was cancelled. Abort Evaluation (Alt+.), TimeConstrained and TimeConstraint stop the computation in Go too, not only the wait in the notebook, and the program is free for the next call. The check costs almost nothing: in a Mandelbrot loop the difference is not measurable.'),
 ('Input', 'long = GoCompile[{{n, _Integer}}, Module[{s = 0.}, Do[s += Sin[k], {k, n}]; s], "Name" -> "LongLoop"];\nTimeConstrained[long[10^12], 1]'),
 ('Text', 'No call is left running in Go, and the function works as before:'),
 ('Input', 'Pause[0.2]; GoLinkStatus[long["Link"]]["RunningCalls"]'),
 ('Input', 'long[100]'),
 ('Text', 'In the source, the function takes the context of the call, and every loop calls stop.Check(). A function without loops is plain Go, as the first one in this section.'),
 ('Input', 'First[StringSplit[long["Source"], "func main"]]'),
 ('Subsection', 'When something cannot be compiled'),
 ('Text', 'What is outside the subset stops with a message and $Failed: symbolic functions, arguments without a type, and in ParallelTable a variable changed from outside.'),
 ('Input', 'GoCompile[{{x, _Real}}, Integrate[x^2, x]]'),
 ('Input', 'GoCompile[{x}, x^2]'),
 ('Input', 'GoCompile[{{n, _Integer}}, Module[{s = 0}, ParallelTable[s += k, {k, n}]; s]]'),
 ('Text', 'Errors at run time become a Failure, as a panic in any GoLink program, and the program goes on: here a part that does not exist, then a negative index, counted from the end.'),
 ('Input', 'pick = GoCompile[{{v, _Real, 1}, {i, _Integer}}, v[[i]], "Name" -> "Pick"];\n{pick[{1., 2., 3.}, 5], pick[{1., 2., 3.}, -1]}'),
 ('Subsection', 'GoCompileSource: only the Go program'),
 ('Text', 'GoCompileSource gives the source without building it, with the same arguments and the option "Name". The program is a GoLink program; the function can also be copied into other Go code, with the import of github.com/GianlucaProia/golink/gocompile if it uses the helpers.'),
 ('Input', 'src = GoCompileSource[{{x, _Real}}, x^2 + 1, "Name" -> "Parabola"];\nsrc'),
 ('Subsection', 'Options'),
 ('Item', '"Name": the name of the program and of the Go function, a capital letter then letters and digits; Automatic, the default, gives Compiled and the start of a hash of the function;'),
 ('Item', '"GoLinkModule": a local copy of the golink module; Automatic, the default, uses GOLINK_MODULE, or else downloads the version of the paclet;'),
 ('Item', '"GoExecutable": the go command, "go" by default;'),
 ('Item', '"CacheDirectory": where the programs are kept; Automatic, the default, uses GOLINK_CACHE, or else $UserBaseDirectory/ApplicationData/GoLink/compiled;'),
 ('Item', '"Rebuild": True to build again a program that is kept;'),
 ('Item', '"Transport": as for GoLinkStart.'),
 ('Input', 'square = GoCompile[{{x, _Real}}, x^2,\n  "Name" -> "Square",                    (* the program Square.exe and the Go function Square *)\n  "GoLinkModule" -> If[DirectoryQ[golinkRepo], golinkRepo, Automatic],\n  "GoExecutable" -> "go",                (* or the full path of go *)\n  "CacheDirectory" -> FileNameJoin[{$TemporaryDirectory, "golink-demo"}],\n  "Rebuild" -> True,                     (* build again even if kept *)\n  "Transport" -> "ZMQ"]'),
 ('Input', '{square[3.], square["Executable"]}'),
 ('Text', 'The link of a compiled function is an ordinary GoLink link: GoLinkStatus describes it.'),
 ('Input', 'GoLinkStatus[square["Link"]]'),
 ('Input', 'GoLinkStop[square];\nGoCompileClear[FileNameJoin[{$TemporaryDirectory, "golink-demo"}]]'),
 ('Subsection', 'Programs and cleanup'),
 ('Text', 'Every compiled function is a program of its own, running until GoLinkStop; GoLinks lists them with the other links.'),
 ('Input', 'GoLinks[]'),
 ('Input', 'GoLinkStop /@ {sinSum, inUnitDisk, collatz, normalize, movingAverage,\n   powerIteration, histogram, wave, mandelbrot, pick, long,\n   mcPi, parallelPi, walks, noisy, walkStats, walkPath, derivative,\n   intMatrix, rotate, bump, piecewise, fizzBuzz, firstPositive};'),
 ('Text', 'The programs stay in the cache, to start at once the next time. GoCompileClear[] removes them, once their functions are stopped:'),
 ('Input', 'GoCompileClear[]'),

 ("Section", "Closing"),
 ("Text", "GoLinkStop closes the program, removes its symbols and says how the program ended. Quitting the kernel closes it too."),
 ("Input", "GoLinkStop[link]"),
 ("Text", "If the program has already ended by itself, for example because a goroutine panicked outside a call (GoLink can turn into a Failure only the panics inside a call), GoLinkStop says so with a message, prints the last lines of the standard error of the program and returns a Failure. Crash, in the demo, ends the program in that way:"),
 ("Input", 'link3 = GoLinkStart[GoLinkDemoExecutable[], "DefineSymbols" -> False];\nGoCall[link3, "Crash"];\nPause[1];\nGoLinkStop[link3]'),
 ("Text", "Stopping a link twice gives a message; GoLinkStop[All] stops every link still running:"),
 ("Input", "GoLinkStop[link3]"),
 ("Input", "GoLinkStop[All]"),
]

def esc(t):
    t = t.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n")
    # non-ASCII characters as \:XXXX escapes, which notebooks read on every platform
    return "".join(c if ord(c) < 128 else "\\:%04x" % ord(c) for c in t)

out = "Notebook[{\n" + ",\n".join('Cell["%s", "%s"]' % (esc(c), k) for k, c in cells) + "\n}]\n"
path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "paclet", "GoLink", "Examples", "GettingStarted.nb")
path = os.path.normpath(path)

if "--check" in sys.argv[1:]:
    try:
        current = open(path, encoding="utf-8").read().replace("\r\n", "\n")
    except FileNotFoundError:
        current = None
    if current != out:
        print(path, "does not match tools/make_notebook.py: run make notebook and commit the result.\n"
              "If you changed the notebook in Mathematica, move the changes into tools/make_notebook.py.")
        sys.exit(1)
    print(path, "is up to date")
    sys.exit(0)

# newline="\n": Unix line endings on Windows too, as in the repository
with open(path, "w", encoding="utf-8", newline="\n") as f:
    f.write(out)
print(len(cells), "cells ->", path)
