package wxf

import (
	"encoding/binary"
	"math"
)

// ElemType is the element type of a packed or numeric array. The byte value
// is the WXF type code: high 4 bits = kind (0 integer, 1 unsigned, 2 real,
// 3 complex), low 4 bits = log2 of the element size in bytes.
type ElemType byte

const (
	Integer8          ElemType = 0x00
	Integer16         ElemType = 0x01
	Integer32         ElemType = 0x02
	Integer64         ElemType = 0x03
	UnsignedInteger8  ElemType = 0x10
	UnsignedInteger16 ElemType = 0x11
	UnsignedInteger32 ElemType = 0x12
	UnsignedInteger64 ElemType = 0x13
	Real32            ElemType = 0x22
	Real64            ElemType = 0x23
	ComplexReal32     ElemType = 0x33
	ComplexReal64     ElemType = 0x34
)

// Size is the size in bytes of one element.
func (t ElemType) Size() int { return 1 << (t & 0x0F) }

// Kind returns 0 integer, 1 unsigned integer, 2 real, 3 complex.
func (t ElemType) Kind() int { return int(t >> 4) }

// Valid reports whether t is a known type code. Packed arrays do not allow
// unsigned types.
func (t ElemType) Valid(numeric bool) bool {
	switch t {
	case Integer8, Integer16, Integer32, Integer64, Real32, Real64, ComplexReal32, ComplexReal64:
		return true
	case UnsignedInteger8, UnsignedInteger16, UnsignedInteger32, UnsignedInteger64:
		return numeric
	}
	return false
}

// Name is the Wolfram Language name of the type ("Real64", "UnsignedInteger8"...).
func (t ElemType) Name() string {
	switch t {
	case Integer8:
		return "Integer8"
	case Integer16:
		return "Integer16"
	case Integer32:
		return "Integer32"
	case Integer64:
		return "Integer64"
	case UnsignedInteger8:
		return "UnsignedInteger8"
	case UnsignedInteger16:
		return "UnsignedInteger16"
	case UnsignedInteger32:
		return "UnsignedInteger32"
	case UnsignedInteger64:
		return "UnsignedInteger64"
	case Real32:
		return "Real32"
	case Real64:
		return "Real64"
	case ComplexReal32:
		return "ComplexReal32"
	case ComplexReal64:
		return "ComplexReal64"
	}
	return "Unknown"
}

// Array is a packed array (Numeric == false, WXF token 0xC1) or a
// NumericArray (Numeric == true, WXF token 0xC2). Data holds the elements
// in row-major order, little endian.
type Array struct {
	Numeric bool
	Type    ElemType
	Dims    []int
	Data    []byte
}

// Len is the total number of elements.
func (a *Array) Len() int {
	n := 1
	for _, d := range a.Dims {
		n *= d
	}
	return n
}

// Float64s returns the elements as float64 (real part for complex arrays
// is not supported: use Complex128s).
func (a *Array) Float64s() ([]float64, bool) {
	n := a.Len()
	out := make([]float64, n)
	switch a.Type {
	case Real64:
		for i := range out {
			out[i] = math.Float64frombits(binary.LittleEndian.Uint64(a.Data[8*i:]))
		}
	case Real32:
		for i := range out {
			out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(a.Data[4*i:])))
		}
	default:
		ints, ok := a.Int64s()
		if !ok {
			return nil, false
		}
		for i, v := range ints {
			out[i] = float64(v)
		}
	}
	return out, true
}

// Int64s returns the elements of an integer array as int64. UnsignedInteger64
// values above MaxInt64 make it fail.
func (a *Array) Int64s() ([]int64, bool) {
	n := a.Len()
	out := make([]int64, n)
	d := a.Data
	switch a.Type {
	case Integer8:
		for i := range out {
			out[i] = int64(int8(d[i]))
		}
	case Integer16:
		for i := range out {
			out[i] = int64(int16(binary.LittleEndian.Uint16(d[2*i:])))
		}
	case Integer32:
		for i := range out {
			out[i] = int64(int32(binary.LittleEndian.Uint32(d[4*i:])))
		}
	case Integer64:
		for i := range out {
			out[i] = int64(binary.LittleEndian.Uint64(d[8*i:]))
		}
	case UnsignedInteger8:
		for i := range out {
			out[i] = int64(d[i])
		}
	case UnsignedInteger16:
		for i := range out {
			out[i] = int64(binary.LittleEndian.Uint16(d[2*i:]))
		}
	case UnsignedInteger32:
		for i := range out {
			out[i] = int64(binary.LittleEndian.Uint32(d[4*i:]))
		}
	case UnsignedInteger64:
		for i := range out {
			u := binary.LittleEndian.Uint64(d[8*i:])
			if u > math.MaxInt64 {
				return nil, false
			}
			out[i] = int64(u)
		}
	default:
		return nil, false
	}
	return out, true
}

// Complex128s returns the elements of a complex array.
func (a *Array) Complex128s() ([]complex128, bool) {
	n := a.Len()
	out := make([]complex128, n)
	switch a.Type {
	case ComplexReal64:
		for i := range out {
			re := math.Float64frombits(binary.LittleEndian.Uint64(a.Data[16*i:]))
			im := math.Float64frombits(binary.LittleEndian.Uint64(a.Data[16*i+8:]))
			out[i] = complex(re, im)
		}
	case ComplexReal32:
		for i := range out {
			re := math.Float32frombits(binary.LittleEndian.Uint32(a.Data[8*i:]))
			im := math.Float32frombits(binary.LittleEndian.Uint32(a.Data[8*i+4:]))
			out[i] = complex(float64(re), float64(im))
		}
	default:
		return nil, false
	}
	return out, true
}

// PackedReal64 builds a packed array of Real64 with the given dimensions
// (nil dims = vector).
func PackedReal64(data []float64, dims ...int) *Array {
	if len(dims) == 0 {
		dims = []int{len(data)}
	}
	b := make([]byte, 8*len(data))
	for i, v := range data {
		binary.LittleEndian.PutUint64(b[8*i:], math.Float64bits(v))
	}
	return &Array{Type: Real64, Dims: dims, Data: b}
}

// PackedInt64 builds a packed integer array using the smallest integer type
// that holds every element, as the Wolfram Language does.
func PackedInt64(data []int64, dims ...int) *Array {
	if len(dims) == 0 {
		dims = []int{len(data)}
	}
	t := Integer8
	for _, v := range data {
		t = max(t, intType(v))
	}
	b := make([]byte, t.Size()*len(data))
	for i, v := range data {
		switch t {
		case Integer8:
			b[i] = byte(int8(v))
		case Integer16:
			binary.LittleEndian.PutUint16(b[2*i:], uint16(int16(v)))
		case Integer32:
			binary.LittleEndian.PutUint32(b[4*i:], uint32(int32(v)))
		default:
			binary.LittleEndian.PutUint64(b[8*i:], uint64(v))
		}
	}
	return &Array{Type: t, Dims: dims, Data: b}
}

// PackedComplex128 builds a packed array of ComplexReal64.
func PackedComplex128(data []complex128, dims ...int) *Array {
	if len(dims) == 0 {
		dims = []int{len(data)}
	}
	b := make([]byte, 16*len(data))
	for i, v := range data {
		binary.LittleEndian.PutUint64(b[16*i:], math.Float64bits(real(v)))
		binary.LittleEndian.PutUint64(b[16*i+8:], math.Float64bits(imag(v)))
	}
	return &Array{Type: ComplexReal64, Dims: dims, Data: b}
}

func intType(v int64) ElemType {
	switch {
	case v >= math.MinInt8 && v <= math.MaxInt8:
		return Integer8
	case v >= math.MinInt16 && v <= math.MaxInt16:
		return Integer16
	case v >= math.MinInt32 && v <= math.MaxInt32:
		return Integer32
	}
	return Integer64
}
