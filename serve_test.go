package golink

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/GianlucaProia/golink/wxf"
)

// These tests run serve, the whole program as the Wolfram Language side sees
// it, over real loopback connections. The transports themselves are tested in
// internal/transport; the small clients below are written from the
// specifications, as there.

func tcpFrame(msg []byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(msg))), msg...)
}

// readTCP reads one length-prefixed message.
func readTCP(t *testing.T, r *bufio.Reader) []byte {
	t.Helper()
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		t.Fatal(err)
	}
	msg := make([]byte, binary.LittleEndian.Uint32(hdr[:]))
	if _, err := io.ReadFull(r, msg); err != nil {
		t.Fatal(err)
	}
	return msg
}

// zgreeting, zcommand and zframe encode a ZMTP 3.0 greeting, command and frame.
func zgreeting() []byte {
	g := make([]byte, 64)
	g[0], g[9], g[10] = 0xFF, 0x7F, 3
	copy(g[12:32], "NULL")
	return g
}

func zcommand(name, key, value string) []byte {
	body := append([]byte{byte(len(name))}, name...)
	body = append(append(body, byte(len(key))), key...)
	body = append(binary.BigEndian.AppendUint32(body, uint32(len(value))), value...)
	return append([]byte{0x04, byte(len(body))}, body...)
}

func zframe(body []byte) []byte {
	if len(body) > 255 {
		return append(binary.BigEndian.AppendUint64([]byte{0x02}, uint64(len(body))), body...)
	}
	return append([]byte{0x00, byte(len(body))}, body...)
}

// readZframe reads one ZMTP frame and returns its body.
func readZframe(t *testing.T, r *bufio.Reader) []byte {
	t.Helper()
	flags, err := r.ReadByte()
	if err != nil {
		t.Fatal(err)
	}
	var n uint64
	if flags&0x02 != 0 {
		var b [8]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			t.Fatal(err)
		}
		n = binary.BigEndian.Uint64(b[:])
	} else {
		b, err := r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		n = uint64(b)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatal(err)
	}
	return body
}

// started runs serve in the background and returns the port it announced.
// stdin stays open until the test ends.
func started(t *testing.T, transport string) (port int, done <-chan error) {
	t.Helper()
	stdinR, stdinW := io.Pipe()
	t.Cleanup(func() { stdinW.Close() })
	outR, outW := io.Pipe()
	ch := make(chan error, 1)
	go func() { ch <- serve(transport, stdinR, outW, func() {}, func() {}) }()
	line, err := bufio.NewReader(outR).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var tr string
	if _, err := fmt.Sscanf(line, "GOLINK READY %s %d\n", &tr, &port); err != nil || tr != transport {
		t.Fatalf("announcement %q: %v", line, err)
	}
	go io.Copy(io.Discard, outR)
	return port, ch
}

func wantDone(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not end after quit")
	}
}

func quitReq() []byte {
	b, _ := wxf.Serialize(wxf.Association{{Key: wxf.String("op"), Value: wxf.String("quit")}})
	return b
}

// result deserializes a response and returns its "result" (or "error").
func result(t *testing.T, msg []byte) (ok bool, val string) {
	t.Helper()
	e, err := wxf.Deserialize(msg)
	if err != nil {
		t.Fatal(err)
	}
	a := e.(wxf.Association)
	okv, _ := lookup(a, "ok")
	if okv == wxf.Symbol("True") {
		r, _ := lookup(a, "result")
		return true, wxf.InputForm(r)
	}
	r, _ := lookup(a, "error")
	return false, wxf.InputForm(r)
}

func TestServeTCP(t *testing.T) {
	port, done := started(t, "tcp")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	call := func(m []byte) []byte {
		if _, err := c.Write(tcpFrame(m)); err != nil {
			t.Fatal(err)
		}
		for {
			resp := readTCP(t, r)
			if !bytes.Contains(resp, []byte("progress")) {
				return resp
			}
		}
	}
	if ok, v := result(t, call(req("call", 1, "add", wxf.Integer(2), wxf.Integer(3)))); !ok || v != "5." {
		t.Errorf("add: %v %s", ok, v)
	}
	if ok, v := result(t, call(req("call", 2, "nosuchfunction"))); ok || !strings.Contains(v, "nosuchfunction") {
		t.Errorf("unknown function: %v %s", ok, v)
	}
	c.Write(tcpFrame(quitReq()))
	wantDone(t, done)
}

func TestServeZMQ(t *testing.T) {
	port, done := started(t, "zmq")
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	c.Write(append(zgreeting(), zcommand("READY", "Socket-Type", "DEALER")...))
	io.ReadFull(r, make([]byte, 64+len(zcommand("READY", "Socket-Type", "ROUTER"))))
	c.Write(zframe(req("call", 1, "add", wxf.Integer(20), wxf.Integer(22))))
	for {
		body := readZframe(t, r)
		if bytes.Contains(body, []byte("progress")) {
			continue
		}
		if ok, v := result(t, body); !ok || v != "42." {
			t.Fatalf("add: %v %s", ok, v)
		}
		break
	}
	c.Write(zframe(quitReq()))
	wantDone(t, done)
}

func TestServeAcceptsAgain(t *testing.T) {
	// a connection that ends without quit, or a failed ZMTP handshake, does
	// not stop the program: it accepts the next connection
	for _, transport := range []string{"tcp", "zmq"} {
		t.Run(transport, func(t *testing.T) {
			port, done := started(t, transport)
			addr := fmt.Sprintf("127.0.0.1:%d", port)
			c, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			c.Write([]byte("garbage that is neither a length nor a greeting...............................................")) // 96 bytes
			c.Close()
			c2, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer c2.Close()
			if transport == "tcp" {
				c2.Write(tcpFrame(quitReq()))
			} else {
				c2.Write(append(append(zgreeting(), zcommand("READY", "Socket-Type", "PAIR")...), zframe(quitReq())...))
			}
			wantDone(t, done)
		})
	}
}

func TestServeUnknownTransport(t *testing.T) {
	if err := serve("udp", strings.NewReader(""), io.Discard, func() {}, func() {}); err == nil {
		t.Fatal("no error")
	}
}

func TestServeStdinClosed(t *testing.T) {
	// the Wolfram Language side going away closes stdin: the program must end
	stdinR, stdinW := io.Pipe()
	closed := make(chan struct{})
	go serve("tcp", stdinR, io.Discard, func() { close(closed) }, func() {})
	time.Sleep(50 * time.Millisecond)
	stdinW.Close()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("stdinClosed not called")
	}
}

func TestParseOptions(t *testing.T) {
	for _, c := range []struct {
		args []string
		want options
	}{
		{nil, options{transport: "tcp"}},
		{[]string{"-golink-transport", "zmq"}, options{transport: "zmq"}},
		{[]string{"-v", "-golink-heartbeat", "20", "-golink-log", "log.txt", "file.csv"},
			options{transport: "tcp", heartbeat: 20 * time.Millisecond, logFile: "log.txt"}},
		{[]string{"-golink-heartbeat", "abc"}, options{transport: "tcp"}},
		{[]string{"-golink-heartbeat", "-5"}, options{transport: "tcp"}},
		{[]string{"-golink-transport"}, options{transport: "tcp"}}, // value missing
	} {
		if got := parseOptions(c.args); got != c.want {
			t.Errorf("parseOptions(%q) = %+v, want %+v", c.args, got, c.want)
		}
	}
}
