package gocompile

import (
	"fmt"
	"math"
)

// sameShape panics if two matrices that op combines have different shapes.
func sameShape[T Number](op string, a, b [][]T) {
	if len(a) != len(b) {
		panic(fmt.Sprintf("%s of matrices with %d and %d rows", op, len(a), len(b)))
	}
	for i := range a {
		sameLength(op, len(a[i]), len(b[i]))
	}
}

// mapM applies f to every row of a.
func mapM[T, U Number](a [][]T, f func([]T) []U) [][]U {
	r := make([][]U, len(a))
	for i, row := range a {
		r[i] = f(row)
	}
	return r
}

// Madd adds two matrices of the same shape elementwise.
func Madd[T Number](a, b [][]T) [][]T {
	sameShape("Plus", a, b)
	r := make([][]T, len(a))
	for i := range a {
		r[i] = Vadd(a[i], b[i])
	}
	return r
}

// MaddS adds the number s to every element of a.
func MaddS[T Number](s T, a [][]T) [][]T {
	return mapM(a, func(row []T) []T { return VaddS(s, row) })
}

// Mmul multiplies two matrices of the same shape elementwise (not Dot).
func Mmul[T Number](a, b [][]T) [][]T {
	sameShape("Times", a, b)
	r := make([][]T, len(a))
	for i := range a {
		r[i] = Vmul(a[i], b[i])
	}
	return r
}

// MmulS multiplies every element of a by the number s.
func MmulS[T Number](s T, a [][]T) [][]T {
	return mapM(a, func(row []T) []T { return VmulS(s, row) })
}

// Mmap applies f to every element of a matrix, as a listable function.
func Mmap[T Number](f func(T) T, a [][]T) [][]T {
	return mapM(a, func(row []T) []T { return Vmap(f, row) })
}

// Vrecip gives 1/x for every element: a / b is a times Vrecip(b).
func Vrecip(a []float64) []float64 {
	return Vmap(func(x float64) float64 { return 1 / x }, a)
}

// Mrecip gives 1/x for every element of a matrix.
func Mrecip(a [][]float64) [][]float64 {
	return mapM(a, Vrecip)
}

// VipowS is v^k for a vector of integers and an integer k >= 0.
func VipowS(a []int64, k int64) []int64 {
	return Vmap(func(x int64) int64 { return Ipow(x, k) }, a)
}

// MipowS is m^k for a matrix of integers and an integer k >= 0.
func MipowS(a [][]int64, k int64) [][]int64 {
	return mapM(a, func(row []int64) []int64 { return VipowS(row, k) })
}

// VpowS is v^e for every element.
func VpowS(a []float64, e float64) []float64 {
	return Vmap(func(x float64) float64 { return math.Pow(x, e) }, a)
}

// MpowS is m^e for every element.
func MpowS(a [][]float64, e float64) [][]float64 {
	return mapM(a, func(row []float64) []float64 { return VpowS(row, e) })
}

// SpowV is s^v: the number s to the power of every element.
func SpowV(s float64, a []float64) []float64 {
	return Vmap(func(x float64) float64 { return math.Pow(s, x) }, a)
}

// SpowM is s^m for every element of a matrix.
func SpowM(s float64, a [][]float64) [][]float64 {
	return mapM(a, func(row []float64) []float64 { return SpowV(s, row) })
}

// Vpow is a^b elementwise, for two vectors of the same length.
func Vpow(a, b []float64) []float64 {
	sameLength("Power", len(a), len(b))
	r := make([]float64, len(a))
	for i := range a {
		r[i] = math.Pow(a[i], b[i])
	}
	return r
}

// Mpow is a^b elementwise, for two matrices of the same shape.
func Mpow(a, b [][]float64) [][]float64 {
	sameShape("Power", a, b)
	r := make([][]float64, len(a))
	for i := range a {
		r[i] = Vpow(a[i], b[i])
	}
	return r
}

// Transpose exchanges rows and columns. The rows must have the same length.
func Transpose[T Number](a [][]T) [][]T {
	if len(a) == 0 {
		return [][]T{}
	}
	cols := len(a[0])
	r := make([][]T, cols)
	for j := range r {
		r[j] = make([]T, len(a))
	}
	for i, row := range a {
		sameLength("Transpose", cols, len(row))
		for j, x := range row {
			r[j][i] = x
		}
	}
	return r
}

// DimsV is Dimensions of a vector.
func DimsV[T Number](a []T) []int64 {
	return []int64{int64(len(a))}
}

// DimsM is Dimensions of a matrix: {rows, columns}, {0} with no rows as in
// the Wolfram Language.
func DimsM[T Number](a [][]T) []int64 {
	if len(a) == 0 {
		return []int64{0}
	}
	return []int64{int64(len(a)), int64(len(a[0]))}
}

// Identity is IdentityMatrix[n], of integers as in the Wolfram Language.
func Identity(n int64) [][]int64 {
	length("IdentityMatrix", n)
	r := make([][]int64, n)
	for i := range r {
		r[i] = make([]int64, n)
		r[i][i] = 1
	}
	return r
}
