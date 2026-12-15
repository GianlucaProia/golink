package golink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

func init() {
	// functions that write on the standard output and standard error, used
	// by the tests of the program started as a separate process
	Export("say", func(text string) { fmt.Println(text); log.Print("to stderr: " + text) })
	Export("flood", func(lines int) int {
		for i := 1; i <= lines; i++ {
			fmt.Printf("line %d of a long output that nobody reads quickly\n", i)
		}
		return lines
	})
	Export("logAll", func() {
		Log.Debug("debug record", "n", 1)
		Log.Info("info record", "n", 2)
		Log.Warn("warn record", "n", 3)
		Log.Error("error record", "err", errors.New("broken"))
	})
}

// takeLog empties the buffer of waiting records and returns them as InputForm.
func takeLog(t *testing.T) ([]string, int) {
	t.Helper()
	items, lost := pending.take()
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = wxf.InputForm(it)
	}
	return out, lost
}

// withLevel sets the level of Log for one test.
func withLevel(t *testing.T, l slog.Level) {
	old := logLevel.Level()
	logLevel.Set(l)
	t.Cleanup(func() { logLevel.Set(old) })
}

func TestLogLevels(t *testing.T) {
	takeLog(t)
	withLevel(t, slog.LevelInfo)
	Log.Debug("hidden")
	Log.Info("register read", "addr", 40001, "value", 3.5, "ok", true)
	Log.Warn("slow", "after", 1500*time.Millisecond)
	recs, _ := takeLog(t)
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2 (Debug hidden): %v", len(recs), recs)
	}
	for _, want := range []string{`"Level" -> "Info"`, `"Message" -> "register read"`,
		`"addr" -> 40001`, `"value" -> 3.5`, `"ok" -> True`, `"Time" -> DateObject[{`} {
		if !strings.Contains(recs[0], want) {
			t.Errorf("record without %s:\n%s", want, recs[0])
		}
	}
	if !strings.Contains(recs[1], `"Level" -> "Warn"`) || !strings.Contains(recs[1], `"after" -> Quantity[1.5, "Seconds"]`) {
		t.Errorf("Warn record with a duration in seconds:\n%s", recs[1])
	}
	withLevel(t, slog.LevelDebug)
	Log.Debug("now visible")
	if recs, _ := takeLog(t); len(recs) != 1 || !strings.Contains(recs[0], `"Level" -> "Debug"`) {
		t.Errorf("Debug record: %v", recs)
	}
}

func TestLogGroupsAndAttrs(t *testing.T) {
	takeLog(t)
	withLevel(t, slog.LevelInfo)
	l := Log.With("plc", "line 3").WithGroup("modbus").With("unit", 1)
	l.Info("read", "addr", 7, slog.Group("timing", "ms", 12))
	recs, _ := takeLog(t)
	if len(recs) != 1 {
		t.Fatalf("records: %v", recs)
	}
	for _, want := range []string{`"plc" -> "line 3"`, `"modbus.unit" -> 1`, `"modbus.addr" -> 7`, `"modbus.timing.ms" -> 12`} {
		if !strings.Contains(recs[0], want) {
			t.Errorf("record without %s:\n%s", want, recs[0])
		}
	}
}

func TestLogBufferBounded(t *testing.T) {
	takeLog(t)
	withLevel(t, slog.LevelInfo)
	for i := 0; i < defaultLogBuffer+500; i++ {
		Log.Info("x", "i", i)
	}
	recs, lost := takeLog(t)
	if len(recs) != defaultLogBuffer || lost != 500 {
		t.Fatalf("%d records, %d lost; want %d and 500", len(recs), lost, defaultLogBuffer)
	}
	if !strings.Contains(recs[0], `"i" -> 500`) {
		t.Errorf("the oldest records must be the dropped ones; first kept: %s", recs[0])
	}
}

func TestParseLevel(t *testing.T) {
	for name, want := range map[string]slog.Level{"debug": slog.LevelDebug, "Info": slog.LevelInfo,
		"WARN": slog.LevelWarn, "warning": slog.LevelWarn, "Error": slog.LevelError} {
		if got, ok := parseLevel(name); !ok || got != want {
			t.Errorf("parseLevel(%q) = %v, %v", name, got, ok)
		}
	}
	if _, ok := parseLevel("verbose"); ok {
		t.Error("parseLevel accepted an unknown level")
	}
}

func TestForwardLines(t *testing.T) {
	takeLog(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { forwardLines(r, levelOutput, make(chan string, 1)); close(done) }()
	long := strings.Repeat("y", maxLine+10)
	fmt.Fprint(w, "first\nsecond\r\n\n"+long+"\nno newline at the end")
	w.Close()
	<-done
	recs, _ := takeLog(t)
	msgs := make([]string, len(recs))
	for i, rec := range recs {
		if !strings.Contains(rec, `"Level" -> "Output"`) {
			t.Errorf("level of %s", rec)
		}
		e, _ := wxf.Deserialize(mustSerialize(t, pendingRecord(t, rec)))
		m, _ := lookup(e.(wxf.Association), recMessage)
		msgs[i] = string(m.(wxf.String))
	}
	want := []string{"first", "second", "", long[:maxLine], long[maxLine:], "no newline at the end"}
	if len(msgs) != len(want) {
		t.Fatalf("lines %d, want %d: %q", len(msgs), len(want), msgs)
	}
	for i := range want {
		if msgs[i] != want[i] {
			t.Errorf("line %d: %d bytes, want %d", i, len(msgs[i]), len(want[i]))
		}
	}
}

func TestFlushOutput(t *testing.T) {
	takeLog(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	acks := make(chan string, 4)
	go forwardLines(r, levelOutput, acks)
	capturedMu.Lock()
	old := capturedStreams
	capturedStreams = []captured{{w: w, acks: acks}}
	capturedMu.Unlock()
	defer func() { capturedMu.Lock(); capturedStreams = old; capturedMu.Unlock() }()

	fmt.Fprint(w, "one\ntwo\nno newline")
	flushOutput() // when it returns, the three lines are records
	recs, _ := takeLog(t)
	if len(recs) != 3 || !strings.Contains(recs[2], `"Message" -> "no newline"`) {
		t.Fatalf("records after flush: %v", recs)
	}
	for _, rec := range recs {
		if strings.Contains(rec, "golink-sync") {
			t.Errorf("the marker became a record: %s", rec)
		}
	}
}

// pendingRecord rebuilds a record from its InputForm through a round trip of
// the message part we need (only the Message key is checked).
func pendingRecord(t *testing.T, inputForm string) wxf.Expr {
	t.Helper()
	i := strings.Index(inputForm, `"Message" -> "`)
	if i < 0 {
		t.Fatalf("no message in %s", inputForm)
	}
	rest := inputForm[i+len(`"Message" -> "`):]
	j := strings.Index(rest, `"`)
	return wxf.Association{rule(recMessage, wxf.String(rest[:j]))}
}

func mustSerialize(t *testing.T, e wxf.Expr) []byte {
	t.Helper()
	b, err := wxf.Serialize(e)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRepliesCarryTheLog(t *testing.T) {
	takeLog(t)
	withLevel(t, slog.LevelInfo)
	fc := newFake()
	s := newSession(fc)
	Log.Warn("before the request")
	s.handle(req("ping", 1, ""))
	first := string(<-fc.out)
	if !strings.Contains(first, "before the request") || !strings.Contains(first, keyLog) {
		t.Errorf("the first response does not carry the record")
	}
	s.handle(req("ping", 2, ""))
	e, _ := wxf.Deserialize(<-fc.out)
	if _, ok := lookup(e.(wxf.Association), keyLog); ok {
		t.Error("a record was sent twice")
	}
	// more records than the buffer: the next message reports how many were lost
	for i := 0; i < defaultLogBuffer+3; i++ {
		Log.Info("many")
	}
	s.handle(req("log", 3, ""))
	e, _ = wxf.Deserialize(<-fc.out)
	if n, _ := lookup(e.(wxf.Association), keyLogLost); n != wxf.Integer(3) {
		t.Errorf("logLost = %v, want 3", n)
	}
}

func TestLogLevelRequest(t *testing.T) {
	withLevel(t, slog.LevelInfo)
	lvl := func(id int64, level wxf.Expr) []byte {
		a := wxf.Association{rule(keyOp, wxf.String(opLogLevel)), rule(keyID, wxf.Integer(id))}
		if level != nil {
			a = append(a, rule(keyLevel, level))
		}
		return mustSerialize(t, a)
	}
	got := run(t, lvl(1, nil), lvl(2, wxf.String("debug")), lvl(3, wxf.String("verbose")), lvl(4, wxf.Integer(3)))
	if !got[0].ok || got[0].val != `"Info"` {
		t.Errorf("current level: %+v", got[0])
	}
	if !got[1].ok || got[1].val != `"Debug"` || logLevel.Level() != slog.LevelDebug {
		t.Errorf("set Debug: %+v", got[1])
	}
	if got[2].ok || got[3].ok {
		t.Errorf("unknown levels accepted: %+v %+v", got[2], got[3])
	}
}

func TestDateObject(t *testing.T) {
	tm := time.Date(2026, 12, 15, 13, 5, 7, 250_000_000, time.FixedZone("CET", 3600))
	got := wxf.InputForm(dateObject(tm))
	if want := `DateObject[{2026, 12, 15, 13, 5, 7.25}, "Instant", "Gregorian", 1.]`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// ---------------------------------------------------------------------------
// The program as a separate process: its output becomes log records.

// logged sends "log" requests until a message carries a record containing
// text, and returns the InputForm of the records seen.
func logged(t *testing.T, c net.Conn, r *bufio.Reader, text string) string {
	t.Helper()
	var seen strings.Builder
	for id := int64(100); id < 150; id++ {
		c.Write(tcpFrame(req("log", id, "")))
		for {
			msg := readTCP(t, r)
			e, _ := wxf.Deserialize(msg)
			a := e.(wxf.Association)
			if l, ok := lookup(a, keyLog); ok {
				seen.WriteString(wxf.InputForm(l))
			}
			if got, _ := lookup(a, keyID); got == wxf.Integer(id) {
				break
			}
		}
		if strings.Contains(seen.String(), text) {
			return seen.String()
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no record with %q; seen: %.500s", text, seen.String())
	return ""
}

func TestProcessOutputBecomesLog(t *testing.T) {
	p := startProgram(t)
	p.ready(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	r := bufio.NewReader(c)
	c.Write(tcpFrame(req("call", 1, "say", wxf.String("hello from Go"))))
	// the response of the call itself carries what the function printed
	var all string
	for {
		msg := readTCP(t, r)
		e, _ := wxf.Deserialize(msg)
		a := e.(wxf.Association)
		if l, ok := lookup(a, keyLog); ok {
			all += wxf.InputForm(l)
		}
		if p, _ := lookup(a, keyProgress); p == wxf.SymTrue {
			continue
		}
		break
	}
	for _, want := range []string{`"Level" -> "Output", "Message" -> "hello from Go"`, `"Level" -> "Stderr"`} {
		if !strings.Contains(all, want) {
			t.Errorf("no %s in %.500s", want, all)
		}
	}
}

func TestProcessLotsOfOutputDoesNotBlock(t *testing.T) {
	// 200 000 lines, about 10 MB: far more than a pipe holds
	p := startProgram(t)
	p.ready(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	r := bufio.NewReader(c)
	c.Write(tcpFrame(req("call", 1, "flood", wxf.Integer(200000))))
	var lost bool
	for {
		msg := readTCP(t, r)
		e, _ := wxf.Deserialize(msg)
		a := e.(wxf.Association)
		if _, ok := lookup(a, keyLogLost); ok {
			lost = true
		}
		if bytes.Contains(msg, []byte("progress")) {
			continue
		}
		if res, _ := lookup(a, keyResult); res != wxf.Integer(200000) {
			t.Fatalf("result %v", res)
		}
		break
	}
	if !lost {
		t.Log("no record was dropped: the reader kept up") // possible on a fast machine
	}
}

func TestProcessLogLevelOption(t *testing.T) {
	p := startProgram(t, "-golink-log-level", "warn")
	p.ready(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	r := bufio.NewReader(c)
	c.Write(tcpFrame(req("call", 1, "logAll")))
	all := logged(t, c, r, "error record")
	if strings.Contains(all, "info record") || strings.Contains(all, "debug record") {
		t.Errorf("records below Warn were sent: %.500s", all)
	}
	if !strings.Contains(all, "warn record") || !strings.Contains(all, `"err" -> "broken"`) {
		t.Errorf("missing Warn or Error record: %.500s", all)
	}
}
