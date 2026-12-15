// Package golink exposes Go functions to the Wolfram Language.
//
// A Go program registers functions with Export and then calls Run. The
// Wolfram Language side (GoLink.wl) starts the program with StartProcess,
// connects to it over a local socket and calls the functions; arguments and
// results travel as WXF (the format of BinarySerialize).
//
//	func Add(a, b float64) float64 { return a + b }
//
//	func main() {
//		golink.Export("Add", Add)
//		golink.Run()
//	}
//
// Every call runs in its own goroutine. A function whose first parameter is a
// context.Context receives a context that is cancelled when the Wolfram
// Language side aborts the call (Alt+. or a time limit).
//
// The package is split in four files: export.go (registering and calling the
// functions), protocol.go (the messages exchanged with the Wolfram Language),
// session.go (serving the requests of one connection) and serve.go (the
// program: Run, command-line options, connections). The two transports,
// plain TCP and ZeroMQ, are in the package internal/transport.
package golink

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/GianlucaProia/golink/wxf"
)

type function struct {
	name   string
	fn     reflect.Value
	typ    reflect.Type
	hasCtx bool     // first parameter is a context.Context
	stream bool     // second parameter is an Emitter: a stream function
	doc    string   // description shown in the Wolfram Language (Doc)
	args   []string // names of the caller-supplied parameters (Args), or nil
}

// An Option adds information to a function registered with Export.
type Option func(*function)

// Doc sets the description of the function. The Wolfram Language shows it in
// the usage message of the function's symbol (?Name) and in GoFunctions.
func Doc(text string) Option {
	return func(f *function) { f.doc = text }
}

// Args names the parameters the Wolfram Language caller supplies, in order:
// not the context.Context and the Emitter, which GoLink provides. The names
// appear in the usage message (Sensor[period float64]) and in error messages.
// Export panics if their number does not match the parameters.
func Args(names ...string) Option {
	return func(f *function) { f.args = names }
}

// Emitter sends one value of a stream to the Wolfram Language side. It
// returns an error when the stream has been stopped or the link is gone;
// a stream function should then return.
type Emitter func(v any) error

var (
	mu          sync.RWMutex
	functions   = map[string]*function{}
	errorType   = reflect.TypeOf((*error)(nil)).Elem()
	contextType = reflect.TypeOf((*context.Context)(nil)).Elem()
	emitterType = reflect.TypeOf(Emitter(nil))
)

// Export registers fn under name. fn must be a function; its parameters are
// converted from the Wolfram Language arguments with wxf.Unmarshal and its
// results with wxf.Marshal. Allowed result shapes: (), (T), (error), (T, error).
// A variadic final parameter receives the remaining arguments. If the first
// parameter is a context.Context it is supplied by GoLink, not by the caller.
//
// A stream function has the form
//
//	func(ctx context.Context, emit golink.Emitter, args...) error
//
// It runs until it returns or ctx is cancelled (GoStreamStop), and every call
// of emit delivers a value to the Wolfram Language side asynchronously.
//
// Options document the function for the Wolfram Language user:
//
//	golink.Export("Sensor", Sensor,
//		golink.Doc("Simulates a plant sensor read every period seconds."),
//		golink.Args("period"))
func Export(name string, fn any, opts ...Option) {
	v := reflect.ValueOf(fn)
	t := v.Type()
	if t.Kind() != reflect.Func {
		panic(fmt.Sprintf("golink.Export(%q): not a function", name))
	}
	switch t.NumOut() {
	case 0, 1:
	case 2:
		if t.Out(1) != errorType {
			panic(fmt.Sprintf("golink.Export(%q): with two results the second must be error", name))
		}
	default:
		panic(fmt.Sprintf("golink.Export(%q): at most two results", name))
	}
	f := &function{name: name, fn: v, typ: t}
	f.hasCtx = t.NumIn() > 0 && t.In(0) == contextType
	f.stream = f.hasCtx && t.NumIn() > 1 && t.In(1) == emitterType
	if !f.hasCtx && t.NumIn() > 0 && t.In(0) == emitterType {
		panic(fmt.Sprintf("golink.Export(%q): a stream function needs context.Context as first parameter", name))
	}
	for _, o := range opts {
		if o != nil {
			o(f)
		}
	}
	if f.args != nil {
		if n := t.NumIn() - f.first(); len(f.args) != n {
			panic(fmt.Sprintf("golink.Export(%q): Args gives %d names for %d parameters", name, len(f.args), n))
		}
		for i, a := range f.args {
			if a == "" {
				panic(fmt.Sprintf("golink.Export(%q): Args: name %d is empty", name, i+1))
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	functions[name] = f
}

// first is the index of the first parameter filled from the caller's arguments.
func (f *function) first() int {
	switch {
	case f.stream:
		return 2
	case f.hasCtx:
		return 1
	}
	return 0
}

// argName names the caller's argument i (0-based) in error messages.
func (f *function) argName(i int) string {
	if f.args == nil {
		return strconv.Itoa(i + 1)
	}
	if i >= len(f.args) { // further values of a variadic parameter
		i = len(f.args) - 1
	}
	return f.args[i]
}

// argTypes returns the Go types of the caller's arguments, with "..." before
// the element type of a variadic parameter: {"float64", "...string"}.
func (f *function) argTypes() []string {
	t := f.typ
	var types []string
	for i := f.first(); i < t.NumIn(); i++ {
		if t.IsVariadic() && i == t.NumIn()-1 {
			types = append(types, "..."+t.In(i).Elem().String())
		} else {
			types = append(types, t.In(i).String())
		}
	}
	return types
}

// resultTypes returns the Go types of the results: {"string", "error"}.
func (f *function) resultTypes() []string {
	types := make([]string, f.typ.NumOut())
	for i := range types {
		types[i] = f.typ.Out(i).String()
	}
	return types
}

// signature is the call form shown to the Wolfram Language user, such as
// "Sensor[period float64]" or "TallyWords[...string]".
func (f *function) signature() string {
	parts := f.argTypes()
	if f.args != nil {
		for i := range parts {
			parts[i] = f.args[i] + " " + parts[i]
		}
	}
	return f.name + "[" + strings.Join(parts, ", ") + "]"
}

func (f *function) call(ctx context.Context, args []wxf.Expr) (result wxf.Expr, err error) {
	return f.callWith(ctx, nil, args)
}

func (f *function) callWith(ctx context.Context, emit Emitter, args []wxf.Expr) (result wxf.Expr, err error) {
	defer func() {
		if r := recover(); r != nil {
			result = nil
			err = &panicError{function: f.name, value: r, stack: panicStack()}
		}
	}()
	t := f.typ
	first := f.first()
	n := t.NumIn() - first // parameters supplied by the caller
	if t.IsVariadic() {
		if len(args) < n-1 {
			return nil, fmt.Errorf("%s expects at least %d arguments, got %d: %s", f.name, n-1, len(args), f.signature())
		}
	} else if len(args) != n {
		return nil, fmt.Errorf("%s expects %d arguments, got %d: %s", f.name, n, len(args), f.signature())
	}
	in := make([]reflect.Value, 0, first+len(args))
	if f.hasCtx {
		in = append(in, reflect.ValueOf(ctx))
	}
	if f.stream {
		in = append(in, reflect.ValueOf(emit))
	}
	for i, a := range args {
		var pt reflect.Type
		if t.IsVariadic() && i >= n-1 {
			pt = t.In(t.NumIn() - 1).Elem()
		} else {
			pt = t.In(first + i)
		}
		p := reflect.New(pt)
		if err := wxf.Unmarshal(a, p.Interface()); err != nil {
			return nil, fmt.Errorf("argument %s of %s: %v", f.argName(i), f.name, err)
		}
		in = append(in, p.Elem())
	}
	out := f.fn.Call(in)

	switch len(out) {
	case 0:
		return wxf.SymNull, nil
	case 1:
		if t.Out(0) == errorType {
			if !out[0].IsNil() {
				return nil, out[0].Interface().(error)
			}
			return wxf.SymNull, nil
		}
		return wxf.Marshal(out[0].Interface())
	default:
		if !out[1].IsNil() {
			return nil, out[1].Interface().(error)
		}
		return wxf.Marshal(out[0].Interface())
	}
}
