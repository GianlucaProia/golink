package gocompile

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// panicMessage runs f and returns the message of its panic, or "" without one.
func panicMessage(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

func TestIx(t *testing.T) {
	for _, c := range []struct {
		i    int64
		n, w int
	}{{1, 3, 0}, {3, 3, 2}, {-1, 3, 2}, {-3, 3, 0}} {
		if got := Ix(c.i, c.n); got != c.w {
			t.Errorf("Ix(%d, %d) = %d, want %d", c.i, c.n, got, c.w)
		}
	}
	for _, i := range []int64{0, 4, -4} {
		msg := panicMessage(func() { Ix(i, 3) })
		if !strings.Contains(msg, "does not exist") {
			t.Errorf("Ix(%d, 3): panic %q, want a part that does not exist", i, msg)
		}
	}
}

// Mod and Quotient as in the Wolfram Language: Mod[a, b] has the sign of b,
// Quotient[a, b] rounds towards minus infinity, a == b Quotient[a, b] + Mod[a, b].
func TestModQuot(t *testing.T) {
	for _, c := range []struct{ a, b, mod, quot int64 }{
		{7, 3, 1, 2}, {-7, 3, 2, -3}, {7, -3, -2, -3}, {-7, -3, -1, 2}, {6, 3, 0, 2}, {-6, 3, 0, -2},
	} {
		if m, q := ModInt(c.a, c.b), QuotInt(c.a, c.b); m != c.mod || q != c.quot {
			t.Errorf("Mod, Quotient of %d, %d = %d, %d; want %d, %d", c.a, c.b, m, q, c.mod, c.quot)
		}
	}
	for _, c := range []struct{ a, b, w float64 }{{7.5, 2, 1.5}, {-7.5, 2, 0.5}, {7.5, -2, -0.5}} {
		if got := ModReal(c.a, c.b); math.Abs(got-c.w) > 1e-12 {
			t.Errorf("ModReal(%g, %g) = %g, want %g", c.a, c.b, got, c.w)
		}
	}
}

func TestSmall(t *testing.T) {
	if AbsInt(-4) != 4 || AbsInt(4) != 4 || Ipow(3, 4) != 81 || Ipow(5, 0) != 1 || Boole(true) != 1 || Boole(false) != 0 {
		t.Error("AbsInt, Ipow or Boole")
	}
}

func TestLists(t *testing.T) {
	v, w := []float64{1, 2, 3}, []float64{4, 5, 6}
	m := [][]float64{{1, 2}, {3, 4}, {5, 6}}
	checks := []struct {
		name      string
		got, want any
	}{
		{"Sum", Sum(v), 6.0},
		{"Dot", Dot(v, w), 32.0},
		{"MulMV", MulMV([][]float64{{1, 2, 3}, {0, 1, 0}}, v), []float64{14, 2}},
		{"MulVM", MulVM(v, m), []float64{22, 28}},
		{"MulMM", MulMM([][]float64{{1, 0, 1}}, m), [][]float64{{6, 8}}},
		{"Vadd", Vadd(v, w), []float64{5, 7, 9}},
		{"VaddS", VaddS(1.0, v), []float64{2, 3, 4}},
		{"Vmul", Vmul(v, w), []float64{4, 10, 18}},
		{"VmulS", VmulS(2.0, v), []float64{2, 4, 6}},
		{"Vmap", Vmap(math.Sqrt, []float64{4, 9}), []float64{2, 3}},
		{"ToRealV", ToRealV([]int64{1, -2}), []float64{1, -2}},
		{"ToRealM", ToRealM([][]int64{{1}, {2}}), [][]float64{{1}, {2}}},
		{"ConstV", ConstV(int64(7), 3), []int64{7, 7, 7}},
		{"ConstM", ConstM(0.5, 2, 1), [][]float64{{0.5}, {0.5}}},
		{"ConstV empty", ConstV(1.0, 0), []float64{}},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestLengthErrors(t *testing.T) {
	for name, f := range map[string]func(){
		"Plus":          func() { Vadd([]int64{1}, []int64{1, 2}) },
		"Times":         func() { Vmul([]int64{1}, []int64{1, 2}) },
		"Dot":           func() { Dot([]int64{1}, []int64{1, 2}) },
		"ConstantArray": func() { ConstV(1.0, -1) },
	} {
		if msg := panicMessage(f); !strings.Contains(msg, name) {
			t.Errorf("%s: panic %q", name, msg)
		}
	}
}

// a copy does not change when the original does
func TestClone(t *testing.T) {
	v := []int64{1, 2}
	m := [][]int64{{1}, {2}}
	cv, cm := Clone(v), CloneM(m)
	v[0], m[0][0] = 9, 9
	if cv[0] != 1 || cm[0][0] != 1 {
		t.Errorf("copies changed: %v %v", cv, cm)
	}
}

func TestParallelFor(t *testing.T) {
	for _, n := range []int64{0, 1, 7, 1000} {
		r := make([]int64, n)
		var calls atomic.Int64
		ParallelFor(n, func(k int64) { r[k] = k * k; calls.Add(1) })
		if calls.Load() != n {
			t.Fatalf("n = %d: %d calls", n, calls.Load())
		}
		for k := range r {
			if r[k] != int64(k*k) {
				t.Fatalf("n = %d: r[%d] = %d", n, k, r[k])
			}
		}
	}
	// a panic in f comes back in the caller
	msg := panicMessage(func() {
		ParallelFor(100, func(k int64) {
			if k == 37 {
				panic("element 37")
			}
		})
	})
	if msg != "element 37" {
		t.Errorf("panic %q, want element 37", msg)
	}
}

// compiled is a function as GoCompile generates it, with a long loop that
// stops when ctx is cancelled.
func compiled(ctx context.Context, n int64) (result float64, err error) {
	defer Recover(&err)
	stop := NewStop(ctx)
	var s float64
	for k := int64(1); k <= n; k++ {
		stop.Check()
		s += math.Sin(float64(k))
	}
	return s, nil
}

func TestStop(t *testing.T) {
	// not cancelled: the loop runs to the end
	if _, err := compiled(context.Background(), 1000); err != nil {
		t.Fatal(err)
	}
	// cancelled: the loop of 10^12 iterations ends soon
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	r, err := compiled(ctx, 1e12)
	if !errors.Is(err, ErrInterrupted) || r != 0 {
		t.Fatalf("got %v, %v; want 0, ErrInterrupted", r, err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("stopped after %v", d)
	}
}

// in ParallelFor too, with the Stop shared by the goroutines
func TestStopParallel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := func() (err error) {
		defer Recover(&err)
		stop := NewStop(ctx)
		ParallelFor(1e12, func(k int64) {
			stop.Check()
			if k == 1000 {
				cancel()
			}
		})
		return nil
	}
	if err := f(); !errors.Is(err, ErrInterrupted) {
		t.Fatalf("got %v, want ErrInterrupted", err)
	}
}

// other panics are not errors: they go on, for GoLink to turn into a Failure
func TestRecoverOtherPanics(t *testing.T) {
	msg := panicMessage(func() {
		var err error
		func() {
			defer Recover(&err)
			Ix(5, 3)
		}()
	})
	if !strings.Contains(msg, "does not exist") {
		t.Errorf("panic %q", msg)
	}
}
