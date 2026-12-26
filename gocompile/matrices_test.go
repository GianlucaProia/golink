package gocompile

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestMatrices(t *testing.T) {
	a := [][]int64{{1, 2, 3}, {4, 5, 6}}
	b := [][]int64{{6, 5, 4}, {3, 2, 1}}
	checks := []struct {
		name      string
		got, want any
	}{
		{"Madd", Madd(a, b), [][]int64{{7, 7, 7}, {7, 7, 7}}},
		{"MaddS", MaddS(int64(-1), a), [][]int64{{0, 1, 2}, {3, 4, 5}}},
		{"Mmul", Mmul(a, b), [][]int64{{6, 10, 12}, {12, 10, 6}}},
		{"MmulS", MmulS(int64(2), a), [][]int64{{2, 4, 6}, {8, 10, 12}}},
		{"Mmap", Mmap(AbsInt, [][]int64{{-1, 2}}), [][]int64{{1, 2}}},
		{"Vmap of integers", Vmap(AbsInt, []int64{-3, 3}), []int64{3, 3}},
		{"Vrecip", Vrecip([]float64{2, 4}), []float64{0.5, 0.25}},
		{"Mrecip", Mrecip([][]float64{{2}, {0.5}}), [][]float64{{0.5}, {2}}},
		{"VipowS", VipowS([]int64{-2, 3}, 3), []int64{-8, 27}},
		{"MipowS", MipowS([][]int64{{2}}, 0), [][]int64{{1}}},
		{"VpowS", VpowS([]float64{4, 9}, 0.5), []float64{2, 3}},
		{"SpowV", SpowV(2, []float64{0, 3}), []float64{1, 8}},
		{"SpowM", SpowM(10, [][]float64{{2}}), [][]float64{{100}}},
		{"Vpow", Vpow([]float64{2, 3}, []float64{3, 2}), []float64{8, 9}},
		{"Mpow", Mpow([][]float64{{2}}, [][]float64{{-1}}), [][]float64{{0.5}}},
		{"MpowS", MpowS([][]float64{{4}}, 1.5), [][]float64{{8}}},
		{"Transpose", Transpose(a), [][]int64{{1, 4}, {2, 5}, {3, 6}}},
		{"Transpose empty", Transpose([][]float64{}), [][]float64{}},
		{"DimsV", DimsV([]float64{1, 2}), []int64{2}},
		{"DimsM", DimsM(a), []int64{2, 3}},
		{"DimsM empty", DimsM([][]int64{}), []int64{0}},
		{"Identity", Identity(3), [][]int64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if r := Vrecip([]float64{0}); !math.IsInf(r[0], 1) {
		t.Errorf("1/0 = %v, want +Inf as in Go", r[0])
	}
	if a[0][0] != 1 {
		t.Error("an operation changed its argument")
	}
}

func TestMatrixErrors(t *testing.T) {
	for want, f := range map[string]func(){
		"Plus of matrices with 2 and 1 rows": func() { Madd([][]int64{{1}, {2}}, [][]int64{{1}}) },
		"Times of lists of lengths 2 and 1":  func() { Mmul([][]int64{{1, 2}}, [][]int64{{1}}) },
		"Power of lists":                     func() { Vpow([]float64{1}, []float64{1, 2}) },
		"Transpose of lists":                 func() { Transpose([][]int64{{1, 2}, {3}}) },
		"IdentityMatrix of length -1":        func() { Identity(-1) },
	} {
		if msg := panicMessage(f); !strings.Contains(msg, want) {
			t.Errorf("%s: panic %q", want, msg)
		}
	}
}
