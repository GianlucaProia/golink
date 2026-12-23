// Package gocompile holds the helpers of the programs that GoCompile
// generates from Wolfram Language functions: operations that Go does not have
// (arithmetic on lists, Dot, ConstantArray) or does differently (Part with
// 1-based and negative indices, Mod and Quotient of negative numbers, copies
// of lists), with the semantics of the Wolfram Language, and the parallel loop
// of ParallelTable.
//
// The generated programs import it as gc. It is not meant to be used by hand:
// its functions follow what GoCompile needs and can change between versions.
package gocompile

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// Number is the element type of the vectors and matrices of GoCompile.
type Number interface{ int64 | float64 }

// Ix gives the Go index of part i of a list of length n: 1-based, negative
// from the end, as Part in the Wolfram Language. A part that does not exist
// panics, and GoLink turns the panic into a Failure.
func Ix(i int64, n int) int {
	switch {
	case i > 0 && i <= int64(n):
		return int(i - 1)
	case i < 0 && -i <= int64(n):
		return n + int(i)
	}
	panic(fmt.Sprintf("part %d of a list of length %d does not exist", i, n))
}

// sameLength panics if two lists that op combines have different lengths.
func sameLength(op string, la, lb int) {
	if la != lb {
		panic(fmt.Sprintf("%s of lists of lengths %d and %d", op, la, lb))
	}
}

// Sum is Total of a vector.
func Sum[T Number](a []T) T {
	var s T
	for _, x := range a {
		s += x
	}
	return s
}

// Dot is the dot product of two vectors of the same length.
func Dot[T Number](a, b []T) T {
	sameLength("Dot", len(a), len(b))
	var s T
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// MulMV is Dot of a matrix and a vector.
func MulMV[T Number](m [][]T, v []T) []T {
	r := make([]T, len(m))
	for i := range m {
		r[i] = Dot(m[i], v)
	}
	return r
}

// MulVM is Dot of a vector and a matrix.
func MulVM[T Number](v []T, m [][]T) []T {
	sameLength("Dot", len(v), len(m))
	cols := 0
	if len(m) > 0 {
		cols = len(m[0])
	}
	r := make([]T, cols)
	for i := range m {
		sameLength("Dot", cols, len(m[i]))
		for j := range m[i] {
			r[j] += v[i] * m[i][j]
		}
	}
	return r
}

// MulMM is Dot of two matrices.
func MulMM[T Number](a, b [][]T) [][]T {
	r := make([][]T, len(a))
	for i := range a {
		r[i] = MulVM(a[i], b)
	}
	return r
}

// Vadd adds two vectors of the same length elementwise.
func Vadd[T Number](a, b []T) []T {
	sameLength("Plus", len(a), len(b))
	r := make([]T, len(a))
	for i := range a {
		r[i] = a[i] + b[i]
	}
	return r
}

// VaddS adds the number s to every element of a.
func VaddS[T Number](s T, a []T) []T {
	r := make([]T, len(a))
	for i := range a {
		r[i] = s + a[i]
	}
	return r
}

// Vmul multiplies two vectors of the same length elementwise.
func Vmul[T Number](a, b []T) []T {
	sameLength("Times", len(a), len(b))
	r := make([]T, len(a))
	for i := range a {
		r[i] = a[i] * b[i]
	}
	return r
}

// VmulS multiplies every element of a by the number s.
func VmulS[T Number](s T, a []T) []T {
	r := make([]T, len(a))
	for i := range a {
		r[i] = s * a[i]
	}
	return r
}

// Vmap applies f to every element of a, as a listable function.
func Vmap(f func(float64) float64, a []float64) []float64 {
	r := make([]float64, len(a))
	for i, x := range a {
		r[i] = f(x)
	}
	return r
}

// ToRealV converts a vector of integers into reals.
func ToRealV(a []int64) []float64 {
	r := make([]float64, len(a))
	for i, x := range a {
		r[i] = float64(x)
	}
	return r
}

// ToRealM converts a matrix of integers into reals.
func ToRealM(a [][]int64) [][]float64 {
	r := make([][]float64, len(a))
	for i := range a {
		r[i] = ToRealV(a[i])
	}
	return r
}

// Clone copies a vector: an assigned list is a copy, as in the Wolfram
// Language.
func Clone[T Number](a []T) []T {
	return append(make([]T, 0, len(a)), a...)
}

// CloneM copies a matrix.
func CloneM[T Number](a [][]T) [][]T {
	r := make([][]T, len(a))
	for i := range a {
		r[i] = Clone(a[i])
	}
	return r
}

// ConstV is ConstantArray[c, n].
func ConstV[T Number](c T, n int64) []T {
	if n < 0 {
		panic(fmt.Sprintf("ConstantArray of length %d", n))
	}
	r := make([]T, n)
	for i := range r {
		r[i] = c
	}
	return r
}

// ConstM is ConstantArray[c, {n, m}].
func ConstM[T Number](c T, n, m int64) [][]T {
	if n < 0 {
		panic(fmt.Sprintf("ConstantArray of length %d", n))
	}
	r := make([][]T, n)
	for i := range r {
		r[i] = ConstV(c, m)
	}
	return r
}

// ParallelFor calls f(0), ..., f(n-1) on one goroutine per core, for
// ParallelTable. A panic in f stops the loop and is raised again in the
// caller, where GoLink turns it into a Failure.
func ParallelFor(n int64, f func(int64)) {
	workers := int64(runtime.NumCPU())
	if workers > n {
		workers = n
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failure any
	for w := int64(0); w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					if failure == nil {
						failure = r
					}
					mu.Unlock()
					next.Store(n)
				}
			}()
			for {
				k := next.Add(1) - 1
				if k >= n {
					return
				}
				f(k)
			}
		}()
	}
	wg.Wait()
	if failure != nil {
		panic(failure)
	}
}

// AbsInt is Abs of an integer.
func AbsInt(a int64) int64 {
	if a < 0 {
		return -a
	}
	return a
}

// ModInt is Mod of integers: the result has the sign of the divisor.
func ModInt(a, b int64) int64 {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

// ModReal is Mod of reals: the result has the sign of the divisor.
func ModReal(a, b float64) float64 {
	return a - b*math.Floor(a/b)
}

// QuotInt is Quotient of integers: it rounds towards minus infinity.
func QuotInt(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// Ipow is b^e for an integer exponent e >= 0.
func Ipow(b, e int64) int64 {
	r := int64(1)
	for ; e > 0; e-- {
		r *= b
	}
	return r
}

// Boole is 1 for True and 0 for False.
func Boole(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Stop tells the loops of a compiled function that its call was cancelled:
// by Abort Evaluation, TimeConstrained or TimeConstraint in the Wolfram
// Language. Every loop calls Check at each iteration, which
// costs one atomic load; goroutines of ParallelFor share the same Stop.
type Stop struct {
	cancelled atomic.Bool
}

// NewStop watches ctx: once it is cancelled, Check panics. GoLink cancels the
// context of a call when the call ends, so the goroutine that watches it always
// ends too.
func NewStop(ctx context.Context) *Stop {
	s := &Stop{}
	go func() {
		<-ctx.Done()
		s.cancelled.Store(true)
	}()
	return s
}

// interrupted is the value of the panic of Check, turned into ErrInterrupted
// by Recover.
type interrupted struct{}

// ErrInterrupted is the error of a compiled function whose call was cancelled.
var ErrInterrupted = errors.New("interrupted: the call was cancelled (Abort or time limit)")

// Check leaves the compiled function, through a panic that Recover turns into
// ErrInterrupted, if the call was cancelled.
func (s *Stop) Check() {
	if s.cancelled.Load() {
		panic(interrupted{})
	}
}

// Recover, deferred by a compiled function with loops, turns the panic of Check
// into ErrInterrupted. Any other panic goes on, and GoLink turns it into a
// Failure as usual.
func Recover(err *error) {
	if r := recover(); r != nil {
		if _, ok := r.(interrupted); ok {
			*err = ErrInterrupted
			return
		}
		panic(r)
	}
}
