package gocompile

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestLists2(t *testing.T) {
	v := []float64{3, -1, 4, 1, 5}
	iv := []int64{3, -1, 4, 1, 5}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-12 }
	checks := []struct {
		name      string
		got, want any
	}{
		{"MaxV", MaxV(v), 5.0},
		{"MinV int", MinV(iv), int64(-1)},
		{"Accumulate", Accumulate(iv), []int64{3, 2, 6, 7, 12}},
		{"Differences", Differences(iv), []int64{-4, 5, -3, 4}},
		{"Differences of one", Differences([]int64{7}), []int64{}},
		{"Reverse", Reverse(iv), []int64{5, 1, 4, -1, 3}},
		{"Sort", Sort(v), []float64{-1, 1, 3, 4, 5}},
		{"RangeInt", RangeInt(1, 5, 1), []int64{1, 2, 3, 4, 5}},
		{"RangeInt step 2", RangeInt(1, 6, 2), []int64{1, 3, 5}},
		{"RangeInt down", RangeInt(5, 1, -2), []int64{5, 3, 1}},
		{"RangeInt empty", RangeInt(5, 1, 1), []int64{}},
		{"RangeReal", len(RangeReal(0, 1, 0.1)), 11},
		{"RangeReal 0.3", RangeReal(0, 1, 0.3), []float64{0, 0.3, 0.6, 0.8999999999999999}},
		{"SumM", SumM([][]int64{{1, 2}, {3, 4}, {5, 6}}), []int64{9, 12}},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if !near(Mean(iv), 2.4) || !near(Norm([]int64{3, 4}), 5) ||
		!near(Variance([]float64{1, 2, 3, 4}), 5.0/3) || !near(StandardDeviation([]float64{2, 4}), math.Sqrt2) {
		t.Errorf("Mean %g, Norm %g, Variance %g, StandardDeviation %g",
			Mean(iv), Norm([]int64{3, 4}), Variance([]float64{1, 2, 3, 4}), StandardDeviation([]float64{2, 4}))
	}
	// the copies do not change the original
	if iv[0] != 3 || v[0] != 3 {
		t.Error("Reverse or Sort changed the vector")
	}
}

func TestListErrors(t *testing.T) {
	for want, f := range map[string]func(){
		"Max of an empty list":  func() { MaxV([]int64{}) },
		"Mean of an empty list": func() { Mean([]float64{}) },
		"Variance of a list":    func() { Variance([]float64{1}) },
		"Range with step 0":     func() { RangeInt(1, 2, 0) },
		"too many elements":     func() { RangeReal(0, 1, 1e-12) },
		"Total":                 func() { SumM([][]int64{{1, 2}, {3}}) },
	} {
		if msg := panicMessage(f); !strings.Contains(msg, want) {
			t.Errorf("%s: panic %q", want, msg)
		}
	}
}
