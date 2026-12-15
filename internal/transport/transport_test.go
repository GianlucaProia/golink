package transport

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// The tests in this file talk to the transports over real loopback TCP
// connections. The client side is written from the specifications (4-byte
// length prefix; ZMTP 3.0, https://rfc.zeromq.org/spec/23/) with explicit
// bytes, not with the functions under test, so that a mistake cannot hide by
// being made on both sides.

// pair returns the two ends of a loopback TCP connection.
func pair(t *testing.T) (server, client net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	acc := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			acc <- nil
			return
		}
		acc <- c
	}()
	client, err = net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server = <-acc
	if server == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() { server.Close(); client.Close() })
	deadline := time.Now().Add(10 * time.Second)
	server.SetDeadline(deadline)
	client.SetDeadline(deadline)
	return server, client
}

func payload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

// ---------------------------------------------------------------------------
// TCP: 4-byte little-endian length, then the message.

func tcpFrame(msg []byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(msg))), msg...)
}

func TestTCPRoundTrip(t *testing.T) {
	sc, cc := pair(t)
	tc := NewTCP(sc)
	// 0 bytes, small, just over the 64 KiB read buffer, a few MB
	sizes := []int{0, 1, 300, 64<<10 + 1, 3 << 20}
	go func() {
		for _, n := range sizes {
			cc.Write(tcpFrame(payload(n)))
		}
	}()
	for _, n := range sizes {
		got, err := tc.Recv()
		if err != nil {
			t.Fatalf("Recv %d bytes: %v", n, err)
		}
		if !bytes.Equal(got, payload(n)) {
			t.Fatalf("Recv %d bytes: wrong content", n)
		}
	}
	r := bufio.NewReader(cc)
	for _, n := range sizes {
		go tc.Send(payload(n))
		var hdr [4]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			t.Fatal(err)
		}
		if got := binary.LittleEndian.Uint32(hdr[:]); got != uint32(n) {
			t.Fatalf("Send %d bytes: header says %d", n, got)
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(body, payload(n)) {
			t.Fatalf("Send %d bytes: wrong content", n)
		}
	}
}

func TestTCPMessagesInOneWrite(t *testing.T) {
	// several messages in a single TCP segment, and one split in two writes
	sc, cc := pair(t)
	tc := NewTCP(sc)
	go func() {
		cc.Write(append(append(tcpFrame([]byte("one")), tcpFrame([]byte("two"))...), tcpFrame([]byte("three"))[:5]...))
		time.Sleep(20 * time.Millisecond)
		cc.Write(tcpFrame([]byte("three"))[5:])
	}()
	for _, want := range []string{"one", "two", "three"} {
		got, err := tc.Recv()
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v; want %q", got, err, want)
		}
	}
}

func TestTCPRecvErrors(t *testing.T) {
	cases := map[string][]byte{
		"too large":        binary.LittleEndian.AppendUint32(nil, MaxMessage+1),
		"truncated body":   append(binary.LittleEndian.AppendUint32(nil, 10), "12345"...),
		"truncated header": {1, 0},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			sc, cc := pair(t)
			cc.Write(data)
			cc.Close()
			if _, err := NewTCP(sc).Recv(); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// ZMTP 3.0, NULL mechanism.

// zgreeting is a ZMTP 3.0 greeting: signature, version, mechanism, as-server, filler.
func zgreeting(major byte, mechanism string) []byte {
	g := make([]byte, 64)
	g[0], g[9] = 0xFF, 0x7F
	g[10], g[11] = major, 0
	copy(g[12:32], mechanism)
	return g
}

// zcommand encodes a command frame (flags 0x04, short size).
func zcommand(name string, props ...string) []byte {
	body := append([]byte{byte(len(name))}, name...)
	for i := 0; i+1 < len(props); i += 2 {
		body = append(body, byte(len(props[i])))
		body = append(body, props[i]...)
		body = binary.BigEndian.AppendUint32(body, uint32(len(props[i+1])))
		body = append(body, props[i+1]...)
	}
	return append([]byte{0x04, byte(len(body))}, body...)
}

// zframe encodes a message frame, short (flags 0x00/0x01) or long (0x02/0x03).
func zframe(body []byte, more bool) []byte {
	var flags byte
	if more {
		flags = 0x01
	}
	if len(body) > 255 {
		return append(binary.BigEndian.AppendUint64([]byte{flags | 0x02}, uint64(len(body))), body...)
	}
	return append([]byte{flags, byte(len(body))}, body...)
}

// zclient is the peer side of a ZMTP connection.
type zclient struct {
	c net.Conn
	r *bufio.Reader
}

// zconnect does the handshake as a socket of the given type and returns the
// server's connection and the client. It checks the server's greeting and READY.
func zconnect(t *testing.T, socketType, wantServerType string) (*zmtpConn, *zclient) {
	t.Helper()
	sc, cc := pair(t)
	cl := &zclient{c: cc, r: bufio.NewReader(cc)}
	go cc.Write(append(zgreeting(3, "NULL"), zcommand("READY", "Socket-Type", socketType)...))
	c, err := NewZMTP(sc)
	if err != nil {
		t.Fatalf("handshake as %s: %v", socketType, err)
	}
	z := c.(*zmtpConn)
	g := make([]byte, 64)
	if _, err := io.ReadFull(cl.r, g); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g, zgreeting(3, "NULL")) {
		t.Fatalf("server greeting % x", g)
	}
	want := zcommand("READY", "Socket-Type", wantServerType)
	got := make([]byte, len(want))
	if _, err := io.ReadFull(cl.r, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("server READY\n got % x\nwant % x", got, want)
	}
	return z, cl
}

// readFrame reads one frame on the client side.
func (cl *zclient) readFrame(t *testing.T) (flags byte, body []byte) {
	t.Helper()
	flags, err := cl.r.ReadByte()
	if err != nil {
		t.Fatal(err)
	}
	var n uint64
	if flags&0x02 != 0 {
		var b [8]byte
		if _, err := io.ReadFull(cl.r, b[:]); err != nil {
			t.Fatal(err)
		}
		n = binary.BigEndian.Uint64(b[:])
	} else {
		b, err := cl.r.ReadByte()
		if err != nil {
			t.Fatal(err)
		}
		n = uint64(b)
	}
	body = make([]byte, n)
	if _, err := io.ReadFull(cl.r, body); err != nil {
		t.Fatal(err)
	}
	return flags, body
}

func TestZMTPHandshake(t *testing.T) {
	for _, c := range []struct {
		peer, server string
		envelope     bool
	}{{"REQ", "REP", true}, {"DEALER", "ROUTER", false}, {"PAIR", "PAIR", false}} {
		t.Run(c.peer, func(t *testing.T) {
			z, _ := zconnect(t, c.peer, c.server)
			if z.envelope != c.envelope {
				t.Errorf("envelope %v, want %v", z.envelope, c.envelope)
			}
		})
	}
}

func TestZMTPHandshakeErrors(t *testing.T) {
	ready := zcommand("READY", "Socket-Type", "PAIR")
	cases := map[string][]byte{
		"not ZeroMQ":         append([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"), make([]byte, 64)...),
		"version 2":          append(zgreeting(2, "NULL"), ready...),
		"mechanism PLAIN":    append(zgreeting(3, "PLAIN"), ready...),
		"message, not READY": append(zgreeting(3, "NULL"), zframe([]byte("hello"), false)...),
		"other command":      append(zgreeting(3, "NULL"), zcommand("PING")...),
		"ERROR command":      append(zgreeting(3, "NULL"), 0x04, 13, 5, 'E', 'R', 'R', 'O', 'R', 6, 'r', 'e', 'a', 's', 'o', 'n'),
		"socket type PUB":    append(zgreeting(3, "NULL"), zcommand("READY", "Socket-Type", "PUB")...),
		"no socket type":     append(zgreeting(3, "NULL"), zcommand("READY", "Identity", "")...),
		"malformed command":  append(zgreeting(3, "NULL"), 0x04, 2, 9, 'R'),
		"malformed property": append(zgreeting(3, "NULL"), 0x04, 9, 5, 'R', 'E', 'A', 'D', 'Y', 11, 'S', 'o'),
		"truncated greeting": zgreeting(3, "NULL")[:20],
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			sc, cc := pair(t)
			go func() {
				cc.Write(data)
				cc.(*net.TCPConn).CloseWrite()
				io.Copy(io.Discard, cc)
			}()
			if _, err := NewZMTP(sc); err == nil {
				t.Fatal("handshake succeeded")
			}
		})
	}
	// the reason of an ERROR command is reported
	sc, cc := pair(t)
	go cc.Write(cases["ERROR command"])
	if _, err := NewZMTP(sc); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Errorf("ERROR command: %v", err)
	}
}

func TestZMTPRoundTripREQ(t *testing.T) {
	z, cl := zconnect(t, "REQ", "REP")
	for _, n := range []int{0, 10, 255, 256, 300, 2 << 20} {
		msg := payload(n)
		// REQ: empty delimiter frame with MORE, then the message
		go cl.c.Write(append([]byte{0x01, 0x00}, zframe(msg, false)...))
		got, err := z.Recv()
		if err != nil || !bytes.Equal(got, msg) {
			t.Fatalf("Recv %d bytes: %v", n, err)
		}
		go z.Send(msg)
		if flags, body := cl.readFrame(t); flags != 0x01 || len(body) != 0 {
			t.Fatalf("Send %d bytes: delimiter flags %#x size %d", n, flags, len(body))
		}
		flags, body := cl.readFrame(t)
		wantLong := byte(0)
		if n > 255 {
			wantLong = 0x02
		}
		if flags != wantLong || !bytes.Equal(body, msg) {
			t.Fatalf("Send %d bytes: flags %#x, content equal %v", n, flags, bytes.Equal(body, msg))
		}
	}
}

func TestZMTPRoundTripPAIR(t *testing.T) {
	z, cl := zconnect(t, "PAIR", "PAIR")
	msg := payload(1000)
	go cl.c.Write(zframe(msg, false))
	if got, err := z.Recv(); err != nil || !bytes.Equal(got, msg) {
		t.Fatalf("Recv: %v", err)
	}
	go z.Send([]byte("ok"))
	if flags, body := cl.readFrame(t); flags != 0 || string(body) != "ok" {
		t.Fatalf("Send: flags %#x body %q", flags, body)
	}
}

func TestZMTPMultiFrame(t *testing.T) {
	z, cl := zconnect(t, "DEALER", "ROUTER")
	go cl.c.Write(append(append(zframe([]byte("ab"), true), zframe(payload(400), true)...), zframe([]byte("yz"), false)...))
	got, err := z.Recv()
	want := append(append([]byte("ab"), payload(400)...), "yz"...)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("Recv: %v, %d bytes", err, len(got))
	}
}

func TestZMTPPing(t *testing.T) {
	z, cl := zconnect(t, "PAIR", "PAIR")
	go cl.c.Write(append(zcommand("PING"), zframe([]byte("after ping"), false)...))
	got, err := z.Recv()
	if err != nil || string(got) != "after ping" {
		t.Fatalf("Recv: %q, %v", got, err)
	}
	flags, body := cl.readFrame(t)
	if flags != 0x04 || !bytes.Equal(body, append([]byte{4}, "PONG"...)) {
		t.Fatalf("answer to PING: flags %#x body %q", flags, body)
	}
}

func TestZMTPRecvErrors(t *testing.T) {
	t.Run("REQ without delimiter", func(t *testing.T) {
		z, cl := zconnect(t, "REQ", "REP")
		go cl.c.Write(zframe([]byte("no delimiter"), false))
		if _, err := z.Recv(); err == nil {
			t.Fatal("no error")
		}
	})
	t.Run("frame too large", func(t *testing.T) {
		z, cl := zconnect(t, "PAIR", "PAIR")
		go cl.c.Write(binary.BigEndian.AppendUint64([]byte{0x02}, MaxMessage+1))
		if _, err := z.Recv(); err == nil {
			t.Fatal("no error")
		}
	})
	t.Run("truncated frame", func(t *testing.T) {
		z, cl := zconnect(t, "PAIR", "PAIR")
		go func() { cl.c.Write([]byte{0x00, 10, 'a', 'b'}); cl.c.Close() }()
		if _, err := z.Recv(); err == nil {
			t.Fatal("no error")
		}
	})
}

func TestReadyCommandRoundTrip(t *testing.T) {
	name, props, err := parseCommand(readyCommand("REP"))
	if err != nil || name != "READY" || props["Socket-Type"] != "REP" {
		t.Fatal(name, props, err)
	}
}
