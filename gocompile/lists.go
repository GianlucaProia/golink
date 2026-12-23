package gocompile

import (
	"fmt"
	"math"
	"slices"
)

// nonEmpty panics if a list that what needs is empty, as the Wolfram
// Language gives a message there.
func nonEmpty(what string, n int) {
	if n == 0 {
		panic(what + " of an empty list")
	}
}

// MaxV is Max of a vector.
func MaxV[T Number](a []T) T {
	nonEmpty("Max", len(a))
	return slices.Max(a)
}

// MinV is Min of a vector.
func MinV[T Number](a []T) T {
	nonEmpty("Min", len(a))
	return slices.Min(a)
}

// Mean is Mean of a vector, a real also for integers.
func Mean[T Number](a []T) float64 {
	nonEmpty("Mean", len(a))
	return float64(Sum(a)) / float64(len(a))
}

// Variance is Variance of a vector, with n - 1 in the denominator as in the
// Wolfram Language. It needs two elements or more.
func Variance[T Number](a []T) float64 {
	if len(a) < 2 {
		panic(fmt.Sprintf("Variance of a list of length %d: it needs two elements or more", len(a)))
	}
	m := Mean(a)
	s := 0.0
	for _, x := range a {
		d := float64(x) - m
		s += d * d
	}
	return s / float64(len(a)-1)
}

// StandardDeviation is the square root of Variance.
func StandardDeviation[T Number](a []T) float64 {
	return math.Sqrt(Variance(a))
}

// Norm is the Euclidean norm of a vector.
func Norm[T Number](a []T) float64 {
	s := 0.0
	for _, x := range a {
		s += float64(x) * float64(x)
	}
	return math.Sqrt(s)
}

// RangeInt is Range[a, b, d] of integers: a, a + d, ... up to b.
func RangeInt(a, b, d int64) []int64 {
	if d == 0 {
		panic("Range with step 0")
	}
	n := QuotInt(b-a, d) + 1
	if n < 0 {
		n = 0
	}
	r := make([]int64, n)
	for k := range r {
		r[k] = a + int64(k)*d
	}
	return r
}

// RangeReal is Range[a, b, d] of reals. Every element is a + k d, not a sum
// of steps, and a tiny tolerance keeps b when (b - a)/d is an integer up to
// rounding (Range[0, 1, 0.1] has 11 elements).
func RangeReal(a, b, d float64) []float64 {
	if d == 0 {
		panic("Range with step 0")
	}
	q := (b - a) / d
	if math.IsNaN(q) || math.IsInf(q, 0) || q > 1e9 {
		panic(fmt.Sprintf("Range[%g, %g, %g]: too many elements", a, b, d))
	}
	n := int64(math.Floor(q+1e-10)) + 1
	if n < 0 {
		n = 0
	}
	r := make([]float64, n)
	for k := range r {
		r[k] = a + float64(k)*d
	}
	return r
}

// Accumulate gives the running sums of a vector.
func Accumulate[T Number](a []T) []T {
	r := make([]T, len(a))
	var s T
	for i, x := range a {
		s += x
		r[i] = s
	}
	return r
}

// Differences gives a[i+1] - a[i]: one element less, nothing for an empty list.
func Differences[T Number](a []T) []T {
	if len(a) < 2 {
		return []T{}
	}
	r := make([]T, len(a)-1)
	for i := range r {
		r[i] = a[i+1] - a[i]
	}
	return r
}

// Reverse gives a new vector with the elements in reverse order.
func Reverse[T Number](a []T) []T {
	r := slices.Clone(a)
	slices.Reverse(r)
	return r
}

// Sort gives a new vector sorted in increasing order.
func Sort[T Number](a []T) []T {
	r := slices.Clone(a)
	slices.Sort(r)
	return r
}

// SumM is Total of a matrix: the sums of its columns, as in the Wolfram
// Language (Total adds the rows).
func SumM[T Number](m [][]T) []T {
	if len(m) == 0 {
		return []T{}
	}
	r := make([]T, len(m[0]))
	for _, row := range m {
		sameLength("Total", len(r), len(row))
		for j, x := range row {
			r[j] += x
		}
	}
	return r
}
