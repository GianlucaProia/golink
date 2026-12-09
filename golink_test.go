package golink

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// fakeConn feeds requests and collects responses.
type fakeConn struct {
	in  chan []byte
	out chan []byte
}

func newFake() *fakeConn { return &fakeConn{in: make(chan []byte, 16), out: make(chan []byte, 16)} }
func (f *fakeConn) Recv() ([]byte, error) {
	b, ok := <-f.in
	if !ok {
		return nil, errors.New("closed")
	}
	return b, nil
}
func (f *fakeConn) Send(b []byte) error { f.out <- b; return nil }
func (f *fakeConn) Close() error        { return nil }

func req(op string, id int64, fn string, args ...wxf.Expr) []byte {
	a := wxf.Association{{Key: wxf.String("op"), Value: wxf.String(op)}, {Key: wxf.String("id"), Value: wxf.Integer(id)}}
	if fn != "" {
		a = append(a, wxf.Rule{Key: wxf.String("function"), Value: wxf.String(fn)},
			wxf.Rule{Key: wxf.String("args"), Value: wxf.List(args...)})
	}
	b, _ := wxf.Serialize(a)
	return b
}

func cancelReq(target int64) []byte {
	b, _ := wxf.Serialize(wxf.Association{{Key: wxf.String("op"), Value: wxf.String("cancel")}, {Key: wxf.String("target"), Value: wxf.Integer(target)}})
	return b
}

type answer struct {
	id       int64
	ok       bool
	val      string
	progress bool
}

func decode(t *testing.T, b []byte) answer {
	t.Helper()
	e, err := wxf.Deserialize(b)
	if err != nil {
		t.Fatal(err)
	}
	a := e.(wxf.Association)
	id, _ := lookup(a, "id")
	if p, _ := lookup(a, "progress"); p == wxf.SymTrue {
		return answer{id: int64(id.(wxf.Integer)), progress: true}
	}
	ok, _ := lookup(a, "ok")
	key := "error"
	if ok == wxf.SymTrue {
		key = "result"
	}
	v, _ := lookup(a, key)
	return answer{id: int64(id.(wxf.Integer)), ok: ok == wxf.SymTrue, val: wxf.InputForm(v)}
}

// final reads messages until a non-progress one arrives; it returns it and
// the number of progress messages skipped.
func final(t *testing.T, out chan []byte) (answer, int) {
	t.Helper()
	n := 0
	for {
		select {
		case b := <-out:
			a := decode(t, b)
			if !a.progress {
				return a, n
			}
			n++
		case <-time.After(5 * time.Second):
			t.Fatal("timeout")
		}
	}
}

func run(t *testing.T, reqs ...[]byte) []answer {
	t.Helper()
	fc := newFake()
	s := newSession(fc)
	n := 0
	for _, r := range reqs {
		s.handle(r)
		if e, _ := wxf.Deserialize(r); e != nil {
			if op, _ := lookup(e.(wxf.Association), "op"); op != wxf.String("cancel") {
				n++
			}
		} else {
			n++
		}
	}
	var out []answer
	for i := 0; i < n; i++ {
		a, _ := final(t, fc.out)
		out = append(out, a)
	}
	return out
}

func init() {
	Export("add", func(a, b float64) float64 { return a + b })
	Export("fail", func() (int, error) { return 0, errors.New("nope") })
	Export("boom", func() { panic("x") })
	Export("join", func(sep string, xs ...string) string {
		out := ""
		for i, x := range xs {
			if i > 0 {
				out += sep
			}
			out += x
		}
		return out
	})
	Export("wait", func(ctx context.Context, sec float64) (string, error) {
		select {
		case <-time.After(time.Duration(sec * float64(time.Second))):
			return "done", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	Export("ctxjoin", func(ctx context.Context, xs ...string) int { return len(xs) })
	Export("scale", func(x, factor float64) float64 { return x * factor },
		Doc("Multiplies x by factor."), Args("x", "factor"))
	Export("ticks", func(ctx context.Context, emit Emitter, n int) error {
		for i := 0; n == 0 || i < n; i++ {
			if err := emit(i); err != nil {
				return err
			}
			time.Sleep(5 * time.Millisecond)
		}
		return nil
	}, Args("n"))
}

func TestCalls(t *testing.T) {
	cases := []struct {
		req  []byte
		ok   bool
		want string
	}{
		{req("call", 1, "add", wxf.Integer(2), wxf.Real(0.5)), true, "2.5"},
		{req("call", 2, "add", wxf.Integer(2)), false, `"add expects 2 arguments, got 1: add[float64, float64]"`},
		{req("call", 3, "add", wxf.String("a"), wxf.Integer(1)), false, ""},
		{req("call", 4, "fail"), false, `"nope"`},
		{req("call", 5, "boom"), false, `"panic in boom: x"`},
		{req("call", 6, "join", wxf.String("-"), wxf.String("a"), wxf.String("b")), true, `"a-b"`},
		{req("call", 7, "join", wxf.String("-")), true, `""`},
		{req("call", 8, "missing"), false, `"unknown function \"missing\""`},
		{req("ping", 9, ""), true, `"` + Version + `"`},
		{req("call", 10, "ctxjoin", wxf.String("a"), wxf.String("b")), true, "2"},
		{req("call", 11, "wait", wxf.Real(0.01)), true, `"done"`},
		{req("call", 12, "scale", wxf.Integer(2)), false, `"scale expects 2 arguments, got 1: scale[x float64, factor float64]"`},
		{req("call", 13, "scale", wxf.Integer(2), wxf.String("big")), false, ""},
		{[]byte("garbage"), false, ""},
	}
	for i, c := range cases {
		got := run(t, c.req)[0]
		if got.ok != c.ok || (c.want != "" && got.val != c.want) {
			t.Errorf("case %d: got %+v", i, got)
		}
	}
}

func TestCancelAndConcurrency(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	start := time.Now()
	s.handle(req("call", 1, "wait", wxf.Real(10))) // long call
	s.handle(req("call", 2, "add", wxf.Integer(1), wxf.Integer(1)))
	first, _ := final(t, fc.out) // the quick call must not wait for the long one
	if first.id != 2 || first.val != "2." {
		t.Fatalf("expected quick answer first, got %+v", first)
	}
	time.Sleep(200 * time.Millisecond) // let some heartbeats go out
	s.handle(cancelReq(1))
	second, beats := final(t, fc.out)
	if beats < 2 {
		t.Errorf("expected heartbeats during the long call, got %d", beats)
	}
	if second.id != 1 || second.ok || second.val != `"context canceled"` {
		t.Fatalf("cancel: got %+v", second)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("cancel did not stop the call")
	}
}

func TestQuitAndDescribe(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	if !s.handle(req("quit", 1, "")) {
		t.Error("quit not reported")
	}
	s.handle(req("list", 2, ""))
	<-fc.out
	got, _ := final(t, fc.out)
	if !got.ok {
		t.Fatal(got)
	}
	// wait takes (ctx, float64): only float64 is listed
	for _, want := range []string{
		`<|"Name" -> "wait", "Arguments" -> {"float64"}, "Results" -> {"string", "error"}, "Cancellable" -> True, "Stream" -> False, "ArgumentNames" -> {}, "Description" -> ""|>`,
		`<|"Name" -> "scale", "Arguments" -> {"float64", "float64"}, "Results" -> {"float64"}, "Cancellable" -> False, "Stream" -> False, "ArgumentNames" -> {"x", "factor"}, "Description" -> "Multiplies x by factor."|>`,
	} {
		if !contains(got.val, want) {
			t.Errorf("describe missing %s\n in %s", want, got.val)
		}
	}
}

func TestNamedArgumentError(t *testing.T) {
	got := run(t, req("call", 1, "scale", wxf.Integer(2), wxf.String("big")))[0]
	if got.ok || !contains(got.val, "argument factor of scale") {
		t.Errorf("got %+v", got)
	}
	got = run(t, req("call", 2, "add", wxf.Integer(2), wxf.String("big")))[0]
	if got.ok || !contains(got.val, "argument 2 of add") {
		t.Errorf("got %+v", got)
	}
}

func TestSignature(t *testing.T) {
	for name, want := range map[string]string{
		"add":     "add[float64, float64]",
		"join":    "join[string, ...string]",
		"ctxjoin": "ctxjoin[...string]",
		"ticks":   "ticks[n int]",
		"scale":   "scale[x float64, factor float64]",
	} {
		if got := functions[name].signature(); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestExportArgsMismatch(t *testing.T) {
	for _, c := range []struct {
		fn   any
		opts []Option
	}{
		{func(a, b int) int { return a + b }, []Option{Args("a")}},
		{func(a int) int { return a }, []Option{Args("a", "b")}},
		{func(ctx context.Context, emit Emitter, n int) error { return nil }, []Option{Args("ctx", "emit", "n")}},
		{func(a int) int { return a }, []Option{Args("")}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Export with %d names for %v did not panic", len(c.opts), c.fn)
				}
			}()
			Export("bad", c.fn, c.opts...)
		}()
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestReadyCommandRoundTrip(t *testing.T) {
	name, props, err := parseCommand(readyCommand("REP"))
	if err != nil || name != "READY" || props["Socket-Type"] != "REP" {
		t.Fatal(name, props, err)
	}
}

func TestStream(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	sreq := func(id int64, n int, buffer int) []byte {
		a := wxf.Association{{Key: wxf.String("op"), Value: wxf.String("stream")},
			{Key: wxf.String("id"), Value: wxf.Integer(id)}, {Key: wxf.String("function"), Value: wxf.String("ticks")},
			{Key: wxf.String("args"), Value: wxf.List(wxf.Integer(n))}}
		if buffer > 0 {
			a = append(a, wxf.Rule{Key: wxf.String("buffer"), Value: wxf.Integer(buffer)})
		}
		b, _ := wxf.Serialize(a)
		return b
	}
	drain := func(id, target int64) answer {
		b, _ := wxf.Serialize(wxf.Association{{Key: wxf.String("op"), Value: wxf.String("drain")},
			{Key: wxf.String("id"), Value: wxf.Integer(id)}, {Key: wxf.String("target"), Value: wxf.Integer(target)}})
		s.handle(b)
		a, _ := final(t, fc.out)
		return a
	}

	// finite stream: 3 values then Finished
	s.handle(sreq(2, 3, 0))
	if a, _ := final(t, fc.out); !a.ok || a.val != "2" {
		t.Fatal("stream start", a)
	}
	time.Sleep(100 * time.Millisecond)
	if a := drain(3, 2); a.val != `<|"items" -> {0, 1, 2}, "lost" -> 0, "status" -> "Finished"|>` {
		t.Fatal("drain:", a.val)
	}
	if a := drain(4, 2); a.ok {
		t.Fatal("a finished stream must be forgotten after its final drain")
	}

	// endless stream with a small buffer: values beyond it are counted as lost
	s.handle(sreq(5, 0, 4))
	final(t, fc.out)
	time.Sleep(60 * time.Millisecond) // ~12 values, buffer 4
	a := drain(6, 5)
	if !contains(a.val, `"status" -> "Running"`) || contains(a.val, `"lost" -> 0,`) {
		t.Fatal("expected running stream with losses:", a.val)
	}
	s.handle(cancelReq(5))
	time.Sleep(30 * time.Millisecond)
	if a := drain(7, 5); !contains(a.val, `"status" -> "Stopped"`) {
		t.Fatal("expected Stopped:", a.val)
	}

	// calling a stream as a normal function is an error
	s.handle(req("call", 8, "ticks", wxf.Integer(1)))
	if a, _ := final(t, fc.out); a.ok {
		t.Fatal("call of a stream function should fail")
	}
}
