package gocompile

import (
	"fmt"
	"math/rand/v2"
)

// Rand is the random generator of a compiled function, for RandomReal,
// RandomInteger, RandomVariate and SeedRandom. It is a PCG generator of
// math/rand/v2: good for simulations and Monte Carlo methods, not for
// cryptography. The numbers are random as in the Wolfram Language, but not the
// same numbers: the generators are different.
type Rand struct {
	r *rand.Rand
}

// newPCG makes a generator from two seeds, mixed so that close seeds (k and
// k+1) give unrelated sequences.
func newPCG(a, b uint64) *rand.Rand {
	return rand.New(rand.NewPCG(splitmix(a), splitmix(b^0x9e3779b97f4a7c15))) // #nosec G404 -- simulations, not security
}

// splitmix is the finalizer of SplitMix64: it spreads the bits of x.
func splitmix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// NewRand gives a generator with a random seed: every call of the function
// gives different numbers, unless it calls SeedRandom.
func NewRand() *Rand {
	return &Rand{newPCG(rand.Uint64(), rand.Uint64())} // #nosec G404 -- simulations, not security
}

// Seed is SeedRandom[s]: the numbers that follow are the same for the same s.
func (g *Rand) Seed(s int64) {
	g.r = newPCG(uint64(s), 1) // #nosec G115 -- any bits of the seed will do
}

// Reseed is SeedRandom[]: a new random seed.
func (g *Rand) Reseed() {
	g.r = newPCG(rand.Uint64(), rand.Uint64()) // #nosec G404 -- simulations, not security
}

// Fork prepares the generators of the elements of a ParallelTable.
type Fork struct {
	a, b uint64
}

// Fork draws the seeds of a ParallelTable from g, before its goroutines
// start. Every element then has a generator of its own (Element), so the
// goroutines do not share one, and after SeedRandom the results are the same
// on any number of cores. Two ParallelTable in a row get different seeds.
func (g *Rand) Fork() Fork {
	return Fork{g.r.Uint64(), g.r.Uint64()}
}

// Element is the generator of element k of a ParallelTable.
func (f Fork) Element(k int64) *Rand {
	return &Rand{newPCG(f.a+uint64(k), f.b+uint64(k))} // #nosec G115 -- k >= 0, only its bits matter
}

// Real is RandomReal[{a, b}].
func (g *Rand) Real(a, b float64) float64 {
	return a + (b-a)*g.r.Float64()
}

// Integer is RandomInteger[{a, b}], a and b included.
func (g *Rand) Integer(a, b int64) int64 {
	n := b - a + 1
	if a > b || n <= 0 {
		panic(fmt.Sprintf("RandomInteger[{%d, %d}]: the range must go from the smaller to the larger, within int64", a, b))
	}
	return a + g.r.Int64N(n)
}

// Normal is RandomVariate[NormalDistribution[m, s]].
func (g *Rand) Normal(m, s float64) float64 {
	if !(s > 0) {
		panic(fmt.Sprintf("NormalDistribution[%g, %g]: the standard deviation must be positive", m, s))
	}
	return m + s*g.r.NormFloat64()
}

func length(what string, n int64) {
	if n < 0 {
		panic(fmt.Sprintf("%s of length %d", what, n))
	}
}

// RealV is RandomReal[{a, b}, n].
func (g *Rand) RealV(a, b float64, n int64) []float64 {
	length("RandomReal", n)
	r := make([]float64, n)
	for i := range r {
		r[i] = g.Real(a, b)
	}
	return r
}

// RealM is RandomReal[{a, b}, {n, m}].
func (g *Rand) RealM(a, b float64, n, m int64) [][]float64 {
	length("RandomReal", n)
	r := make([][]float64, n)
	for i := range r {
		r[i] = g.RealV(a, b, m)
	}
	return r
}

// IntegerV is RandomInteger[{a, b}, n].
func (g *Rand) IntegerV(a, b, n int64) []int64 {
	length("RandomInteger", n)
	r := make([]int64, n)
	for i := range r {
		r[i] = g.Integer(a, b)
	}
	return r
}

// IntegerM is RandomInteger[{a, b}, {n, m}].
func (g *Rand) IntegerM(a, b, n, m int64) [][]int64 {
	length("RandomInteger", n)
	r := make([][]int64, n)
	for i := range r {
		r[i] = g.IntegerV(a, b, m)
	}
	return r
}

// NormalV is RandomVariate[NormalDistribution[m, s], n].
func (g *Rand) NormalV(m, s float64, n int64) []float64 {
	length("RandomVariate", n)
	r := make([]float64, n)
	for i := range r {
		r[i] = g.Normal(m, s)
	}
	return r
}

// NormalM is RandomVariate[NormalDistribution[m, s], {n, k}].
func (g *Rand) NormalM(m, s float64, n, k int64) [][]float64 {
	length("RandomVariate", n)
	r := make([][]float64, n)
	for i := range r {
		r[i] = g.NormalV(m, s, k)
	}
	return r
}
