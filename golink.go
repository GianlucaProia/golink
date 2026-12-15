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
package golink

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// Version of the GoLink protocol.
const Version = "0.3.0"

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

// ---------------------------------------------------------------------------
// Calling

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

// signature is the call form shown to the Wolfram Language user, such as
// "Sensor[period float64]" or "TallyWords[...string]".
func (f *function) signature() string {
	t := f.typ
	var parts []string
	for i := f.first(); i < t.NumIn(); i++ {
		s := t.In(i).String()
		if t.IsVariadic() && i == t.NumIn()-1 {
			s = "..." + t.In(i).Elem().String()
		}
		if f.args != nil {
			s = f.args[i-f.first()] + " " + s
		}
		parts = append(parts, s)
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
			err = fmt.Errorf("panic in %s: %v", f.name, r)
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

// ---------------------------------------------------------------------------
// Protocol
//
//	request   <|"op" -> "call", "id" -> n, "function" -> name, "args" -> {...}|>
//	          <|"op" -> "cancel", "target" -> n|>          (no response)
//	          <|"op" -> "list" | "ping" | "quit", "id" -> n|>
//	response  <|"id" -> n, "ok" -> True, "result" -> ...|>
//	          <|"id" -> n, "ok" -> False, "error" -> message|>
//	progress  <|"id" -> n, "progress" -> True|>   (every heartbeat while a call runs)
//
// Streams are buffered in Go and pulled by the Wolfram Language side
// (pushing them proved lossy: SocketListen in Mathematica 12.1 drops data):
//
//	request   <|"op" -> "stream", "id" -> n, "function" -> name, "args" -> {...}, "buffer" -> max|>
//	response  <|"id" -> n, "ok" -> True, "result" -> n|>        (stream started; n is its id)
//	request   <|"op" -> "drain", "id" -> m, "target" -> n|>
//	response  <|"id" -> m, "ok" -> True, "result" -> <|"items" -> {...}, "lost" -> k,
//	              "status" -> "Running"|"Finished"|"Stopped"|"Failed", "error" -> msg|>|>
//
// A stream is stopped with the same "cancel" request used for calls.
//
// The heartbeat lets the Wolfram Language side use plain blocking reads,
// which are fast, and still regain control regularly to honour Alt+. and
// time limits. Calls shorter than one heartbeat send no progress message.
// Calls run concurrently and may complete in any order; the id ties each
// response to its request. A request without id gets id 0.

func lookup(a wxf.Association, key string) (wxf.Expr, bool) {
	for _, r := range a {
		if s, ok := r.Key.(wxf.String); ok && string(s) == key {
			return r.Value, true
		}
	}
	return nil, false
}

func okResponse(id wxf.Expr, result wxf.Expr) wxf.Expr {
	return wxf.Association{
		{Key: wxf.String("id"), Value: id},
		{Key: wxf.String("ok"), Value: wxf.SymTrue},
		{Key: wxf.String("result"), Value: result},
	}
}

func errResponse(id wxf.Expr, err error) wxf.Expr {
	logf("error: %v", err)
	return wxf.Association{
		{Key: wxf.String("id"), Value: id},
		{Key: wxf.String("ok"), Value: wxf.SymFalse},
		{Key: wxf.String("error"), Value: wxf.String(err.Error())},
	}
}

// heartbeat is the interval of progress messages during a call
// (-golink-heartbeat <milliseconds>).
var heartbeat = 50 * time.Millisecond

func progressMsg(id wxf.Expr) wxf.Expr {
	return wxf.Association{
		{Key: wxf.String("id"), Value: id},
		{Key: wxf.String("progress"), Value: wxf.SymTrue},
	}
}

// logger is set by -golink-log <file>; nil disables logging.
var logger *log.Logger

func logf(format string, args ...any) {
	if logger != nil {
		logger.Printf(format, args...)
	}
}

// session serves one connection.
type session struct {
	mc      conn
	writeMu sync.Mutex
	mu      sync.Mutex
	running map[int64]context.CancelFunc
	streams map[int64]*stream
	wg      sync.WaitGroup
}

func newSession(mc conn) *session {
	return &session{mc: mc, running: map[int64]context.CancelFunc{}, streams: map[int64]*stream{}}
}

// defaultStreamBuffer is the number of values a stream keeps while waiting
// to be pulled; older values are dropped (and counted as lost) beyond it.
const defaultStreamBuffer = 10000

// stream holds the values emitted by a stream function until they are pulled.
type stream struct {
	mu     sync.Mutex
	items  []wxf.Expr
	max    int
	lost   int
	status string // Running, Finished, Stopped, Failed
	err    string
}

func (st *stream) push(e wxf.Expr) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.items) >= st.max {
		drop := len(st.items) - st.max + 1
		st.items = st.items[drop:]
		st.lost += drop
	}
	st.items = append(st.items, e)
}

// drain returns the buffered values and the stream state, and empties the buffer.
func (st *stream) drain() (wxf.Expr, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	items := wxf.List(st.items...)
	st.items = nil
	res := wxf.Association{
		{Key: wxf.String("items"), Value: items},
		{Key: wxf.String("lost"), Value: wxf.Integer(st.lost)},
		{Key: wxf.String("status"), Value: wxf.String(st.status)},
	}
	if st.err != "" {
		res = append(res, wxf.Rule{Key: wxf.String("error"), Value: wxf.String(st.err)})
	}
	return res, st.status != "Running"
}

func (s *session) reply(resp wxf.Expr) error {
	data, err := wxf.Serialize(resp)
	if err != nil {
		id := wxf.Expr(wxf.Integer(0))
		if a, ok := resp.(wxf.Association); ok {
			id, _ = lookup(a, "id")
		}
		data, _ = wxf.Serialize(errResponse(id, fmt.Errorf("cannot encode result: %v", err)))
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	logf("response %d bytes", len(data))
	return s.mc.Send(data)
}

// handle processes one request; it reports whether the session must end.
func (s *session) handle(req []byte) (quit bool) {
	e, err := wxf.Deserialize(req)
	if err != nil {
		_ = s.reply(errResponse(wxf.Integer(0), fmt.Errorf("bad request: %v", err)))
		return false
	}
	a, ok := e.(wxf.Association)
	if !ok {
		_ = s.reply(errResponse(wxf.Integer(0), errors.New("bad request: not an association")))
		return false
	}
	id, ok := lookup(a, "id")
	if !ok {
		id = wxf.Integer(0)
	}
	opE, _ := lookup(a, "op")
	op, _ := opE.(wxf.String)
	logf("request %d bytes: op=%s id=%s", len(req), string(op), wxf.InputForm(id))

	switch op {
	case "call":
		s.startCall(id, a)
	case "cancel":
		target, _ := lookup(a, "target")
		if t, ok := target.(wxf.Integer); ok {
			s.mu.Lock()
			if cancel := s.running[int64(t)]; cancel != nil {
				cancel()
				logf("cancelled call %d", t)
			}
			s.mu.Unlock()
		}
	case "drain":
		target, _ := lookup(a, "target")
		t, _ := target.(wxf.Integer)
		s.mu.Lock()
		st := s.streams[int64(t)]
		s.mu.Unlock()
		if st == nil {
			_ = s.reply(errResponse(id, fmt.Errorf("unknown stream %d", t)))
			break
		}
		res, finished := st.drain()
		if finished {
			s.mu.Lock()
			delete(s.streams, int64(t))
			s.mu.Unlock()
		}
		_ = s.reply(okResponse(id, res))
	case "stream":
		s.startStream(id, a)
	case "list":
		_ = s.reply(okResponse(id, describe()))
	case "ping":
		_ = s.reply(okResponse(id, wxf.String(Version)))
	case "quit":
		_ = s.reply(okResponse(id, wxf.SymNull))
		return true
	default:
		_ = s.reply(errResponse(id, fmt.Errorf("unknown op %q", string(op))))
	}
	return false
}

// resolve finds the function and arguments of a call or stream request.
func (s *session) resolve(id wxf.Expr, a wxf.Association) (*function, []wxf.Expr, bool) {
	nameE, _ := lookup(a, "function")
	name, ok := nameE.(wxf.String)
	if !ok {
		_ = s.reply(errResponse(id, errors.New("bad request: missing function name")))
		return nil, nil, false
	}
	mu.RLock()
	f := functions[string(name)]
	mu.RUnlock()
	if f == nil {
		_ = s.reply(errResponse(id, fmt.Errorf("unknown function %q", string(name))))
		return nil, nil, false
	}
	var args []wxf.Expr
	if argsE, ok := lookup(a, "args"); ok {
		var err error
		if args, err = elements(argsE); err != nil {
			_ = s.reply(errResponse(id, fmt.Errorf("bad arguments: %v", err)))
			return nil, nil, false
		}
	}
	return f, args, true
}

func (s *session) startStream(id wxf.Expr, a wxf.Association) {
	f, args, ok := s.resolve(id, a)
	if !ok {
		return
	}
	if !f.stream {
		_ = s.reply(errResponse(id, fmt.Errorf("%s is not a stream function", f.name)))
		return
	}
	max := defaultStreamBuffer
	if b, ok := lookup(a, "buffer"); ok {
		if n, ok := b.(wxf.Integer); ok && n > 0 {
			max = int(n)
		}
	}
	st := &stream{max: max, status: "Running"}
	ctx, cancel := context.WithCancel(context.Background())
	key, _ := id.(wxf.Integer)
	s.mu.Lock()
	s.running[int64(key)] = cancel
	s.streams[int64(key)] = st
	s.mu.Unlock()

	emit := func(v any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		e, err := wxf.Marshal(v)
		if err != nil {
			return err
		}
		st.push(e)
		return nil
	}
	_ = s.reply(okResponse(id, id)) // started

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.running, int64(key))
			s.mu.Unlock()
			cancel()
		}()
		_, err := f.callWith(ctx, emit, args)
		st.mu.Lock()
		switch {
		case ctx.Err() != nil:
			st.status = "Stopped"
		case err != nil:
			st.status, st.err = "Failed", err.Error()
		default:
			st.status = "Finished"
		}
		st.mu.Unlock()
		logf("stream %s ended: %v", wxf.InputForm(id), err)
	}()
}

func (s *session) startCall(id wxf.Expr, a wxf.Association) {
	f, args, ok := s.resolve(id, a)
	if !ok {
		return
	}
	if f.stream {
		_ = s.reply(errResponse(id, fmt.Errorf("%s is a stream function: start it with GoStreamStart", f.name)))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	key, _ := id.(wxf.Integer)
	s.mu.Lock()
	s.running[int64(key)] = cancel
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.running, int64(key))
			s.mu.Unlock()
			cancel()
		}()
		var res wxf.Expr
		var err error
		done := make(chan struct{})
		go func() {
			res, err = f.call(ctx, args)
			close(done)
		}()
		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for {
			select {
			case <-done:
				if err != nil {
					_ = s.reply(errResponse(id, err))
				} else {
					_ = s.reply(okResponse(id, res))
				}
				return
			case <-tick.C:
				_ = s.reply(progressMsg(id))
			}
		}
	}()
}

// cancelAll stops every running call (connection closed or quit).
func (s *session) cancelAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, cancel := range s.running {
		cancel()
	}
}

// elements returns the parts of a List; a packed array (which the Wolfram
// Language may send for a list of numbers) is split into its rows.
func elements(e wxf.Expr) ([]wxf.Expr, error) {
	var parts []wxf.Expr
	if err := wxf.Unmarshal(e, &parts); err != nil {
		return nil, err
	}
	return parts, nil
}

func describe() wxf.Expr {
	mu.RLock()
	names := make([]string, 0, len(functions))
	for n := range functions {
		names = append(names, n)
	}
	mu.RUnlock()
	sort.Strings(names)
	list := make([]wxf.Expr, 0, len(names))
	for _, n := range names {
		f := functions[n]
		t := f.typ
		var ins []wxf.Expr
		for i := f.first(); i < t.NumIn(); i++ {
			s := t.In(i).String()
			if t.IsVariadic() && i == t.NumIn()-1 {
				s = "..." + t.In(i).Elem().String()
			}
			ins = append(ins, wxf.String(s))
		}
		names := make([]wxf.Expr, len(f.args))
		for i, a := range f.args {
			names[i] = wxf.String(a)
		}
		outs := make([]wxf.Expr, t.NumOut())
		for i := range outs {
			outs[i] = wxf.String(t.Out(i).String())
		}
		list = append(list, wxf.Association{
			{Key: wxf.String("Name"), Value: wxf.String(n)},
			{Key: wxf.String("Arguments"), Value: wxf.List(ins...)},
			{Key: wxf.String("Results"), Value: wxf.List(outs...)},
			{Key: wxf.String("Cancellable"), Value: boolSym(f.hasCtx)},
			{Key: wxf.String("Stream"), Value: boolSym(f.stream)},
			{Key: wxf.String("ArgumentNames"), Value: wxf.List(names...)},
			{Key: wxf.String("Description"), Value: wxf.String(f.doc)},
		})
	}
	return wxf.List(list...)
}

func boolSym(b bool) wxf.Expr {
	if b {
		return wxf.SymTrue
	}
	return wxf.SymFalse
}

// ---------------------------------------------------------------------------
// Serving

// Run serves the exported functions until the Wolfram Language side quits or
// closes the process's standard input. Command-line settings:
// -golink-transport tcp|zmq (default tcp) and -golink-log <file>.
// On a startup error it prints it and exits with status 1.
func Run() {
	opt := parseOptions(os.Args[1:])
	if opt.heartbeat > 0 {
		heartbeat = opt.heartbeat
	}
	if opt.logFile != "" {
		// The path comes from the LogFile option of GoLinkStart, chosen by the user who starts the program.
		if f, err := os.Create(opt.logFile); err == nil { // #nosec G703 G304 -- path chosen by the user
			logger = log.New(f, "", log.Ltime|log.Lmicroseconds)
		}
	}
	// the parent closing our stdin (kernel quit, KillProcess) ends the program
	stdinClosed := func() { os.Exit(0) }
	if err := serve(opt.transport, os.Stdin, os.Stdout, stdinClosed); err != nil {
		fmt.Fprintln(os.Stdout, "GOLINK ERROR", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// options are the command-line settings that GoLinkStart passes to the program.
type options struct {
	transport string        // -golink-transport tcp|zmq
	heartbeat time.Duration // -golink-heartbeat <milliseconds>
	logFile   string        // -golink-log <file>
}

// parseOptions reads the GoLink settings and ignores every other argument,
// which belongs to the user's program.
func parseOptions(args []string) options {
	opt := options{transport: "tcp"}
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "-golink-transport":
			opt.transport = args[i+1]
		case "-golink-heartbeat":
			if ms, err := strconv.Atoi(args[i+1]); err == nil && ms > 0 {
				opt.heartbeat = time.Duration(ms) * time.Millisecond
			}
		case "-golink-log":
			opt.logFile = args[i+1]
		}
	}
	return opt
}

// serve announces the port on stdout and serves connections until a quit
// request. stdinClosed is called when stdin reaches its end.
func serve(transport string, stdin io.Reader, stdout io.Writer, stdinClosed func()) error {
	if transport != "zmq" && transport != "tcp" {
		return fmt.Errorf("unknown transport %q", transport)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0") // loopback only
	if err != nil {
		return err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	go func() {
		_, _ = io.Copy(io.Discard, bufio.NewReader(stdin))
		stdinClosed()
	}()

	fmt.Fprintf(stdout, "GOLINK READY %s %d\n", transport, port)

	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		if serveConn(transport, c) {
			return nil
		}
	}
}

// serveConn answers requests on one connection; it reports whether a quit
// request was received.
func serveConn(transport string, c net.Conn) bool {
	var mc conn
	if transport == "tcp" {
		mc = newTCPConn(c)
	} else {
		z, err := newZMTPConn(c)
		if err != nil {
			logf("handshake failed: %v", err)
			c.Close()
			return false
		}
		mc = z
	}
	defer mc.Close()
	logf("connection from %v (%s)", c.RemoteAddr(), transport)
	s := newSession(mc)
	defer s.cancelAll()
	for {
		req, err := mc.Recv()
		if err != nil {
			logf("recv: %v", err)
			return false
		}
		if s.handle(req) {
			return true
		}
	}
}
