package main

import (
	"context"
	"testing"
	"time"
)

func TestMandelbrot(t *testing.T) {
	img, err := Mandelbrot(context.Background(), -2, 1, -1, 1, 31, 21, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(img) != 21 || len(img[0]) != 31 {
		t.Fatalf("size %d×%d", len(img), len(img[0]))
	}
	// pixel (20, 10) is c = 0: inside the set; pixel (0, 0) is c = -2+i: outside
	if img[10][20] != 0 || img[0][0] <= 0 {
		t.Errorf("inside %v, outside %v", img[10][20], img[0][0])
	}
}

func TestMandelbrotCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Mandelbrot(ctx, -2, 1, -1, 1, 4000, 4000, 100000)
	if err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("err %v after %v", err, time.Since(start))
	}
}

func BenchmarkMandelbrot(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Mandelbrot(context.Background(), -2.2, 0.8, -1.2, 1.2, 1000, 800, 1000)
	}
}
