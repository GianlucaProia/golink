package golink

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/GianlucaProia/golink/internal/transport"
	"github.com/GianlucaProia/golink/wxf"
)

// session serves the requests of one connection.
type session struct {
	mc      transport.Conn
	writeMu sync.Mutex // one response at a time on the connection
	mu      sync.Mutex // guards running and streams
	running map[int64]context.CancelFunc
	streams map[int64]*stream
}

func newSession(mc transport.Conn) *session {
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
	status streamStatus
	err    string
	stack  []frame // of a panic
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

// finish records how the stream function ended.
func (st *stream) finish(ctx context.Context, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		st.status = statusStopped
	case err != nil:
		st.status, st.err = statusFailed, err.Error()
		var pe *panicError
		if errors.As(err, &pe) {
			st.stack = pe.stack
		}
	default:
		st.status = statusFinished
	}
}

// drain returns the buffered values and the stream state, and empties the
// buffer. It reports whether the stream has ended.
func (st *stream) drain() (wxf.Expr, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	res := wxf.Association{
		rule(keyItems, wxf.List(st.items...)),
		rule(keyLost, wxf.Integer(st.lost)),
		rule(keyStatus, wxf.String(st.status)),
	}
	st.items = nil
	if st.err != "" {
		res = append(res, rule(keyError, wxf.String(st.err)))
	}
	if st.stack != nil {
		res = append(res, rule(keyStack, stackExpr(st.stack)))
	}
	return res, st.status != statusRunning
}

// reply sends one response. A result that cannot be encoded becomes an error
// response for the same id.
func (s *session) reply(resp wxf.Expr) error {
	s.writeMu.Lock() // also keeps the log records in the order they were taken
	defer s.writeMu.Unlock()
	items, lost := pending.take()
	data, err := wxf.Serialize(attachLog(resp, items, lost))
	if err != nil {
		id := wxf.Expr(wxf.Integer(0))
		if a, ok := resp.(wxf.Association); ok {
			id, _ = lookup(a, keyID)
		}
		e := errResponse(id, fmt.Errorf("cannot encode result: %v", err))
		data, _ = wxf.Serialize(attachLog(e, items, lost))
	}
	logf("response %d bytes", len(data))
	return s.mc.Send(data)
}

// The replies below ignore send errors: a failed send means that the
// connection is gone, and the next Recv ends the session.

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
	id, ok := lookup(a, keyID)
	if !ok {
		id = wxf.Integer(0)
	}
	opE, _ := lookup(a, keyOp)
	op, _ := opE.(wxf.String)
	logf("request %d bytes: op=%s id=%s", len(req), string(op), wxf.InputForm(id))

	switch op {
	case opCall:
		s.startCall(id, a)
	case opStream:
		s.startStream(id, a)
	case opCancel:
		s.cancel(a)
	case opDrain:
		s.drain(id, a)
	case opList:
		_ = s.reply(okResponse(id, describe()))
	case opPing:
		_ = s.reply(okResponse(id, wxf.String(Version)))
	case opLog:
		flushOutput()
		_ = s.reply(okResponse(id, wxf.SymNull)) // the reply carries the records
	case opLogLevel:
		s.setLogLevel(id, a)
	case opStatus:
		_ = s.reply(okResponse(id, s.status()))
	case opQuit:
		_ = s.reply(okResponse(id, wxf.SymNull))
		return true
	default:
		_ = s.reply(errResponse(id, fmt.Errorf("unknown op %q", string(op))))
	}
	return false
}

// setLogLevel changes the level of golink.Log if the request has one, and
// answers with the current level.
func (s *session) setLogLevel(id wxf.Expr, a wxf.Association) {
	if l, ok := lookup(a, keyLevel); ok {
		name, _ := l.(wxf.String)
		level, ok := parseLevel(string(name))
		if !ok {
			_ = s.reply(errResponse(id, fmt.Errorf("unknown log level %s: use Debug, Info, Warn or Error", wxf.InputForm(l))))
			return
		}
		logLevel.Set(level)
	}
	_ = s.reply(okResponse(id, wxf.String(levelName(logLevel.Level()))))
}

// key is the number that identifies a call or a stream: its request id.
func key(id wxf.Expr) int64 {
	k, _ := id.(wxf.Integer)
	return int64(k)
}

// target is the id of the call or stream a cancel or drain request refers to.
func target(a wxf.Association) (int64, bool) {
	t, _ := lookup(a, keyTarget)
	k, ok := t.(wxf.Integer)
	return int64(k), ok
}

func (s *session) cancel(a wxf.Association) {
	t, ok := target(a)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.running[t]; cancel != nil {
		cancel()
		logf("cancelled call %d", t)
	}
}

func (s *session) drain(id wxf.Expr, a wxf.Association) {
	t, _ := target(a)
	s.mu.Lock()
	st := s.streams[t]
	s.mu.Unlock()
	if st == nil {
		_ = s.reply(errResponse(id, fmt.Errorf("unknown stream %d", t)))
		return
	}
	res, ended := st.drain()
	if ended {
		s.mu.Lock()
		delete(s.streams, t)
		s.mu.Unlock()
	}
	_ = s.reply(okResponse(id, res))
}

// resolve finds the function and arguments of a call or stream request.
func (s *session) resolve(id wxf.Expr, a wxf.Association) (*function, []wxf.Expr, bool) {
	nameE, _ := lookup(a, keyFunction)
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
	if argsE, ok := lookup(a, keyArgs); ok {
		var err error
		if args, err = elements(argsE); err != nil {
			_ = s.reply(errResponse(id, fmt.Errorf("bad arguments: %v", err)))
			return nil, nil, false
		}
	}
	return f, args, true
}

// track registers a cancellable call or stream under k. It returns the context
// of the operation and the function that unregisters it when it ends.
func (s *session) track(k int64) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.running[k] = cancel
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		delete(s.running, k)
		s.mu.Unlock()
		cancel()
	}
}

// startCall runs a function in its own goroutine. A second goroutine sends a
// progress message every heartbeat until the function returns, then the
// response.
func (s *session) startCall(id wxf.Expr, a wxf.Association) {
	f, args, ok := s.resolve(id, a)
	if !ok {
		return
	}
	if f.stream {
		_ = s.reply(errResponse(id, fmt.Errorf("%s is a stream function: start it with GoStreamStart", f.name)))
		return
	}
	ctx, done := s.track(key(id))
	go func() {
		defer done()
		var res wxf.Expr
		var err error
		var elapsed time.Duration
		returned := make(chan struct{})
		go func() {
			start := time.Now()
			res, err = f.call(ctx, args)
			elapsed = time.Since(start)
			recordCall(f.name, elapsed, err)
			flushOutput() // what the function printed goes with its response
			close(returned)
		}()
		tick := time.NewTicker(heartbeat)
		defer tick.Stop()
		for {
			select {
			case <-returned:
				var resp wxf.Expr
				if err != nil {
					resp = errResponse(id, err)
				} else {
					resp = okResponse(id, res)
				}
				_ = s.reply(append(resp.(wxf.Association), rule(keyElapsed, wxf.Real(elapsed.Seconds()))))
				return
			case <-tick.C:
				_ = s.reply(progressMsg(id))
			}
		}
	}()
}

// startStream runs a stream function in its own goroutine. Its values wait in
// a buffer until the Wolfram Language side pulls them with drain.
func (s *session) startStream(id wxf.Expr, a wxf.Association) {
	f, args, ok := s.resolve(id, a)
	if !ok {
		return
	}
	if !f.stream {
		_ = s.reply(errResponse(id, fmt.Errorf("%s is not a stream function", f.name)))
		return
	}
	size := defaultStreamBuffer
	if b, ok := lookup(a, keyBuffer); ok {
		if n, ok := b.(wxf.Integer); ok && n > 0 {
			size = int(n)
		}
	}
	st := &stream{max: size, status: statusRunning}
	s.mu.Lock()
	s.streams[key(id)] = st
	s.mu.Unlock()
	ctx, done := s.track(key(id))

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

	go func() {
		defer done()
		start := time.Now()
		_, err := f.callWith(ctx, emit, args)
		recordCall(f.name, time.Since(start), err)
		st.finish(ctx, err)
		logf("stream %s ended: %v", wxf.InputForm(id), err)
	}()
}

// cancelAll stops every running call and stream (connection closed or quit).
func (s *session) cancelAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, cancel := range s.running {
		cancel()
	}
}
