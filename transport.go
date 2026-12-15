package golink

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
)

// conn is a message-oriented connection: every Recv returns one whole
// request, every Send writes one whole response.
type conn interface {
	Recv() ([]byte, error)
	Send([]byte) error
	Close() error
}

// maxMessage bounds a single incoming message (1 GiB).
const maxMessage = 1 << 30

// readBufferSize is the size of the read buffer of a connection.
const readBufferSize = 64 << 10

// ---------------------------------------------------------------------------
// Plain TCP: every message is preceded by its length, 4 bytes little endian.

const lengthPrefixSize = 4

type tcpConn struct {
	c net.Conn
	r *bufio.Reader
}

func newTCPConn(c net.Conn) *tcpConn {
	return &tcpConn{c: c, r: bufio.NewReaderSize(c, readBufferSize)}
}

func (t *tcpConn) Recv() ([]byte, error) {
	var hdr [lengthPrefixSize]byte
	if _, err := io.ReadFull(t.r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	logf("tcp message: size=%d", n)
	if n > maxMessage {
		return nil, fmt.Errorf("golink: message of %d bytes exceeds the limit", n)
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(t.r, buf)
	return buf, err
}

func (t *tcpConn) Send(msg []byte) error {
	if len(msg) > maxMessage {
		return errors.New("golink: response too large")
	}
	out := make([]byte, lengthPrefixSize, lengthPrefixSize+len(msg))
	binary.LittleEndian.PutUint32(out, uint32(len(msg))) // #nosec G115 -- at most maxMessage (1 GiB), checked above
	_, err := t.c.Write(append(out, msg...))
	return err
}

func (t *tcpConn) Close() error { return t.c.Close() }

// ---------------------------------------------------------------------------
// Minimal ZMTP 3.0 server (ZeroMQ wire protocol, NULL security mechanism).
// It speaks to a single peer socket of type REQ (replying as REP) or PAIR.
// Spec: https://rfc.zeromq.org/spec/23/ (ZMTP 3.0) and 37 (ZMTP 3.1).

// Frame flags.
const (
	flagMore    = 0x01 // more frames of the same message follow
	flagLong    = 0x02 // the size takes 8 bytes instead of 1
	flagCommand = 0x04 // a command (READY, PING...), not message data
)

// maxShortFrame is the largest body of a frame with a 1-byte size; longer
// bodies have a size of longSizeLen bytes, big endian.
const (
	maxShortFrame = 255
	longSizeLen   = 8
)

// Socket types: the peer's (as announced in its READY) and the one GoLink
// answers with.
const (
	socketREQ    = "REQ"    // the peer sends a request, waits for the reply
	socketREP    = "REP"    //
	socketDEALER = "DEALER" // the peer sends requests without waiting
	socketROUTER = "ROUTER" //
	socketPAIR   = "PAIR"   // one to one, no envelope
)

// The greeting is 64 bytes: signature (bytes 0-9, 0xFF ... 0x7F), version
// (10 major, 11 minor), mechanism name padded with zeros (12-31), as-server
// flag (32) and filler.
const (
	greetingSize       = 64
	signatureFirst     = 0xFF
	signatureLast      = 0x7F
	signatureLastIndex = 9
	versionMajorIndex  = 10
	versionMinorIndex  = 11
	mechanismStart     = 12
	mechanismEnd       = 32

	zmtpMajor     = 3      // ZMTP 3.0
	zmtpMinor     = 0      //
	mechanismNULL = "NULL" // no security: the connection is local
)

// Commands and properties used in the handshake.
const (
	cmdReady       = "READY"
	cmdError       = "ERROR"
	cmdPing        = "PING"
	cmdPong        = "PONG"
	propSocketType = "Socket-Type"
	propReason     = "_reason" // key of the reason of an ERROR command
)

type zmtpConn struct {
	c        net.Conn
	r        *bufio.Reader
	envelope bool // REQ peer: messages are preceded by an empty delimiter frame
}

func greeting() []byte {
	g := make([]byte, greetingSize)
	g[0], g[signatureLastIndex] = signatureFirst, signatureLast
	g[versionMajorIndex], g[versionMinorIndex] = zmtpMajor, zmtpMinor
	copy(g[mechanismStart:mechanismEnd], mechanismNULL)
	// as-server = 0, rest filler
	return g
}

func newZMTPConn(c net.Conn) (*zmtpConn, error) {
	z := &zmtpConn{c: c, r: bufio.NewReaderSize(c, readBufferSize)}
	if _, err := c.Write(greeting()); err != nil {
		return nil, err
	}
	var peer [greetingSize]byte
	if _, err := io.ReadFull(z.r, peer[:]); err != nil {
		return nil, fmt.Errorf("zmtp greeting: %w", err)
	}
	if peer[0] != signatureFirst || peer[signatureLastIndex] != signatureLast {
		return nil, errors.New("zmtp: peer is not a ZeroMQ socket")
	}
	major, minor := peer[versionMajorIndex], peer[versionMinorIndex]
	logf("zmtp peer greeting: version %d.%d", major, minor)
	if major < zmtpMajor {
		return nil, fmt.Errorf("zmtp: unsupported peer version %d.%d", major, minor)
	}
	if mech := string(trimZero(peer[mechanismStart:mechanismEnd])); mech != mechanismNULL {
		return nil, fmt.Errorf("zmtp: unsupported security mechanism %q", mech)
	}
	// Handshake: read the peer's READY, then answer with a compatible type.
	flags, body, err := z.readFrame()
	if err != nil {
		return nil, err
	}
	if flags&flagCommand == 0 {
		return nil, errors.New("zmtp: expected READY command")
	}
	name, props, err := parseCommand(body)
	if err != nil {
		return nil, err
	}
	if name == cmdError {
		return nil, fmt.Errorf("zmtp: peer error %q", props[propReason])
	}
	if name != cmdReady {
		return nil, fmt.Errorf("zmtp: expected READY, got %s", name)
	}
	logf("zmtp peer READY: %v", props)
	var mine string
	switch props[propSocketType] {
	case socketREQ:
		mine, z.envelope = socketREP, true
	case socketDEALER:
		mine, z.envelope = socketROUTER, false
	case socketPAIR:
		mine = socketPAIR
	default:
		return nil, fmt.Errorf("zmtp: unsupported peer socket type %q", props[propSocketType])
	}
	if err := z.writeFrame(flagCommand, readyCommand(mine), false); err != nil {
		return nil, err
	}
	return z, nil
}

func trimZero(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}

// command encodes the body of a command frame: the name preceded by its length.
func command(name string) []byte {
	return append([]byte{byte(len(name))}, name...) // #nosec G115 -- a short constant name
}

func readyCommand(socketType string) []byte {
	b := command(cmdReady)
	b = append(b, byte(len(propSocketType))) // #nosec G115 -- a short constant name
	b = append(b, propSocketType...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(socketType))) // #nosec G115 -- a short constant name
	return append(b, socketType...)
}

func parseCommand(body []byte) (string, map[string]string, error) {
	if len(body) < 1 || int(body[0]) > len(body)-1 {
		return "", nil, errors.New("zmtp: malformed command")
	}
	name := string(body[1 : 1+body[0]])
	rest := body[1+body[0]:]
	props := map[string]string{}
	if name == cmdError {
		if len(rest) > 0 && int(rest[0]) <= len(rest)-1 {
			props[propReason] = string(rest[1 : 1+rest[0]])
		}
		return name, props, nil
	}
	for len(rest) > 0 {
		kl := int(rest[0])
		if kl+1+4 > len(rest) {
			return "", nil, errors.New("zmtp: malformed property")
		}
		k := string(rest[1 : 1+kl])
		vl := int(binary.BigEndian.Uint32(rest[1+kl:]))
		rest = rest[1+kl+4:]
		if vl > len(rest) {
			return "", nil, errors.New("zmtp: malformed property value")
		}
		props[k] = string(rest[:vl])
		rest = rest[vl:]
	}
	return name, props, nil
}

func (z *zmtpConn) readFrame() (byte, []byte, error) {
	flags, err := z.r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	var size uint64
	if flags&flagLong != 0 {
		var b [longSizeLen]byte
		if _, err := io.ReadFull(z.r, b[:]); err != nil {
			return 0, nil, err
		}
		size = binary.BigEndian.Uint64(b[:])
	} else {
		b, err := z.r.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		size = uint64(b)
	}
	if size > maxMessage {
		return 0, nil, fmt.Errorf("zmtp: frame of %d bytes exceeds the limit", size)
	}
	body := make([]byte, size)
	_, err = io.ReadFull(z.r, body)
	return flags, body, err
}

func (z *zmtpConn) writeFrame(flags byte, body []byte, more bool) error {
	_, err := z.c.Write(append(frameHeader(flags, len(body), more), body...))
	return err
}

// Recv returns the next message. Multi-frame messages are concatenated;
// commands (e.g. PING) are answered or ignored.
func (z *zmtpConn) Recv() ([]byte, error) {
	var frames [][]byte
	for {
		flags, body, err := z.readFrame()
		if err != nil {
			return nil, err
		}
		if flags&flagCommand != 0 {
			if name, _, err := parseCommand(body); err == nil && name == cmdPing {
				_ = z.writeFrame(flagCommand, command(cmdPong), false)
			}
			continue
		}
		frames = append(frames, body)
		logf("zmtp frame: flags=%#x size=%d", flags, len(body))
		if flags&flagMore == 0 {
			break
		}
	}
	if z.envelope {
		if len(frames) == 0 || len(frames[0]) != 0 {
			return nil, errors.New("zmtp: REQ message without delimiter")
		}
		frames = frames[1:]
	}
	if len(frames) == 1 {
		return frames[0], nil
	}
	var all []byte
	for _, f := range frames {
		all = append(all, f...)
	}
	return all, nil
}

func (z *zmtpConn) Send(msg []byte) error {
	var out []byte
	if z.envelope {
		out = append(out, flagMore, 0) // empty delimiter frame
	}
	out = append(out, frameHeader(0, len(msg), false)...)
	_, err := z.c.Write(append(out, msg...))
	return err
}

func frameHeader(flags byte, n int, more bool) []byte {
	if more {
		flags |= flagMore
	}
	if n > maxShortFrame {
		return binary.BigEndian.AppendUint64([]byte{flags | flagLong}, uint64(n))
	}
	return []byte{flags, byte(n)} // #nosec G115 -- n <= maxShortFrame, checked above
}

func (z *zmtpConn) Close() error { return z.c.Close() }
