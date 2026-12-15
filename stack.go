package golink

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/GianlucaProia/golink/wxf"
)

// panicError is the error of a call that panicked. Besides the message it
// keeps the stack of the panic, which the Wolfram Language side receives in
// the Failure (key "Stack"): a panic is a bug, and its position matters.
type panicError struct {
	function string // exported name of the Go function
	value    any    // the value passed to panic
	stack    []frame
}

func (e *panicError) Error() string { return fmt.Sprintf("panic in %s: %v", e.function, e.value) }

// frame is one function of a stack: its full name, file and line.
type frame struct {
	Function string
	File     string
	Line     int
}

// maxFrames bounds the frames recorded for a panic.
const maxFrames = 64

// panicStack returns the frames of the program between the panic and the
// call made by GoLink: the frames of the Go runtime that raise the panic
// (runtime.gopanic, runtime.panicIndex...) and those of GoLink and reflect
// that called the function are left out. It must be called from the deferred
// function that recovers.
func panicStack() []frame {
	pcs := make([]uintptr, maxFrames)
	n := runtime.Callers(1, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var all []frame
	for {
		f, more := frames.Next()
		all = append(all, frame{Function: f.Function, File: f.File, Line: f.Line})
		if !more {
			break
		}
	}
	// start after runtime.gopanic and the runtime functions that raised it
	start := 0
	for i, f := range all {
		if f.Function == "runtime.gopanic" {
			start = i + 1
			break
		}
	}
	for start < len(all) && strings.HasPrefix(all[start].Function, "runtime.") {
		start++
	}
	// stop where reflect called the function for GoLink
	end := len(all)
	for i := start; i < len(all); i++ {
		if strings.HasPrefix(all[i].Function, "reflect.") {
			end = i
			break
		}
	}
	return all[start:end]
}

// stackExpr converts frames to {<|"Function" -> ..., "File" -> ..., "Line" -> ...|>, ...}.
func stackExpr(frames []frame) wxf.Expr {
	list := make([]wxf.Expr, len(frames))
	for i, f := range frames {
		list[i] = wxf.Association{
			rule(frameFunction, wxf.String(f.Function)),
			rule(frameFile, wxf.String(f.File)),
			rule(frameLine, wxf.Integer(f.Line)),
		}
	}
	return wxf.List(list...)
}
