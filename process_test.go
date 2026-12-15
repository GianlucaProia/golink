package golink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// These tests start a real GoLink program in a separate process, as
// GoLinkStart does: the test binary runs itself again, and in the child
// TestHelperProcess calls Run with the functions registered by the tests.

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GOLINK_HELPER_PROCESS") != "1" {
		t.Skip("only runs as the child process of the tests below")
	}
	// os.Args of the child: test binary, -test.run=..., --, then the GoLink options
	for i, a := range os.Args {
		if a == "--" {
			os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
			break
		}
	}
	Run() // never returns
}

// program is a started GoLink child process.
type program struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
	port  int
}

func startProgram(t *testing.T, args ...string) *program {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestHelperProcess$", "--"}, args...)...)
	// GORACE: with -race, a program waits 1 s before exiting; not needed here
	cmd.Env = append(os.Environ(), "GOLINK_HELPER_PROCESS=1", "GORACE=atexit_sleep_ms=0")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &program{cmd: cmd, stdin: stdin, out: bufio.NewReader(stdout)}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return p
}

// ready reads the announcement and returns the port.
func (p *program) ready(t *testing.T, transport string) {
	t.Helper()
	line, err := p.out.ReadString('\n')
	if err != nil {
		t.Fatalf("no announcement: %v", err)
	}
	var tr string
	if _, err := fmt.Sscanf(line, "GOLINK READY %s %d\n", &tr, &p.port); err != nil || tr != transport {
		t.Fatalf("announcement %q: %v", line, err)
	}
}

// exitCode waits for the process to end and returns its exit code.
func (p *program) exitCode(t *testing.T) int {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		io.Copy(io.Discard, p.out)
		done <- p.cmd.Wait()
	}()
	select {
	case err := <-done:
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	case <-time.After(10 * time.Second):
		t.Fatal("the program did not end")
		return -1
	}
}

func TestProcessCallAndQuit(t *testing.T) {
	p := startProgram(t)
	p.ready(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	tc := newTCPConn(c)
	c.Write(tcpFrame(req("call", 1, "add", wxf.Integer(40), wxf.Integer(2))))
	for {
		resp, err := tc.Recv()
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(resp, []byte("progress")) {
			continue
		}
		if ok, v := result(t, resp); !ok || v != "42." {
			t.Fatalf("add: %v %s", ok, v)
		}
		break
	}
	c.Write(tcpFrame(quitReq()))
	if code := p.exitCode(t); code != 0 {
		t.Errorf("exit code %d after quit", code)
	}
}

func TestProcessZMQ(t *testing.T) {
	p := startProgram(t, "-golink-transport", "zmq")
	p.ready(t, "zmq")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write(append(append(zgreeting(3, "NULL"), zcommand("READY", "Socket-Type", "PAIR")...), zframe(quitReq(), false)...))
	if code := p.exitCode(t); code != 0 {
		t.Errorf("exit code %d after quit", code)
	}
}

func TestProcessEndsWhenStdinCloses(t *testing.T) {
	// what happens when the Wolfram kernel quits or kills the link
	p := startProgram(t)
	p.ready(t, "tcp")
	p.stdin.Close()
	if code := p.exitCode(t); code != 0 {
		t.Errorf("exit code %d after stdin closed", code)
	}
}

func TestProcessUnknownTransport(t *testing.T) {
	p := startProgram(t, "-golink-transport", "udp")
	line, _ := p.out.ReadString('\n')
	if !strings.HasPrefix(line, "GOLINK ERROR") {
		t.Errorf("first line %q", line)
	}
	if code := p.exitCode(t); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
}

func TestProcessLogFile(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "golink.log")
	p := startProgram(t, "-golink-log", logFile)
	p.ready(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		t.Fatal(err)
	}
	c.Write(tcpFrame(quitReq()))
	p.exitCode(t)
	c.Close()
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "connection from") {
		t.Errorf("log file without the connection:\n%s", data)
	}
}
