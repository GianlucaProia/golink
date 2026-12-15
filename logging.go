package golink

import (
	"bufio"
	"context"
	"io"
	"log"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// Log is a structured logger (log/slog) whose records go to the Wolfram
// Language side, where GoLinkLog returns them as associations:
//
//	golink.Log.Info("register read", "addr", 40001, "value", v)
//
// arrives as <|"Time" -> DateObject[...], "Level" -> "Info",
// "Message" -> "register read", "addr" -> 40001, "value" -> ...|>.
// Times become DateObject, durations Quantity[seconds, "Seconds"] and errors
// their text.
// Records below the level chosen with GoLinkStart (option "LogLevel", default
// "Info") or GoLinkLogLevel are discarded at once, at almost no cost.
//
// What the program writes on its standard output and standard error (with
// fmt.Println, the log package, or inside libraries) is collected too, one
// record per line, with level "Output" or "Stderr".
var Log = slog.New(&logHandler{})

// Levels of the records, as the Wolfram Language side sees them.
const (
	levelDebug  = "Debug"
	levelInfo   = "Info"
	levelWarn   = "Warn"
	levelError  = "Error"
	levelOutput = "Output" // a line written on the standard output
	levelStderr = "Stderr" // a line written on the standard error
)

// logLevel is the minimum level of the records of Log.
var logLevel slog.LevelVar // Info by default

// levelName gives the name of a slog level.
func levelName(l slog.Level) string {
	switch {
	case l < slog.LevelInfo:
		return levelDebug
	case l < slog.LevelWarn:
		return levelInfo
	case l < slog.LevelError:
		return levelWarn
	}
	return levelError
}

// parseLevel reads a level name, in any case: Debug, Info, Warn, Error.
func parseLevel(name string) (slog.Level, bool) {
	switch strings.ToLower(name) {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// The buffer of records waiting to be sent

// defaultLogBuffer is the number of records kept while waiting for the next
// message to the Wolfram Language side; older records are dropped beyond it,
// so that a program writing a lot never blocks.
const defaultLogBuffer = 1000

type logBuffer struct {
	mu    sync.Mutex
	items []wxf.Expr
	max   int
	lost  int
}

var pending = &logBuffer{max: defaultLogBuffer}

func (b *logBuffer) push(e wxf.Expr) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.items) >= b.max {
		drop := len(b.items) - b.max + 1
		b.items = b.items[drop:]
		b.lost += drop
	}
	b.items = append(b.items, e)
}

// take returns the waiting records and the number dropped, and empties the buffer.
func (b *logBuffer) take() ([]wxf.Expr, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	items, lost := b.items, b.lost
	b.items, b.lost = nil, 0
	return items, lost
}

// attachLog adds log records to a message: every message to the Wolfram
// Language side carries the records collected since the previous one, so
// they never need a message of their own.
func attachLog(msg wxf.Expr, items []wxf.Expr, lost int) wxf.Expr {
	a, ok := msg.(wxf.Association)
	if !ok || (len(items) == 0 && lost == 0) {
		return msg
	}
	a = append(a[:len(a):len(a)], rule(keyLog, wxf.List(items...)))
	if lost > 0 {
		a = append(a, rule(keyLogLost, wxf.Integer(lost)))
	}
	return a
}

// ---------------------------------------------------------------------------
// Records

// record builds the association of one record.
func record(t time.Time, level, msg string, attrs ...wxf.Rule) wxf.Expr {
	a := wxf.Association{
		rule(recTime, dateObject(t)),
		rule(recLevel, wxf.String(level)),
		rule(recMessage, wxf.String(msg)),
	}
	return append(a, attrs...)
}

// dateObject converts a time to DateObject[{y, m, d, h, min, s}, "Instant",
// "Gregorian", offset in hours], in the time zone of the program.
func dateObject(t time.Time) wxf.Expr {
	_, offset := t.Zone()
	sec := float64(t.Second()) + float64(t.Nanosecond())/1e9
	return wxf.Apply("DateObject",
		wxf.List(wxf.Integer(t.Year()), wxf.Integer(t.Month()), wxf.Integer(t.Day()),
			wxf.Integer(t.Hour()), wxf.Integer(t.Minute()), wxf.Real(sec)),
		wxf.String("Instant"), wxf.String("Gregorian"), wxf.Real(float64(offset)/3600))
}

// logHandler is the slog.Handler of Log.
type logHandler struct {
	attrs  []slog.Attr
	groups []string
}

func (h *logHandler) Enabled(_ context.Context, l slog.Level) bool {
	return l >= logLevel.Level()
}

func (h *logHandler) Handle(_ context.Context, r slog.Record) error {
	var attrs []wxf.Rule
	for _, a := range h.attrs {
		attrs = appendAttr(attrs, "", a)
	}
	prefix := strings.Join(h.groups, ".")
	if prefix != "" {
		prefix += "."
	}
	r.Attrs(func(a slog.Attr) bool {
		attrs = appendAttr(attrs, prefix, a)
		return true
	})
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	pending.push(record(t, levelName(r.Level), r.Message, attrs...))
	return nil
}

func (h *logHandler) WithAttrs(as []slog.Attr) slog.Handler {
	prefix := strings.Join(h.groups, ".")
	n := &logHandler{groups: h.groups, attrs: append(h.attrs[:len(h.attrs):len(h.attrs)], as...)}
	if prefix != "" { // attributes added inside a group keep its name
		for i := len(h.attrs); i < len(n.attrs); i++ {
			n.attrs[i].Key = prefix + "." + n.attrs[i].Key
		}
	}
	return n
}

func (h *logHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &logHandler{attrs: h.attrs, groups: append(h.groups[:len(h.groups):len(h.groups)], name)}
}

// appendAttr converts one attribute; a group becomes keys "group.key".
func appendAttr(rules []wxf.Rule, prefix string, a slog.Attr) []wxf.Rule {
	v := a.Value.Resolve()
	if v.Kind() == slog.KindGroup {
		p := prefix
		if a.Key != "" {
			p += a.Key + "."
		}
		for _, g := range v.Group() {
			rules = appendAttr(rules, p, g)
		}
		return rules
	}
	if a.Key == "" {
		return rules
	}
	var e wxf.Expr
	switch v.Kind() {
	case slog.KindTime:
		e = dateObject(v.Time())
	case slog.KindDuration:
		e = wxf.Apply("Quantity", wxf.Real(v.Duration().Seconds()), wxf.String("Seconds"))
	default:
		if err, ok := v.Any().(error); ok { // the text, not a Failure: easier to read in a log
			e = wxf.String(err.Error())
			break
		}
		var err error
		if e, err = wxf.Marshal(v.Any()); err != nil {
			e = wxf.String(v.String())
		}
	}
	return append(rules, rule(prefix+a.Key, e))
}

// ---------------------------------------------------------------------------
// Standard output and standard error

// captured is a standard stream replaced by a pipe.
type captured struct {
	w    *os.File    // what the program writes on
	acks chan string // tokens of the sync markers read back
}

var (
	capturedMu      sync.Mutex // one flush at a time
	capturedStreams []captured
)

// captureOutput replaces the standard output and the standard error of the
// program with pipes and turns every line written on them into a record.
// Called after the announcement on the real standard output, which nobody
// reads afterwards: without this, a program writing a lot there would block
// when the pipe to the Wolfram Language side is full.
func captureOutput() {
	for _, c := range []struct {
		f     **os.File
		level string
	}{{&os.Stdout, levelOutput}, {&os.Stderr, levelStderr}} {
		r, w, err := os.Pipe()
		if err != nil {
			logf("cannot capture %s: %v", c.level, err)
			continue
		}
		*c.f = w
		acks := make(chan string, 4)
		capturedStreams = append(capturedStreams, captured{w: w, acks: acks})
		go forwardLines(r, c.level, acks)
	}
	// the standard logger took the original standard error when it was created
	log.SetOutput(os.Stderr)
}

// syncMarker starts the line that flushOutput writes; the rest of the line is
// a token. Unit separator: no program writes it in normal text.
const syncMarker = "\x1fgolink-sync-"

// flushTimeout bounds the wait of flushOutput.
const flushTimeout = 200 * time.Millisecond

var flushSeq uint64

// flushOutput waits until every line written so far on the captured streams
// has become a record, so that the output of a call travels with its
// response and appears under its cell. A pipe keeps the order: when the
// marker written now is read back, everything before it has been read.
func flushOutput() {
	capturedMu.Lock()
	defer capturedMu.Unlock()
	if len(capturedStreams) == 0 {
		return
	}
	flushSeq++
	token := strconv.FormatUint(flushSeq, 10)
	deadline := time.After(flushTimeout)
	for _, c := range capturedStreams {
		if _, err := c.w.WriteString(syncMarker + token + "\n"); err != nil {
			continue
		}
	wait:
		for {
			select {
			case t := <-c.acks:
				if t == token {
					break wait
				}
			case <-deadline:
				return
			}
		}
	}
}

// maxLine is the length beyond which a line without newline is sent in pieces.
const maxLine = 64 << 10

// forwardLines turns every line read from r into a record of the given level,
// and sends on acks the tokens of the sync markers it reads.
func forwardLines(r io.Reader, level string, acks chan<- string) {
	br := bufio.NewReaderSize(r, maxLine)
	for {
		line, err := br.ReadSlice('\n')
		if len(line) > 0 {
			text := strings.TrimRight(string(line), "\r\n")
			if i := strings.Index(text, syncMarker); i >= 0 {
				if i > 0 { // the end of a line written without newline
					pending.push(record(time.Now(), level, text[:i]))
				}
				select {
				case acks <- text[i+len(syncMarker):]:
				default: // nobody waits any more (timeout)
				}
			} else {
				pending.push(record(time.Now(), level, text))
			}
		}
		if err != nil && err != bufio.ErrBufferFull {
			return
		}
	}
}
