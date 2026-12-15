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
 ("Title", "GoLink \u2014 Getting Started"),
 ("Text", "GoLink lets you call Go functions from the Wolfram Language, in the style of J/Link. This notebook uses the demo program shipped with the paclet. Evaluate the cells in order."),

 ("Section", "Load GoLink and start a Go program"),
 ("Input", 'Needs["GoLink`"]'),
 ("Text", "GoLinkStart starts the Go program, connects to it and defines a symbol for every exported function."),
 ("Input", "link = GoLinkStart[GoLinkDemoExecutable[]]"),
 ("Input", "GoFunctions[link]"),

 ("Section", "Calling Go functions"),
 ("Input", "Add[2, 3]"),
 ("Text", "Every symbol has a usage message with the argument names, the Go types and a description, written in the Go program with golink.Doc and golink.Args."),
 ("Input", "?Add"),
 ("Input", 'Greet["Wolfram"]'),
 ("Text", "Structs come back as associations; lists of numbers travel as packed arrays."),
 ("Input", "Stats[RandomReal[1, 10^5]]"),
 ("Input", "Matrix[4] // MatrixForm"),
 ("Input", "Developer`PackedArrayQ[Matrix[4]]"),
 ("Text", "Variadic Go functions take any number of arguments; maps come back as associations."),
 ("Input", 'TallyWords["go", "Go", "wolfram", "Go"]'),
 ("Text", "Mirror takes and returns a wxf.Expr: any expression makes the round trip unchanged."),
 ("Input", 'expr = <|"a" -> {1, 2.5, 2^100}, "b" -> f[x, 1/3], "c" -> ByteArray[{1, 2, 3}]|>;\nMirror[expr] === expr'),

 ("Section", "Errors"),
 ("Text", "A Go error becomes a Failure; so does a panic, and the program keeps running."),
 ("Input", "SafeDivide[1, 0]"),
 ("Input", "Panic[]"),
 ("Text", "A panic is a bug, so its Failure also tells where it happened: the Go functions from the panic to the exported function, with file and line."),
 ("Input", 'Dataset[Panic[]["Stack"]]'),
 ("Input", "Add[1, 1]"),
 ("Input", 'Add["one", 1]'),

 ("Section", "Interruption and time limits"),
 ("Text", "BusyWork takes a context.Context, so aborting the call really stops it in Go."),
 ("Input", "GoCall[link, \"BusyWork\", 10, TimeConstraint -> 1]"),
 ("Input", "TimeConstrained[BusyWork[10], 1]"),
 ("Text", "Try Evaluation \u25B8 Abort Evaluation while this cell runs. The link stays usable afterwards."),
 ("Input", "BusyWork[30]"),
 ("Input", "Add[2, 2]"),
 ("Text", "SleepFor has no context: an abort returns at once, while Go finishes in the background and its late result is discarded."),
 ("Input", "TimeConstrained[SleepFor[3], 0.5]"),

 ("Section", "Streams from goroutines"),
 ("Text", "Sensor is a stream: a goroutine sends a simulated reading every 0.1 s. Values wait in Go and are collected while the kernel is free, so none are lost."),
 ("Input", 's = Sensor[0.1, "MaxItems" -> 300]'),
 ("Input", "Dynamic[GoStreamStatus[s]]"),
 ("Input", 'Dynamic[ListLinePlot[GoStreamData[s][[All, {"t", "Temperature"}]], PlotRange -> All,\n  ImageSize -> 500, AxesLabel -> {"t (s)", "\\[Degree]C"}, PlotLabel -> "Temperature (simulated in Go)"]]'),
 ("Input", 'Dynamic[ListLinePlot[GoStreamData[s][[All, {"t", "Pressure"}]], PlotRange -> All,\n  ImageSize -> 500, AxesLabel -> {"t (s)", "bar"}, PlotLabel -> "Pressure (simulated in Go)"]]'),
 ("Input", "GoStreamStop[s]"),
 ("Text", "A finite stream with a handler called for every value:"),
 ("Input", 'seen = {};\nc = Countdown[5, 0.2, "Handler" -> (AppendTo[seen, #] &)]'),
 ("Input", "Dynamic[seen]"),

 ("Section", "Output and logs of the Go program"),
 ("Text", "What the Go program writes with fmt.Println appears under the cell, and stays in GoLinkLog:"),
 ("Input", "Chatter[3]"),
 ("Text", "A program can also write structured records with golink.Log, the standard log/slog of Go. Warn and Error records are printed; all of them arrive in GoLinkLog with their time and attributes."),
 ("Input", "LogDemo[]"),
 ("Input", "GoLinkLog[link, 5]"),
 ("Text", "Debug records are discarded in Go unless the level is lowered, at start (GoLinkStart option \"LogLevel\") or at any time:"),
 ("Input", 'GoLinkLogLevel[link, "Debug"];\nLogDemo[];\nGoLinkLog[link, 4]'),
 ("Input", 'GoLinkLogLevel[link, "Info"]'),

 ("Section", "Writing your own Go functions"),
 ("Text", "Write ordinary Go functions, register them with golink.Export and call golink.Run. Build with go build and start the program with GoLinkStart."),
 ("Program", '''package main

import (
    "context"

    "github.com/GianlucaProia/golink"
)

func Add(a, b float64) float64 { return a + b }

// Interruptible: the context is supplied by GoLink.
func Simulate(ctx context.Context, steps int) (float64, error) { /* ... */ }

// Stream: emit values until the stream is stopped.
func Sensor(ctx context.Context, emit golink.Emitter, period float64) error { /* ... */ }

func main() {
    golink.Export("Add", Add)
    golink.Export("Simulate", Simulate)
    golink.Export("Sensor", Sensor,
        golink.Doc("Reads the sensor every period seconds."), // shown by ?Sensor
        golink.Args("period"))
    golink.Run()
}'''),

 ("Section", "Closing"),
 ("Input", "GoLinkStop[link]"),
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
