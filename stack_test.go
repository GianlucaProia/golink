package golink

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// A panic two calls deep: deepCaller calls deepHelper, which indexes out of
// range. The stack must start at deepHelper and end at deepCaller.
func deepHelper(xs []int) int { return xs[5] }
func deepCaller() int         { return deepHelper([]int{1}) + 1 }

func streamPanic(ctx context.Context, emit Emitter) error {
	var m map[string]int
	//lint:ignore SA5000 the panic is what this test function is for
	m["x"] = 1 // assignment to entry in nil map
	return nil
}

func init() {
	Export("deep", deepCaller)
	Export("streamPanic", streamPanic)
}

// stackOf returns the frames in a response or drain result.
func stackOf(t *testing.T, a wxf.Association) []frame {
	t.Helper()
	s, ok := lookup(a, keyStack)
	if !ok {
		t.Fatalf("no stack in %s", wxf.InputForm(a))
	}
	var frames []frame
	for _, e := range s.(wxf.Function).Args {
		f := e.(wxf.Association)
		fn, _ := lookup(f, frameFunction)
		file, _ := lookup(f, frameFile)
		line, _ := lookup(f, frameLine)
		frames = append(frames, frame{string(fn.(wxf.String)), string(file.(wxf.String)), int(line.(wxf.Integer))})
	}
	return frames
}

func checkFrames(t *testing.T, frames []frame, want ...string) {
	t.Helper()
	if len(frames) != len(want) {
		t.Fatalf("frames %+v, want %v", frames, want)
	}
	for i, f := range frames {
		if !strings.HasSuffix(f.Function, want[i]) {
			t.Errorf("frame %d is %s, want ...%s", i, f.Function, want[i])
		}
		if !strings.HasSuffix(f.File, "stack_test.go") || f.Line <= 0 {
			t.Errorf("frame %d at %s:%d", i, f.File, f.Line)
		}
	}
}

func TestPanicStack(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	s.handle(req("call", 1, "deep"))
	e, _ := wxf.Deserialize(<-fc.out)
	for {
		if p, _ := lookup(e.(wxf.Association), keyProgress); p != wxf.SymTrue {
			break
		}
		e, _ = wxf.Deserialize(<-fc.out)
	}
	a := e.(wxf.Association)
	msg, _ := lookup(a, keyError)
	if !strings.HasPrefix(string(msg.(wxf.String)), "panic in deep: runtime error: index out of range") {
		t.Errorf("message %v", msg)
	}
	checkFrames(t, stackOf(t, a), ".deepHelper", ".deepCaller")
}

func TestErrorWithoutStack(t *testing.T) {
	// a returned error is an expected outcome, not a bug: no stack
	fc := newFake()
	s := newSession(fc)
	s.handle(req("call", 1, "fail"))
	e, _ := wxf.Deserialize(<-fc.out)
	if _, ok := lookup(e.(wxf.Association), keyStack); ok {
		t.Error("a returned error carries a stack")
	}
}

func TestStreamPanicStack(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	s.handle(req("stream", 1, "streamPanic"))
	<-fc.out // started
	drainReq := mustSerialize(t, wxf.Association{rule(keyOp, wxf.String(opDrain)), rule(keyID, wxf.Integer(2)), rule(keyTarget, wxf.Integer(1))})
	for i := 0; i < 100; i++ {
		s.handle(drainReq)
		e, _ := wxf.Deserialize(<-fc.out)
		res, _ := lookup(e.(wxf.Association), keyResult)
		r := res.(wxf.Association)
		if st, _ := lookup(r, keyStatus); st == wxf.String(statusFailed) {
			checkFrames(t, stackOf(t, r), ".streamPanic")
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the stream did not fail")
}
