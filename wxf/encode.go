package wxf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"math"
)

// WXF token bytes.
const (
	tokFunction    = 'f'
	tokSymbol      = 's'
	tokString      = 'S'
	tokBinary      = 'B'
	tokInt8        = 'C'
	tokInt16       = 'j'
	tokInt32       = 'i'
	tokInt64       = 'L'
	tokReal64      = 'r'
	tokBigInteger  = 'I'
	tokBigReal     = 'R'
	tokPacked      = 0xC1
	tokNumeric     = 0xC2
	tokAssociation = 'A'
	tokRule        = '-'
	tokRuleDelayed = ':'
)

// Serialize encodes e as WXF, with the uncompressed header "8:".
func Serialize(e Expr) ([]byte, error) {
	b := []byte{'8', ':'}
	return appendExpr(b, e)
}

// SerializeCompressed encodes e as compressed WXF (header "8C:", zlib body),
// the equivalent of BinarySerialize[e, PerformanceGoal -> "Size"].
func SerializeCompressed(e Expr) ([]byte, error) {
	body, err := appendExpr(nil, e)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("8C:")
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(body); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// AppendVarint appends n with the WXF variable-length encoding: 7 bits per
// byte, least significant group first, high bit set on all bytes but the last.
func AppendVarint(b []byte, n uint64) []byte {
	for n >= 0x80 {
		b = append(b, byte(n)|0x80)
		n >>= 7
	}
	return append(b, byte(n))
}

// appendInteger writes v with the smallest integer token that holds it.
func appendInteger(b []byte, v int64) []byte {
	switch intType(v) {
	case Integer8:
		return append(b, tokInt8, toInt8(v))
	case Integer16:
		return binary.LittleEndian.AppendUint16(append(b, tokInt16), toInt16(v))
	case Integer32:
		return binary.LittleEndian.AppendUint32(append(b, tokInt32), toInt32(v))
	}
	return binary.LittleEndian.AppendUint64(append(b, tokInt64), toInt64(v))
}

func appendBytesTok(b []byte, tok byte, s []byte) []byte {
	b = append(b, tok)
	b = AppendVarint(b, uint64(len(s)))
	return append(b, s...)
}

func appendExpr(b []byte, e Expr) ([]byte, error) {
	switch v := e.(type) {
	case Integer:
		return appendInteger(b, int64(v)), nil
	case BigInteger:
		return appendBytesTok(b, tokBigInteger, []byte(v)), nil
	case Real:
		return binary.LittleEndian.AppendUint64(append(b, tokReal64), math.Float64bits(float64(v))), nil
	case BigReal:
		return appendBytesTok(b, tokBigReal, []byte(v)), nil
	case String:
		return appendBytesTok(b, tokString, []byte(v)), nil
	case Symbol:
		return appendBytesTok(b, tokSymbol, []byte(v)), nil
	case Binary:
		return appendBytesTok(b, tokBinary, v), nil
	case Function:
		if v.Head == nil {
			return nil, errorf("function with nil head")
		}
		b = append(b, tokFunction)
		b = AppendVarint(b, uint64(len(v.Args)))
		var err error
		if b, err = appendExpr(b, v.Head); err != nil {
			return nil, err
		}
		for _, a := range v.Args {
			if b, err = appendExpr(b, a); err != nil {
				return nil, err
			}
		}
		return b, nil
	case Association:
		b = append(b, tokAssociation)
		b = AppendVarint(b, uint64(len(v)))
		var err error
		for _, r := range v {
			if r.Delayed {
				b = append(b, tokRuleDelayed)
			} else {
				b = append(b, tokRule)
			}
			if b, err = appendExpr(b, r.Key); err != nil {
				return nil, err
			}
			if b, err = appendExpr(b, r.Value); err != nil {
				return nil, err
			}
		}
		return b, nil
	case *Array:
		if v == nil {
			return nil, errorf("nil array")
		}
		if !v.Type.Valid(v.Numeric) {
			return nil, errorf("invalid array type 0x%02x", byte(v.Type))
		}
		if len(v.Dims) == 0 {
			return nil, errorf("array with rank 0")
		}
		if want := v.Len() * v.Type.Size(); want != len(v.Data) {
			return nil, errorf("array data has %d bytes, dimensions require %d", len(v.Data), want)
		}
		if v.Numeric {
			b = append(b, tokNumeric)
		} else {
			b = append(b, tokPacked)
		}
		b = append(b, byte(v.Type))
		b = AppendVarint(b, uint64(len(v.Dims)))
		for _, d := range v.Dims {
			b = AppendVarint(b, uint64(d)) // #nosec G115 -- dimensions are never negative
		}
		return append(b, v.Data...), nil
	case nil:
		return nil, errorf("nil expression")
	}
	return nil, errorf("unsupported expression type %T", e)
}
