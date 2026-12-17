package wxf

import (
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Marshal converts a Go value to a Wolfram Language expression.
//
//	nil, nil pointer         -> Null
//	bool                     -> True / False
//	signed/unsigned integers -> Integer (BigInteger beyond int64)
//	float32, float64         -> Real
//	complex64, complex128    -> Complex[re, im]
//	string                   -> String
//	[]byte                   -> ByteArray
//	*big.Int                 -> Integer or BigInteger
//	time.Time                -> DateObject (offset of the time zone in hours)
//	slices and arrays        -> packed array when elements are numeric and the
//	                            shape is rectangular, otherwise List
//	maps                     -> Association (keys sorted)
//	structs                  -> Association of exported fields; tag `wxf:"name,omitempty"`, `wxf:"-"` skips
//	error                    -> Failure["GoError", <|"Message" -> ...|>]
//	Expr values              -> unchanged
func Marshal(v any) (Expr, error) { return marshalValue(reflect.ValueOf(v)) }

// MarshalWXF is Marshal followed by Serialize.
func MarshalWXF(v any) ([]byte, error) {
	e, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	return Serialize(e)
}

var (
	exprType  = reflect.TypeOf((*Expr)(nil)).Elem()
	errorType = reflect.TypeOf((*error)(nil)).Elem()
	bigIntPtr = reflect.TypeOf((*big.Int)(nil))
)

// GoError builds the Failure expression used for Go errors.
func GoError(msg string) Expr {
	return Apply(SymFailure, String("GoError"), Association{{Key: String("Message"), Value: String(msg)}})
}

func marshalValue(v reflect.Value) (Expr, error) {
	if !v.IsValid() {
		return SymNull, nil
	}
	t := v.Type()
	if t.Implements(exprType) && !(t.Kind() == reflect.Pointer && v.IsNil()) {
		if e, ok := v.Interface().(Expr); ok {
			return e, nil
		}
	}
	if t == bigIntPtr {
		if v.IsNil() {
			return SymNull, nil
		}
		b := v.Interface().(*big.Int)
		if b.IsInt64() {
			return Integer(b.Int64()), nil
		}
		return BigInteger(b.String()), nil
	}
	if t == timeType && v.CanInterface() {
		return marshalTime(v.Interface().(time.Time)), nil
	}
	if t.Implements(errorType) && t.Kind() != reflect.Interface {
		if (t.Kind() == reflect.Pointer || t.Kind() == reflect.Interface) && v.IsNil() {
			return SymNull, nil
		}
		return GoError(v.Interface().(error).Error()), nil
	}
	switch t.Kind() {
	case reflect.Bool:
		if v.Bool() {
			return SymTrue, nil
		}
		return SymFalse, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return Integer(v.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := v.Uint()
		if u > math.MaxInt64 {
			return BigInteger(strconv.FormatUint(u, 10)), nil
		}
		return Integer(int64(u)), nil
	case reflect.Float32, reflect.Float64:
		return Real(v.Float()), nil
	case reflect.Complex64, reflect.Complex128:
		c := v.Complex()
		return Apply(SymComplex, Real(real(c)), Real(imag(c))), nil
	case reflect.String:
		return String(v.String()), nil
	case reflect.Pointer:
		if v.IsNil() {
			return SymNull, nil
		}
		return marshalValue(v.Elem())
	case reflect.Interface:
		if v.IsNil() {
			return SymNull, nil
		}
		return marshalValue(v.Elem())
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && v.IsNil() {
			return List(), nil
		}
		if t.Elem().Kind() == reflect.Uint8 {
			b := make([]byte, v.Len())
			reflect.Copy(reflect.ValueOf(b), v)
			return Binary(b), nil
		}
		if a := packSlice(v); a != nil {
			return a, nil
		}
		args := make([]Expr, v.Len())
		for i := range args {
			e, err := marshalValue(v.Index(i))
			if err != nil {
				return nil, err
			}
			args[i] = e
		}
		return List(args...), nil
	case reflect.Map:
		if v.IsNil() {
			return Association{}, nil
		}
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keyLess(keys[i], keys[j]) })
		a := make(Association, 0, len(keys))
		for _, k := range keys {
			ke, err := marshalValue(k)
			if err != nil {
				return nil, err
			}
			ve, err := marshalValue(v.MapIndex(k))
			if err != nil {
				return nil, err
			}
			a = append(a, Rule{Key: ke, Value: ve})
		}
		return a, nil
	case reflect.Struct:
		a := Association{}
		for _, f := range structFields(t) {
			fv := v.FieldByIndex(f.index)
			if f.omitEmpty && fv.IsZero() {
				continue
			}
			e, err := marshalValue(fv)
			if err != nil {
				return nil, err
			}
			a = append(a, Rule{Key: String(f.name), Value: e})
		}
		return a, nil
	}
	return nil, errorf("cannot marshal Go type %s", t)
}

func keyLess(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.String:
		return a.String() < b.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() < b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return a.Uint() < b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() < b.Float()
	}
	return a.String() < b.String()
}

// packSlice returns a packed array for rectangular slices of numbers, or nil.
func packSlice(v reflect.Value) *Array {
	var dims []int
	t := v.Type()
	for t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		t = t.Elem()
	}
	kind := t.Kind()
	numeric := (kind >= reflect.Int && kind <= reflect.Uint64) || kind == reflect.Float32 || kind == reflect.Float64 ||
		kind == reflect.Complex64 || kind == reflect.Complex128
	if !numeric {
		return nil
	}
	// shape from the first element at each level, then check rectangularity while flattening
	for w := v; w.Kind() == reflect.Slice || w.Kind() == reflect.Array; {
		dims = append(dims, w.Len())
		if w.Len() == 0 {
			break
		}
		w = w.Index(0)
	}
	if len(dims) == 0 || dims[len(dims)-1] == 0 && len(dims) == 1 {
		// empty vector: Wolfram has no empty packed array, use {}
		return nil
	}
	var ints []int64
	var floats []float64
	var cplx []complex128
	var flatten func(w reflect.Value, level int) bool
	flatten = func(w reflect.Value, level int) bool {
		if level == len(dims) {
			switch {
			case w.CanInt():
				ints = append(ints, w.Int())
			case w.CanUint():
				if w.Uint() > math.MaxInt64 {
					return false
				}
				ints = append(ints, int64(w.Uint())) // #nosec G115 -- checked against MaxInt64 above
			case w.CanFloat():
				floats = append(floats, w.Float())
			case w.CanComplex():
				cplx = append(cplx, w.Complex())
			}
			return true
		}
		if (w.Kind() != reflect.Slice && w.Kind() != reflect.Array) || w.Len() != dims[level] {
			return false
		}
		for i := 0; i < w.Len(); i++ {
			if !flatten(w.Index(i), level+1) {
				return false
			}
		}
		return true
	}
	for _, d := range dims {
		if d == 0 {
			return nil
		}
	}
	if !flatten(v, 0) {
		return nil
	}
	switch {
	case cplx != nil:
		return PackedComplex128(cplx, dims...)
	case floats != nil:
		return PackedReal64(floats, dims...)
	default:
		return PackedInt64(ints, dims...)
	}
}

type fieldInfo struct {
	name      string
	index     []int
	omitEmpty bool
}

func structFields(t reflect.Type) []fieldInfo {
	var out []fieldInfo
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("wxf")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" {
			name = f.Name
		}
		out = append(out, fieldInfo{name: name, index: f.Index, omitEmpty: strings.Contains(opts, "omitempty")})
	}
	return out
}
