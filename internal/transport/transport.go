// Package transport carries the messages between a GoLink program and the
// Wolfram Language side, over a local TCP connection: either with a 4-byte
// length prefix (NewTCP) or with the ZeroMQ wire protocol, ZMTP 3.0 (NewZMTP).
// It knows nothing of the content of the messages.
package transport

// Conn is a message-oriented connection: every Recv returns one whole
// request, every Send writes one whole response.
type Conn interface {
	Recv() ([]byte, error)
	Send([]byte) error
	Close() error
}

// MaxMessage bounds a single message (1 GiB).
const MaxMessage = 1 << 30

// readBufferSize is the size of the read buffer of a connection.
const readBufferSize = 64 << 10

// Logf receives the diagnostic messages of the transports; GoLink sets it to
// its log (-golink-log). By default they are discarded.
var Logf = func(format string, args ...any) {}
