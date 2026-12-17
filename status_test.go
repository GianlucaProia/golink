package golink

import (
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// finalAssoc handles one request and returns its response, skipping the
// progress messages.
func finalAssoc(t *testing.T, s *session, fc *fakeConn, r []byte) wxf.Association {
	t.Helper()
	s.handle(r)
	for {
		select {
		case b := <-fc.out:
			e, err := wxf.Deserialize(b)
			if err != nil {
				t.Fatal(err)
			}
			a := e.(wxf.Association)
			if p, _ := lookup(a, keyProgress); p == wxf.SymTrue {
				continue
			}
			return a
		case <-time.After(5 * time.Second):
			t.Fatal("no response")
		}
	}
}

// funcStat returns the statistics of one function from a status result.
func funcStat(t *testing.T, status wxf.Association, name string) wxf.Association {
	t.Helper()
	fs, _ := lookup(status, stFunctions)
	parts, err := elements(fs)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		a := p.(wxf.Association)
		if n, _ := lookup(a, statName); n == wxf.String(name) {
			return a
		}
	}
	t.Fatalf("no statistics for %s in %s", name, wxf.InputForm(fs))
	return nil
}

func count(t *testing.T, a wxf.Association, key string) int64 {
	t.Helper()
	v, _ := lookup(a, key)
	n, ok := v.(wxf.Integer)
	if !ok {
		t.Fatalf("%s: %s is not an integer", key, wxf.InputForm(v))
	}
	return int64(n)
}

func TestElapsedAndStatus(t *testing.T) {
	fc := newFake()
	s := newSession(fc)

	// every call response carries the time the function ran in Go
	resp := finalAssoc(t, s, fc, req(opCall, 1, "wait", wxf.Real(0.05)))
	el, ok := lookup(resp, keyElapsed)
	if r, isReal := el.(wxf.Real); !ok || !isReal || float64(r) < 0.04 || float64(r) > 2 {
		t.Fatalf("elapsed of wait(0.05): %s", wxf.InputForm(el))
	}
	resp = finalAssoc(t, s, fc, req(opCall, 2, "fail"))
	if _, ok := lookup(resp, keyElapsed); !ok {
		t.Fatal("an error response has no elapsed")
	}
	finalAssoc(t, s, fc, req(opCall, 3, "boom"))

	resp = finalAssoc(t, s, fc, req(opStatus, 4, ""))
	if ok, _ := lookup(resp, keyOK); ok != wxf.SymTrue {
		t.Fatalf("status failed: %s", wxf.InputForm(resp))
	}
	r, _ := lookup(resp, keyResult)
	st := r.(wxf.Association)
	for _, k := range []string{stUptime, stGoVersion, stSystem, stCPUs, stGoroutines, stMemory,
		stCalls, stStreams, stLogWaiting, stLogLevel, stProtocol, stFunctions} {
		if _, ok := lookup(st, k); !ok {
			t.Errorf("status has no %q", k)
		}
	}
	if count(t, st, stGoroutines) < 1 || count(t, st, stCPUs) < 1 {
		t.Errorf("status: %s", wxf.InputForm(st))
	}
	if count(t, funcStat(t, st, "wait"), statCalls) < 1 {
		t.Error("wait not counted")
	}
	if count(t, funcStat(t, st, "fail"), statErrors) < 1 {
		t.Error("the error of fail not counted")
	}
	if count(t, funcStat(t, st, "boom"), statPanics) < 1 {
		t.Error("the panic of boom not counted")
	}
	mx, _ := lookup(funcStat(t, st, "wait"), statMax)
	if q := wxf.InputForm(mx); len(q) < 10 || q[:9] != "Quantity[" {
		t.Errorf("MaxTime of wait: %s", q)
	}
}

func TestStreamCounted(t *testing.T) {
	fc := newFake()
	s := newSession(fc)
	finalAssoc(t, s, fc, req(opStream, 1, "ticks", wxf.Integer(3)))
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp := finalAssoc(t, s, fc, req(opStatus, 2, ""))
		r, _ := lookup(resp, keyResult)
		st := r.(wxf.Association)
		streams, _ := lookup(st, stStreams)
		if count(t, streams.(wxf.Association), streamsRunning) == 0 {
			if count(t, funcStat(t, st, "ticks"), statCalls) < 1 {
				t.Fatal("finished stream not counted")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("stream still running")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
