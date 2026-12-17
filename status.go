package golink

import (
	"errors"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// startTime is when the program started, for the uptime of GoLinkStatus.
var startTime = time.Now()

// funcStats are the counts and times of one exported function since the
// program started. A stream counts as one call, timed from start to end.
type funcStats struct {
	calls  int64
	errors int64 // returned an error
	panics int64
	total  time.Duration
	max    time.Duration
}

var (
	statsMu sync.Mutex
	stats   = map[string]*funcStats{}
)

// recordCall adds one finished call of the function name to its statistics.
func recordCall(name string, elapsed time.Duration, err error) {
	statsMu.Lock()
	defer statsMu.Unlock()
	st := stats[name]
	if st == nil {
		st = &funcStats{}
		stats[name] = st
	}
	st.calls++
	st.total += elapsed
	if elapsed > st.max {
		st.max = elapsed
	}
	var pe *panicError
	switch {
	case errors.As(err, &pe):
		st.panics++
	case err != nil:
		st.errors++
	}
}

// seconds is a duration as Quantity[s, "Seconds"], as in the log records.
func seconds(d time.Duration) wxf.Expr {
	return wxf.Apply("Quantity", wxf.Real(d.Seconds()), wxf.String("Seconds"))
}

// byteSize is a number of bytes as Quantity[n, "Bytes"].
func byteSize(n uint64) wxf.Expr {
	return wxf.Apply("Quantity", wxf.Integer(int64(n)), wxf.String("Bytes")) // #nosec G115 -- memory sizes fit in int64
}

// statsExpr lists the statistics of the functions called so far, by name.
func statsExpr() wxf.Expr {
	statsMu.Lock()
	defer statsMu.Unlock()
	names := make([]string, 0, len(stats))
	for n := range stats {
		names = append(names, n)
	}
	sort.Strings(names)
	list := make([]wxf.Expr, 0, len(names))
	for _, n := range names {
		st := stats[n]
		list = append(list, wxf.Association{
			rule(statName, wxf.String(n)),
			rule(statCalls, wxf.Integer(st.calls)),
			rule(statErrors, wxf.Integer(st.errors)),
			rule(statPanics, wxf.Integer(st.panics)),
			rule(statTotal, seconds(st.total)),
			rule(statMean, seconds(st.total/time.Duration(st.calls))),
			rule(statMax, seconds(st.max)),
		})
	}
	return wxf.List(list...)
}

// status describes the program: process, memory, activity and the
// statistics of the functions (GoLinkStatus).
func (s *session) status() wxf.Expr {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	s.mu.Lock()
	streams, active := len(s.streams), 0
	for _, st := range s.streams {
		st.mu.Lock()
		if st.status == statusRunning {
			active++
		}
		st.mu.Unlock()
	}
	calls := len(s.running) - active // running holds the calls and the running streams
	s.mu.Unlock()
	pending.mu.Lock()
	waiting := len(pending.items)
	pending.mu.Unlock()
	return wxf.Association{
		rule(stUptime, seconds(time.Since(startTime))),
		rule(stGoVersion, wxf.String(runtime.Version())),
		rule(stSystem, wxf.String(runtime.GOOS+"/"+runtime.GOARCH)),
		rule(stCPUs, wxf.Integer(runtime.NumCPU())),
		rule(stGoroutines, wxf.Integer(runtime.NumGoroutine())),
		rule(stMemory, wxf.Association{
			rule(memHeap, byteSize(m.HeapAlloc)),
			rule(memSystem, byteSize(m.Sys)),
			rule(memGC, wxf.Integer(int64(m.NumGC))),
		}),
		rule(stCalls, wxf.Integer(calls)),
		rule(stStreams, wxf.Association{
			rule(streamsRunning, wxf.Integer(active)),
			rule(streamsTotal, wxf.Integer(streams)),
		}),
		rule(stLogWaiting, wxf.Integer(waiting)),
		rule(stLogLevel, wxf.String(levelName(logLevel.Level()))),
		rule(stProtocol, wxf.String(Version)),
		rule(stFunctions, statsExpr()),
	}
}
