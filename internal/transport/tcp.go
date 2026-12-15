package transport

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
)

// Plain TCP: every message is preceded by its length, 4 bytes little endian.

const lengthPrefixSize = 4

type tcpConn struct {
	c net.Conn
	r *bufio.Reader
}

// NewTCP returns a connection whose messages are preceded by their length.
func NewTCP(c net.Conn) Conn {
	return &tcpConn{c: c, r: bufio.NewReaderSize(c, readBufferSize)}
}

func (t *tcpConn) Recv() ([]byte, error) {
	var hdr [lengthPrefixSize]byte
	if _, err := io.ReadFull(t.r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	Logf("tcp message: size=%d", n)
	if n > MaxMessage {
		return nil, fmt.Errorf("golink: message of %d bytes exceeds the limit", n)
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(t.r, buf)
	return buf, err
}

func (t *tcpConn) Send(msg []byte) error {
	if len(msg) > MaxMessage {
		return errors.New("golink: response too large")
	}
	out := make([]byte, lengthPrefixSize, lengthPrefixSize+len(msg))
	binary.LittleEndian.PutUint32(out, uint32(len(msg))) // #nosec G115 -- at most MaxMessage (1 GiB), checked above
	_, err := t.c.Write(append(out, msg...))
	return err
}

func (t *tcpConn) Close() error { return t.c.Close() }
