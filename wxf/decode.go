package wxf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math"
)

// Limits protects the decoder against malicious or corrupted input.
type Limits struct {
	MaxDepth int   // maximum nesting depth of functions and associations
	MaxBytes int64 // maximum size of the (decompressed) payload
	MaxParts int   // maximum number of arguments, rules, or array elements of one node
}

// DefaultLimits are generous for normal use and still bounded.
var DefaultLimits = Limits{MaxDepth: 1024, MaxBytes: 1 << 30, MaxParts: 1 << 28}

// Deserialize decodes WXF data (compressed or not) with DefaultLimits.
func Deserialize(data []byte) (Expr, error) { return DeserializeWithLimits(data, DefaultLimits) }

// DeserializeWithLimits decodes WXF data with the given limits.
func DeserializeWithLimits(data []byte, lim Limits) (Expr, error) {
	switch {
	case bytes.HasPrefix(data, []byte("8:")):
		data = data[2:]
	case bytes.HasPrefix(data, []byte("8C:")):
		zr, err := zlib.NewReader(bytes.NewReader(data[3:]))
		if err != nil {
			return nil, errorf("compressed payload: %v", err)
		}
		body, err := io.ReadAll(io.LimitReader(zr, lim.MaxBytes+1))
		if err != nil {
			return nil, errorf("compressed payload: %v", err)
		}
		if int64(len(body)) > lim.MaxBytes {
			return nil, errorf("payload exceeds %d bytes", lim.MaxBytes)
		}
		data = body
	default:
		return nil, errorf("missing WXF header \"8:\"")
	}
	if int64(len(data)) > lim.MaxBytes {
		return nil, errorf("payload exceeds %d bytes", lim.MaxBytes)
	}
	d := decoder{buf: data, lim: lim}
	e, err := d.expr(0)
	if err != nil {
		return nil, err
	}
	if d.pos != len(d.buf) {
		return nil, errorf("%d trailing bytes after expression", len(d.buf)-d.pos)
	}
	return e, nil
}

type decoder struct {
	buf []byte
	pos int
	lim Limits
}

func (d *decoder) need(n int) error {
	if n < 0 || d.pos+n > len(d.buf) || d.pos+n < d.pos {
		return errorf("unexpected end of data at byte %d (need %d more)", d.pos, n)
	}
	return nil
}

func (d *decoder) byte() (byte, error) {
	if err := d.need(1); err != nil {
		return 0, err
	}
	c := d.buf[d.pos]
	d.pos++
	return c, nil
}

func (d *decoder) take(n int) ([]byte, error) {
	if err := d.need(n); err != nil {
		return nil, err
	}
	s := d.buf[d.pos : d.pos+n]
	d.pos += n
	return s, nil
}

// varint reads a WXF length; values must fit in an int and in the remaining
// data where relevant (checked by the caller).
func (d *decoder) varint() (int, error) {
	var n uint64
	for shift := uint(0); ; shift += 7 {
		if shift > 63 {
			return 0, errorf("varint too long at byte %d", d.pos)
		}
		c, err := d.byte()
		if err != nil {
			return 0, err
		}
		n |= uint64(c&0x7F) << shift
		if c&0x80 == 0 {
			break
		}
	}
	if n > math.MaxInt32*4 { // far beyond any sane length; avoids int overflow later
		return 0, errorf("length %d too large", n)
	}
	return int(n), nil
}

func (d *decoder) countedBytes() ([]byte, error) {
	n, err := d.varint()
	if err != nil {
		return nil, err
	}
	return d.take(n)
}

func (d *decoder) parts() (int, error) {
	n, err := d.varint()
	if err != nil {
		return 0, err
	}
	if n > d.lim.MaxParts {
		return 0, errorf("%d parts exceed the limit of %d", n, d.lim.MaxParts)
	}
	// every part needs at least one byte: reject counts the data cannot hold
	if n > len(d.buf)-d.pos {
		return 0, errorf("%d parts declared but only %d bytes left", n, len(d.buf)-d.pos)
	}
	return n, nil
}

func (d *decoder) expr(depth int) (Expr, error) {
	if depth > d.lim.MaxDepth {
		return nil, errorf("nesting deeper than %d", d.lim.MaxDepth)
	}
	tok, err := d.byte()
	if err != nil {
		return nil, err
	}
	switch tok {
	case tokInt8:
		c, err := d.byte()
		return Integer(fromInt8(c)), err
	case tokInt16:
		s, err := d.take(2)
		if err != nil {
			return nil, err
		}
		return Integer(fromInt16(binary.LittleEndian.Uint16(s))), nil
	case tokInt32:
		s, err := d.take(4)
		if err != nil {
			return nil, err
		}
		return Integer(fromInt32(binary.LittleEndian.Uint32(s))), nil
	case tokInt64:
		s, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return Integer(fromInt64(binary.LittleEndian.Uint64(s))), nil
	case tokReal64:
		s, err := d.take(8)
		if err != nil {
			return nil, err
		}
		return Real(math.Float64frombits(binary.LittleEndian.Uint64(s))), nil
	case tokBigInteger:
		s, err := d.countedBytes()
		return BigInteger(s), err
	case tokBigReal:
		s, err := d.countedBytes()
		return BigReal(s), err
	case tokString:
		s, err := d.countedBytes()
		return String(s), err
	case tokSymbol:
		s, err := d.countedBytes()
		return Symbol(s), err
	case tokBinary:
		s, err := d.countedBytes()
		if err != nil {
			return nil, err
		}
		return Binary(append([]byte(nil), s...)), nil
	case tokFunction:
		n, err := d.parts()
		if err != nil {
			return nil, err
		}
		head, err := d.expr(depth + 1)
		if err != nil {
			return nil, err
		}
		args := make([]Expr, n)
		for i := range args {
			if args[i], err = d.expr(depth + 1); err != nil {
				return nil, err
			}
		}
		return Function{Head: head, Args: args}, nil
	case tokAssociation:
		n, err := d.parts()
		if err != nil {
			return nil, err
		}
		a := make(Association, n)
		for i := range a {
			rt, err := d.byte()
			if err != nil {
				return nil, err
			}
			if rt != tokRule && rt != tokRuleDelayed {
				return nil, errorf("expected rule in association, found byte 0x%02x", rt)
			}
			k, err := d.expr(depth + 1)
			if err != nil {
				return nil, err
			}
			v, err := d.expr(depth + 1)
			if err != nil {
				return nil, err
			}
			a[i] = Rule{Key: k, Value: v, Delayed: rt == tokRuleDelayed}
		}
		return a, nil
	case tokPacked, tokNumeric:
		numeric := tok == tokNumeric
		t, err := d.byte()
		if err != nil {
			return nil, err
		}
		et := ElemType(t)
		if !et.Valid(numeric) {
			return nil, errorf("invalid array type 0x%02x", t)
		}
		rank, err := d.varint()
		if err != nil {
			return nil, err
		}
		if rank == 0 || rank > d.lim.MaxDepth {
			return nil, errorf("invalid array rank %d", rank)
		}
		dims := make([]int, rank)
		total, shape := 1, 1 // shape = product of the non-zero dimensions
		for i := range dims {
			if dims[i], err = d.varint(); err != nil {
				return nil, err
			}
			if dims[i] != 0 {
				if shape > d.lim.MaxParts/dims[i] {
					return nil, errorf("array has more than %d elements", d.lim.MaxParts)
				}
				shape *= dims[i]
			}
			total *= dims[i]
		}
		data, err := d.take(total * et.Size())
		if err != nil {
			return nil, err
		}
		return &Array{Numeric: numeric, Type: et, Dims: dims, Data: append([]byte(nil), data...)}, nil
	}
	return nil, errorf("unknown token 0x%02x at byte %d", tok, d.pos-1)
}
