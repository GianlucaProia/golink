package gocompile

import (
	"context"
	"testing"
)

// The cost of Check in a tight loop, one iteration of the Mandelbrot set:
// go test -run=xxx -bench=Loop ./gocompile

func escape(cr, ci float64, maxIter int64) int64 {
	zr, zi, k := 0.0, 0.0, int64(0)
	for k < maxIter && zr*zr+zi*zi <= 4 {
		zr, zi = zr*zr-zi*zi+cr, 2*zr*zi+ci
		k++
	}
	return k
}

func escapeChecked(stop *Stop, cr, ci float64, maxIter int64) int64 {
	zr, zi, k := 0.0, 0.0, int64(0)
	for k < maxIter && zr*zr+zi*zi <= 4 {
		stop.Check()
		zr, zi = zr*zr-zi*zi+cr, 2*zr*zi+ci
		k++
	}
	return k
}

func BenchmarkLoopWithoutCheck(b *testing.B) {
	for b.Loop() {
		escape(-0.1, 0.1, 1000)
	}
}

func BenchmarkLoopWithCheck(b *testing.B) {
	stop := NewStop(context.Background())
	for b.Loop() {
		escapeChecked(stop, -0.1, 0.1, 1000)
	}
}
