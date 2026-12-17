package golink

import (
	"errors"
	"sort"

	"github.com/GianlucaProia/golink/wxf"
)

// Version of the GoLink protocol.
const Version = "0.6.0"

// ---------------------------------------------------------------------------
// Protocol
//
// Every message is an Association. The names below are shared with the
// Wolfram Language side (paclet/GoLink/Kernel/GoLink.wl): change them in both.
//
//	request   <|"op" -> "call", "id" -> n, "function" -> name, "args" -> {...}|>
//	          <|"op" -> "cancel", "target" -> n|>          (no response)
//	          <|"op" -> "list" | "ping" | "quit", "id" -> n|>
//	response  <|"id" -> n, "ok" -> True, "result" -> ..., "elapsed" -> seconds|>
//	          <|"id" -> n, "ok" -> False, "error" -> message, "elapsed" -> seconds|>
//	          <|"id" -> n, "ok" -> False, "error" -> message, "stack" -> {frame, ...}|>  (panic)
//	frame     <|"Function" -> name, "File" -> path, "Line" -> n|>
//	progress  <|"id" -> n, "progress" -> True|>   (every heartbeat while a call runs)
//
// Every message from Go may also carry the log records collected since the
// previous message, "log" -> {record, ...}, and "logLost" -> k when k
// records were dropped because too many were waiting (see logging.go):
//
//	record    <|"Time" -> DateObject[...], "Level" -> level, "Message" -> text, key -> value, ...|>
//	request   <|"op" -> "log", "id" -> n|>          (only collects the records)
//	request   <|"op" -> "loglevel", "id" -> n, "level" -> "Debug"|>  ("level" optional)
//	response  <|"id" -> n, "ok" -> True, "result" -> current level|>
//
// "elapsed" is the time the function ran in Go, in seconds (calls only).
// The status of the program and the statistics of the functions:
//
//	request   <|"op" -> "status", "id" -> n|>
//	response  <|"id" -> n, "ok" -> True, "result" -> <|"Uptime" -> ..., "Functions" -> {...}, ...|>|>
//
// Streams are buffered in Go and pulled by the Wolfram Language side
// (pushing them proved lossy: SocketListen in Mathematica 12.1 drops data):
//
//	request   <|"op" -> "stream", "id" -> n, "function" -> name, "args" -> {...}, "buffer" -> max|>
//	response  <|"id" -> n, "ok" -> True, "result" -> n|>        (stream started; n is its id)
//	request   <|"op" -> "drain", "id" -> m, "target" -> n|>
//	response  <|"id" -> m, "ok" -> True, "result" -> <|"items" -> {...}, "lost" -> k,
//	              "status" -> "Running"|"Finished"|"Stopped"|"Failed", "error" -> msg|>|>
//
// A stream is stopped with the same "cancel" request used for calls.
//
// The heartbeat lets the Wolfram Language side use plain blocking reads,
// which are fast, and still regain control regularly to honour Alt+. and
// time limits. Calls shorter than one heartbeat send no progress message.
// Calls run concurrently and may complete in any order; the id ties each
// response to its request. A request without id gets id 0.

// Keys of requests and responses.
const (
	keyOp       = "op"
	keyID       = "id"
	keyFunction = "function"
	keyArgs     = "args"
	keyTarget   = "target"
	keyBuffer   = "buffer"
	keyOK       = "ok"
	keyResult   = "result"
	keyError    = "error"
	keyProgress = "progress"
	keyItems    = "items"
	keyLost     = "lost"
	keyStatus   = "status"
	keyLog      = "log"
	keyLogLost  = "logLost"
	keyLevel    = "level"
	keyStack    = "stack"
	keyElapsed  = "elapsed"
)

// Keys of the status (GoLinkStatus) and of the statistics of a function.
const (
	stUptime       = "Uptime"
	stGoVersion    = "GoVersion"
	stSystem       = "System"
	stCPUs         = "CPUs"
	stGoroutines   = "Goroutines"
	stMemory       = "Memory"
	stCalls        = "RunningCalls"
	stStreams      = "Streams"
	stLogWaiting   = "LogWaiting"
	stLogLevel     = "LogLevel"
	stProtocol     = "Protocol"
	stFunctions    = "Functions"
	memHeap        = "Heap"
	memSystem      = "System"
	memGC          = "GCCycles"
	streamsRunning = "Running"
	streamsTotal   = "Total"
	statName       = "Name"
	statCalls      = "Calls"
	statErrors     = "Errors"
	statPanics     = "Panics"
	statTotal      = "TotalTime"
	statMean       = "MeanTime"
	statMax        = "MaxTime"
)

// Keys of a frame of a stack.
const (
	frameFunction = "Function"
	frameFile     = "File"
	frameLine     = "Line"
)

// Keys of a log record.
const (
	recTime    = "Time"
	recLevel   = "Level"
	recMessage = "Message"
)

// Operations, the value of "op" in a request.
const (
	opCall     = "call"
	opCancel   = "cancel"
	opStream   = "stream"
	opDrain    = "drain"
	opList     = "list"
	opPing     = "ping"
	opQuit     = "quit"
	opLog      = "log"
	opLogLevel = "loglevel"
	opStatus   = "status"
)

// streamStatus is the state of a stream, reported by every drain.
type streamStatus string

const (
	statusRunning  streamStatus = "Running"  // the stream function has not returned yet
	statusFinished streamStatus = "Finished" // it returned nil
	statusStopped  streamStatus = "Stopped"  // it was cancelled (GoStreamStop)
	statusFailed   streamStatus = "Failed"   // it returned an error, reported with the status
)

// Keys of the function descriptions sent for the "list" request
// (GoFunctions and the usage messages of the symbols).
const (
	descName          = "Name"
	descArguments     = "Arguments"
	descResults       = "Results"
	descCancellable   = "Cancellable"
	descStream        = "Stream"
	descArgumentNames = "ArgumentNames"
	descDescription   = "Description"
)

// rule builds one key -> value rule of an Association.
func rule(key string, value wxf.Expr) wxf.Rule {
	return wxf.Rule{Key: wxf.String(key), Value: value}
}

// lookup returns the value of a string key in an Association.
func lookup(a wxf.Association, key string) (wxf.Expr, bool) {
	for _, r := range a {
		if s, ok := r.Key.(wxf.String); ok && string(s) == key {
			return r.Value, true
		}
	}
	return nil, false
}

func okResponse(id wxf.Expr, result wxf.Expr) wxf.Expr {
	return wxf.Association{rule(keyID, id), rule(keyOK, wxf.SymTrue), rule(keyResult, result)}
}

func errResponse(id wxf.Expr, err error) wxf.Expr {
	logf("error: %v", err)
	resp := wxf.Association{rule(keyID, id), rule(keyOK, wxf.SymFalse), rule(keyError, wxf.String(err.Error()))}
	var pe *panicError
	if errors.As(err, &pe) {
		resp = append(resp, rule(keyStack, stackExpr(pe.stack)))
	}
	return resp
}

func progressMsg(id wxf.Expr) wxf.Expr {
	return wxf.Association{rule(keyID, id), rule(keyProgress, wxf.SymTrue)}
}

// describe lists the exported functions, sorted by name.
func describe() wxf.Expr {
	mu.RLock()
	defer mu.RUnlock()
	names := make([]string, 0, len(functions))
	for n := range functions {
		names = append(names, n)
	}
	sort.Strings(names)
	list := make([]wxf.Expr, 0, len(names))
	for _, n := range names {
		f := functions[n]
		list = append(list, wxf.Association{
			rule(descName, wxf.String(n)),
			rule(descArguments, stringList(f.argTypes())),
			rule(descResults, stringList(f.resultTypes())),
			rule(descCancellable, boolSym(f.hasCtx)),
			rule(descStream, boolSym(f.stream)),
			rule(descArgumentNames, stringList(f.args)),
			rule(descDescription, wxf.String(f.doc)),
		})
	}
	return wxf.List(list...)
}

// stringList converts Go strings to a List of Wolfram Language strings.
func stringList(ss []string) wxf.Expr {
	list := make([]wxf.Expr, len(ss))
	for i, s := range ss {
		list[i] = wxf.String(s)
	}
	return wxf.List(list...)
}

func boolSym(b bool) wxf.Expr {
	if b {
		return wxf.SymTrue
	}
	return wxf.SymFalse
}

// elements returns the parts of a List; a packed array (which the Wolfram
// Language may send for a list of numbers) is split into its rows.
func elements(e wxf.Expr) ([]wxf.Expr, error) {
	var parts []wxf.Expr
	if err := wxf.Unmarshal(e, &parts); err != nil {
		return nil, err
	}
	return parts, nil
}
