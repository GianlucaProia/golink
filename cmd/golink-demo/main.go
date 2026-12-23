// golink-demo exposes a few example functions to the Wolfram Language.
// It is shipped with the GoLink paclet (GoLinkDemoExecutable[]) and used by
// the tests and the Getting Started notebook.
package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/GianlucaProia/golink"
	"github.com/GianlucaProia/golink/wxf"
)

// Add adds two numbers.
func Add(a, b float64) float64 { return a + b }

// Greet returns a greeting.
func Greet(name string) string { return "Hello " + name + ", greetings from Go!" }

// Summary is returned as an Association.
type Summary struct {
	N    int
	Mean float64
	Min  float64
	Max  float64
}

// Stats summarizes a list of numbers; an empty list is an error.
func Stats(xs []float64) (Summary, error) {
	if len(xs) == 0 {
		return Summary{}, errors.New("empty list")
	}
	s := Summary{N: len(xs), Min: math.Inf(1), Max: math.Inf(-1)}
	sum := 0.0
	for _, x := range xs {
		sum += x
		s.Min = math.Min(s.Min, x)
		s.Max = math.Max(s.Max, x)
	}
	s.Mean = sum / float64(len(xs))
	return s, nil
}

// Matrix returns an n×n matrix with entries i + j/10 (a packed rank-2 array).
func Matrix(n int) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
		for j := range m[i] {
			m[i][j] = float64(i+1) + float64(j+1)/10
		}
	}
	return m
}

// SafeDivide fails on division by zero.
func SafeDivide(a, b float64) (float64, error) {
	if b == 0 {
		return 0, errors.New("division by zero")
	}
	return a / b, nil
}

// Crash ends the program: a goroutine of its own panics just after the call
// returns, as a bug outside the exported functions would. GoLink cannot turn
// that panic into a Failure; GoLinkStop reports it, with the standard error.
func Crash() {
	go func() {
		time.Sleep(100 * time.Millisecond)
		panic("demo crash outside the call")
	}()
}

// Panic panics: GoLink turns it into a Failure and the program keeps running.
func Panic() string {
	var m map[string]int
	//lint:ignore SA5000 a real runtime panic is the point of this demo function
	m["boom"] = 1 // assignment to nil map
	return "never"
}

// Mirror returns its argument unchanged: a round trip of any expression.
func Mirror(x wxf.Expr) wxf.Expr { return x }

// TallyWords counts words (case-insensitive); it takes any number of strings.
func TallyWords(words ...string) map[string]int {
	out := map[string]int{}
	for _, w := range words {
		out[strings.ToLower(w)]++
	}
	return out
}

// SleepFor waits and cannot be interrupted: if the call is aborted, the
// Wolfram Language returns at once and the late result is discarded.
func SleepFor(seconds float64) string {
	time.Sleep(time.Duration(seconds * float64(time.Second)))
	return "awake"
}

// BusyWork simulates a long computation that stops when the call is aborted
// (Abort Evaluation, TimeConstrained, TimeConstraint): it receives a context.
func BusyWork(ctx context.Context, seconds float64) (string, error) {
	end := time.Now().Add(time.Duration(seconds * float64(time.Second)))
	steps := 0
	for time.Now().Before(end) {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("interrupted after %d steps", steps)
		case <-time.After(10 * time.Millisecond):
			steps++
		}
	}
	return fmt.Sprintf("completed in %d steps", steps), nil
}

// Sample is one reading of the simulated sensor.
type Sample struct {
	T           float64 `wxf:"t"`           // seconds since the start
	Temperature float64 `wxf:"Temperature"` // °C
	Pressure    float64 `wxf:"Pressure"`    // bar
}

// Sensor is a stream: it simulates a plant sensor read every period seconds
// until the Wolfram Language side stops it.
func Sensor(ctx context.Context, emit golink.Emitter, period float64) error {
	start := time.Now()
	tick := time.NewTicker(time.Duration(period * float64(time.Second)))
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-tick.C:
			t := now.Sub(start).Seconds()
			s := Sample{
				T:           math.Round(t*1000) / 1000,
				Temperature: 60 + 8*math.Sin(2*math.Pi*t/10) + rand.NormFloat64()*0.3,  // #nosec G404 -- simulated noise, not security
				Pressure:    2 + 0.2*math.Cos(2*math.Pi*t/7) + rand.NormFloat64()*0.02, // #nosec G404 -- simulated noise, not security
			}
			if err := emit(s); err != nil {
				return err
			}
		}
	}
}

// Countdown is a finite stream: it emits n, n-1, ..., 1 and ends.
func Countdown(ctx context.Context, emit golink.Emitter, n int, period float64) error {
	for i := n; i >= 1; i-- {
		if err := emit(i); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(period * float64(time.Second))):
		}
	}
	return nil
}

// Mandelbrot computes the escape time of every point of a width×height grid
// over [xmin, xmax]×[ymin, ymax], in parallel on all the cores: the rows are
// handed out to one goroutine per core. The value of a point is a smooth
// iteration count, 0 inside the set. The call can be aborted.
func Mandelbrot(ctx context.Context, xmin, xmax, ymin, ymax float64, width, height, maxIter int) ([][]float64, error) {
	if width < 1 || height < 1 || maxIter < 1 {
		return nil, errors.New("width, height and maxIter must be positive")
	}
	img := make([][]float64, height)
	rows := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range rows {
				img[j] = mandelbrotRow(ymax-(ymax-ymin)*float64(j)/float64(max(height-1, 1)), xmin, xmax, width, maxIter)
			}
		}()
	}
	var err error
	for j := 0; j < height; j++ {
		if err = ctx.Err(); err != nil {
			break
		}
		rows <- j
	}
	close(rows)
	wg.Wait()
	return img, err
}

func mandelbrotRow(y, xmin, xmax float64, width, maxIter int) []float64 {
	row := make([]float64, width)
	for i := range row {
		cx := xmin + (xmax-xmin)*float64(i)/float64(max(width-1, 1))
		zx, zy := 0.0, 0.0
		n := 0
		for ; n < maxIter && zx*zx+zy*zy <= 256; n++ {
			zx, zy = zx*zx-zy*zy+cx, 2*zx*zy+y
		}
		if n < maxIter { // smooth count: no bands between the iterations
			row[i] = float64(n) + 1 - math.Log2(math.Log2(zx*zx+zy*zy)/2)
		}
	}
	return row
}

// AddHours adds hours (possibly fractional or negative) to date. The
// argument arrives as a time.Time from a DateObject, and the result goes back
// as a DateObject in the same time zone.
func AddHours(date time.Time, hours float64) time.Time {
	return date.Add(time.Duration(hours * float64(time.Hour)))
}

// Chatter writes n numbered lines on the standard output with fmt.Println,
// as debugging output would. GoLink collects them: they appear under the cell
// and in GoLinkLog. It returns n.
func Chatter(n int) int {
	for i := 1; i <= n; i++ {
		fmt.Println("line", i, "of", n)
	}
	return n
}

// LogDemo writes one record of every level with golink.Log, with some
// attributes, as a program reading a device might do.
func LogDemo() {
	dev := golink.Log.With("device", "PLC-1")
	dev.Debug("polling", "interval", 500*time.Millisecond)
	dev.Info("register read", "addr", 40001, "value", 217)
	dev.Warn("slow answer", "after", 1200*time.Millisecond)
	dev.Error("read failed", "addr", 40002, "err", errors.New("timeout"))
}

func main() {
	golink.Export("Add", Add,
		golink.Doc("Adds two numbers."),
		golink.Args("a", "b"))
	golink.Export("Greet", Greet,
		golink.Doc("Returns a greeting for name."),
		golink.Args("name"))
	golink.Export("Stats", Stats,
		golink.Doc("Count, mean, minimum and maximum of a list of numbers, as an Association. An empty list gives a Failure."),
		golink.Args("xs"))
	golink.Export("Matrix", Matrix,
		golink.Doc("An n\u00d7n matrix with entries i + j/10, returned as a packed array."),
		golink.Args("n"))
	golink.Export("SafeDivide", SafeDivide,
		golink.Doc("Divides a by b; division by zero gives a Failure."),
		golink.Args("a", "b"))
	golink.Export("Panic", Panic,
		golink.Doc("Panics on purpose: GoLink turns the panic into a Failure and the program keeps running."))
	golink.Export("Crash", Crash,
		golink.Doc("Ends the program on purpose, with a panic in a goroutine outside the call, which GoLink cannot recover: GoLinkStop then reports it with the standard error of the program."))
	golink.Export("Mirror", Mirror,
		golink.Doc("Returns any expression unchanged, after a round trip through Go."),
		golink.Args("expr"))
	golink.Export("TallyWords", TallyWords,
		golink.Doc("Counts the words given as arguments, ignoring case, and returns an Association."),
		golink.Args("words"))
	golink.Export("AddHours", AddHours,
		golink.Doc("Adds hours to a DateObject; the result is a DateObject in the same time zone. Dates arrive in Go as time.Time."),
		golink.Args("date", "hours"))
	golink.Export("SleepFor", SleepFor,
		golink.Doc("Waits the given number of seconds. It cannot be interrupted: an abort returns at once and Go finishes in the background."),
		golink.Args("seconds"))
	golink.Export("BusyWork", BusyWork,
		golink.Doc("Simulates a computation lasting the given number of seconds; Abort Evaluation and time limits really stop it in Go."),
		golink.Args("seconds"))
	golink.Export("Mandelbrot", Mandelbrot,
		golink.Doc("Smooth escape-time values of the Mandelbrot set on a width\u00d7height grid, computed in parallel by one goroutine per core. 0 inside the set. Can be aborted."),
		golink.Args("xmin", "xmax", "ymin", "ymax", "width", "height", "maxIter"))
	golink.Export("Chatter", Chatter,
		golink.Doc("Writes n numbered lines with fmt.Println, as debugging output would; they appear under the cell and in GoLinkLog. Returns n."),
		golink.Args("n"))
	golink.Export("LogDemo", LogDemo,
		golink.Doc("Writes one log record of every level (Debug, Info, Warn, Error) with golink.Log; see GoLinkLog and GoLinkLogLevel."))
	golink.Export("Sensor", Sensor,
		golink.Doc("Simulates a plant sensor read every period seconds: each value is <|\"t\", \"Temperature\", \"Pressure\"|>. Runs until GoStreamStop."),
		golink.Args("period"))
	golink.Export("Countdown", Countdown,
		golink.Doc("Emits n, n-1, ..., 1, one value every period seconds, then ends."),
		golink.Args("n", "period"))
	golink.Run()
}
