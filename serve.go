package golink

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/GianlucaProia/golink/internal/transport"
)

// defaultHeartbeat is the interval of the progress messages sent while a call
// runs. GoLinkStart can change it with -golink-heartbeat <milliseconds>.
const defaultHeartbeat = 50 * time.Millisecond

// heartbeat is the interval in use.
var heartbeat = defaultHeartbeat

// logger is set by -golink-log <file>; nil disables logging.
var logger *log.Logger

func logf(format string, args ...any) {
	if logger != nil {
		logger.Printf(format, args...)
	}
}

func init() { transport.Logf = logf } // the transports log to the same file

// Command-line options passed by GoLinkStart, and the transports.
const (
	flagTransport = "-golink-transport"
	flagHeartbeat = "-golink-heartbeat"
	flagLog       = "-golink-log"
	flagLogLevel  = "-golink-log-level"

	transportTCP = "tcp"
	transportZMQ = "zmq"
)

// readyLine is the first line the program writes on stdout: GoLinkStart reads
// the transport and the port from it. errorLine starts the line written
// instead when the program cannot start.
const (
	readyLine = "GOLINK READY %s %d\n"
	errorLine = "GOLINK ERROR"
)

// Run serves the exported functions until the Wolfram Language side quits or
// closes the process's standard input. Command-line settings:
// -golink-transport tcp|zmq (default tcp) and -golink-log <file>.
// On a startup error it prints it and exits with status 1.
func Run() {
	opt := parseOptions(os.Args[1:])
	if opt.heartbeat > 0 {
		heartbeat = opt.heartbeat
	}
	if level, ok := parseLevel(opt.logLevel); ok {
		logLevel.Set(level)
	}
	if opt.logFile != "" {
		// The path comes from the LogFile option of GoLinkStart, chosen by the user who starts the program.
		if f, err := os.Create(opt.logFile); err == nil { // #nosec G703 G304 -- path chosen by the user
			logger = log.New(f, "", log.Ltime|log.Lmicroseconds)
		}
	}
	// the parent closing our stdin (kernel quit, KillProcess) ends the program
	stdinClosed := func() { os.Exit(0) }
	// after the announcement, the program's own output becomes log records
	if err := serve(opt.transport, os.Stdin, os.Stdout, stdinClosed, captureOutput); err != nil {
		fmt.Fprintln(os.Stdout, errorLine, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// options are the command-line settings that GoLinkStart passes to the program.
type options struct {
	transport string        // -golink-transport tcp|zmq
	heartbeat time.Duration // -golink-heartbeat <milliseconds>
	logFile   string        // -golink-log <file>
	logLevel  string        // -golink-log-level debug|info|warn|error
}

// parseOptions reads the GoLink settings and ignores every other argument,
// which belongs to the user's program.
func parseOptions(args []string) options {
	opt := options{transport: transportTCP}
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case flagTransport:
			opt.transport = args[i+1]
		case flagHeartbeat:
			if ms, err := strconv.Atoi(args[i+1]); err == nil && ms > 0 {
				opt.heartbeat = time.Duration(ms) * time.Millisecond
			}
		case flagLog:
			opt.logFile = args[i+1]
		case flagLogLevel:
			opt.logLevel = args[i+1]
		}
	}
	return opt
}

// serve announces the port on stdout and serves connections until a quit
// request. ready is called after the announcement; stdinClosed when stdin
// reaches its end.
func serve(kind string, stdin io.Reader, stdout io.Writer, stdinClosed, ready func()) error {
	if kind != transportZMQ && kind != transportTCP {
		return fmt.Errorf("unknown transport %q", kind)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0") // loopback only
	if err != nil {
		return err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	go func() {
		_, _ = io.Copy(io.Discard, bufio.NewReader(stdin))
		stdinClosed()
	}()

	fmt.Fprintf(stdout, readyLine, kind, port)
	ready()

	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		if serveConn(kind, c) {
			return nil
		}
	}
}

// serveConn answers requests on one connection; it reports whether a quit
// request was received.
func serveConn(kind string, c net.Conn) bool {
	var mc transport.Conn
	if kind == transportTCP {
		mc = transport.NewTCP(c)
	} else {
		z, err := transport.NewZMTP(c)
		if err != nil {
			logf("handshake failed: %v", err)
			_ = c.Close() // the connection is useless: its error adds nothing
			return false
		}
		mc = z
	}
	defer mc.Close()
	logf("connection from %v (%s)", c.RemoteAddr(), kind)
	s := newSession(mc)
	defer s.cancelAll()
	for {
		req, err := mc.Recv()
		if err != nil {
			logf("recv: %v", err)
			return false
		}
		if s.handle(req) {
			return true
		}
	}
}
