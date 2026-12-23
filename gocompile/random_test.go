package gocompile

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestSeed(t *testing.T) {
	g := NewRand()
	g.Seed(42)
	a := g.RealV(0, 1, 5)
	g.Seed(42)
	b := g.RealV(0, 1, 5)
	g.Seed(43)
	c := g.RealV(0, 1, 5)
	if !reflect.DeepEqual(a, b) || reflect.DeepEqual(a, c) {
		t.Errorf("seed 42: %v and %v; seed 43: %v", a, b, c)
	}
	if reflect.DeepEqual(NewRand().RealV(0, 1, 5), NewRand().RealV(0, 1, 5)) {
		t.Error("two generators without a seed gave the same numbers")
	}
}

func TestRanges(t *testing.T) {
	g := NewRand()
	for _, x := range g.RealV(2, 3, 10000) {
		if x < 2 || x > 3 {
			t.Fatalf("RandomReal[{2, 3}] gave %g", x)
		}
	}
	seen := map[int64]int{}
	for _, k := range g.IntegerV(-1, 4, 60000) {
		seen[k]++
	}
	if len(seen) != 6 {
		t.Fatalf("RandomInteger[{-1, 4}]: values %v", seen)
	}
	for k, c := range seen {
		if k < -1 || k > 4 || c < 9000 || c > 11000 {
			t.Errorf("RandomInteger[{-1, 4}]: %d came %d times in 60000", k, c)
		}
	}
	if g.Integer(7, 7) != 7 {
		t.Error("RandomInteger[{7, 7}]")
	}
}

func TestNormal(t *testing.T) {
	xs := NewRand().NormalV(10, 2, 200000)
	mean, sq := 0.0, 0.0
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	for _, x := range xs {
		sq += (x - mean) * (x - mean)
	}
	sd := math.Sqrt(sq / float64(len(xs)-1))
	if math.Abs(mean-10) > 0.05 || math.Abs(sd-2) > 0.05 {
		t.Errorf("NormalDistribution[10, 2]: mean %g, standard deviation %g", mean, sd)
	}
}

func TestShapes(t *testing.T) {
	g := NewRand()
	if m := g.RealM(0, 1, 3, 4); len(m) != 3 || len(m[0]) != 4 {
		t.Error("RealM")
	}
	if m := g.IntegerM(0, 9, 2, 5); len(m) != 2 || len(m[1]) != 5 {
		t.Error("IntegerM")
	}
	if m := g.NormalM(0, 1, 4, 1); len(m) != 4 || len(m[3]) != 1 {
		t.Error("NormalM")
	}
	if len(g.RealV(0, 1, 0)) != 0 {
		t.Error("RealV of length 0")
	}
}

func TestRandomErrors(t *testing.T) {
	g := NewRand()
	for want, f := range map[string]func(){
		"RandomInteger[{5, 1}]": func() { g.Integer(5, 1) },
		"NormalDistribution":    func() { g.Normal(0, -1) },
		"RandomReal of length":  func() { g.RealV(0, 1, -2) },
	} {
		if msg := panicMessage(f); !strings.Contains(msg, want) {
			t.Errorf("%s: panic %q", want, msg)
		}
	}
}

// ParallelTable after SeedRandom: the same numbers whatever the order of the
// goroutines, different numbers for every element and for every ParallelTable
func TestFork(t *testing.T) {
	run := func(seed int64) ([]float64, []float64) {
		g := NewRand()
		g.Seed(seed)
		tables := make([][]float64, 2)
		for i := range tables {
			f := g.Fork()
			tables[i] = make([]float64, 1000)
			ParallelFor(1000, func(k int64) {
				tables[i][k] = f.Element(k).Real(0, 1)
			})
		}
		return tables[0], tables[1]
	}
	a1, a2 := run(7)
	b1, b2 := run(7)
	if !reflect.DeepEqual(a1, b1) || !reflect.DeepEqual(a2, b2) {
		t.Error("the same seed gave different ParallelTable")
	}
	if reflect.DeepEqual(a1, a2) {
		t.Error("two ParallelTable in a row gave the same numbers")
	}
	seen := map[float64]bool{}
	for _, x := range a1 {
		seen[x] = true
	}
	if len(seen) != 1000 {
		t.Errorf("%d different values in 1000 elements", len(seen))
	}
}
