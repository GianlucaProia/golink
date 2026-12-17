package wxf

import (
	"errors"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Unmarshal stores the expression e in the value pointed to by out.
// Conversions are the inverse of Marshal. When out points to an interface
// (for example *any), natural Go types are used: Integer -> int64,
// Real -> float64, String -> string, True/False -> bool, Null -> nil,
// List -> []any, Association with string keys -> map[string]any,
// packed vectors -> []int64, []float64 or []complex128.
// A DateObject converts to time.Time (see unmarshalTime); with an interface
// target it stays a DateObject expression.
func Unmarshal(e Expr, out any) error {
	v := reflect.ValueOf(out)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return errorf("Unmarshal needs a non-nil pointer, got %T", out)
	}
	return unmarshalInto(e, v.Elem())
}

// UnmarshalWXF is Deserialize followed by Unmarshal.
func UnmarshalWXF(data []byte, out any) error {
	e, err := Deserialize(data)
	if err != nil {
		return err
	}
	return Unmarshal(e, out)
}

// maxQuoted is the length, in bytes, of the longest value quoted in full in a
// conversion error; longer values are cut and end with "...".
const maxQuoted = 60

func typeErr(e Expr, t reflect.Type) error {
	return errorf("cannot convert %s to Go type %s", shorten(InputForm(e), maxQuoted), t)
}

// shorten cuts s to at most n bytes plus "...", at the start of a character,
// so that the result is still valid UTF-8.
func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}

// parseBigReal turns "3.14159`20." or "1.5`20.*^30" into a float64.
func parseBigReal(s string) (float64, error) {
	mant, rest, _ := strings.Cut(s, "`")
	exp := 0
	if i := strings.Index(rest, "*^"); i >= 0 {
		e, err := strconv.Atoi(rest[i+2:])
		if err != nil {
			return 0, err
		}
		exp = e
	} else if i := strings.Index(mant, "*^"); i >= 0 {
		e, err := strconv.Atoi(mant[i+2:])
		if err != nil {
			return 0, err
		}
		exp, mant = e, mant[:i]
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(mant, "."), 64)
	if err != nil {
		return 0, err
	}
	return f * math.Pow(10, float64(exp)), nil
}

// realValue extracts a float from numeric expressions.
func realValue(e Expr) (float64, bool) {
	switch x := e.(type) {
	case Real:
		return float64(x), true
	case Integer:
		return float64(x), true
	case BigInteger:
		f, _, err := big.ParseFloat(string(x), 10, 64, big.ToNearestEven)
		if err != nil {
			return 0, false
		}
		r, _ := f.Float64()
		return r, true
	case BigReal:
		f, err := parseBigReal(string(x))
		return f, err == nil
	case Function:
		if HeadName(x) == "Rational" && len(x.Args) == 2 {
			n, ok1 := realValue(x.Args[0])
			d, ok2 := realValue(x.Args[1])
			return n / d, ok1 && ok2
		}
	}
	return 0, false
}

func unmarshalInto(e Expr, v reflect.Value) error {
	t := v.Type()
	if t == exprType {
		v.Set(reflect.ValueOf(&e).Elem())
		return nil
	}
	if t == bigIntPtr.Elem() { // big.Int
		var s string
		switch x := e.(type) {
		case Integer:
			s = strconv.FormatInt(int64(x), 10)
		case BigInteger:
			s = string(x)
		default:
			return typeErr(e, t)
		}
		b, ok := new(big.Int).SetString(s, 10)
		if !ok {
			return typeErr(e, t)
		}
		v.Set(reflect.ValueOf(*b))
		return nil
	}
	if t == timeType {
		tm, ok := unmarshalTime(e)
		if !ok {
			return typeErr(e, t)
		}
		v.Set(reflect.ValueOf(tm))
		return nil
	}
	switch t.Kind() {
	case reflect.Pointer:
		if s, ok := e.(Symbol); ok && s == SymNull {
			v.Set(reflect.Zero(t))
			return nil
		}
		if v.IsNil() {
			v.Set(reflect.New(t.Elem()))
		}
		return unmarshalInto(e, v.Elem())
	case reflect.Interface:
		if t == errorType {
			if e == SymNull {
				v.Set(reflect.Zero(t))
				return nil
			}
			if fn, ok := e.(Function); ok && HeadName(fn) == "Failure" {
				msg := InputForm(fn)
				if len(fn.Args) == 2 {
					if a, ok := fn.Args[1].(Association); ok {
						for _, r := range a {
							if k, ok := r.Key.(String); ok && k == "Message" {
								if m, ok := r.Value.(String); ok {
									msg = string(m)
								}
							}
						}
					}
				}
				v.Set(reflect.ValueOf(errors.New(msg)))
				return nil
			}
			return typeErr(e, t)
		}
		if t.NumMethod() != 0 {
			return typeErr(e, t)
		}
		nat, err := natural(e)
		if err != nil {
			return err
		}
		if nat == nil {
			v.Set(reflect.Zero(t))
		} else {
			v.Set(reflect.ValueOf(nat))
		}
		return nil
	case reflect.Bool:
		switch e {
		case SymTrue:
			v.SetBool(true)
		case SymFalse:
			v.SetBool(false)
		default:
			return typeErr(e, t)
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, ok := e.(Integer)
		if !ok || v.OverflowInt(int64(i)) {
			return typeErr(e, t)
		}
		v.SetInt(int64(i))
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		var u uint64
		switch x := e.(type) {
		case Integer:
			if x < 0 {
				return typeErr(e, t)
			}
			u = uint64(x)
		case BigInteger:
			p, err := strconv.ParseUint(string(x), 10, 64)
			if err != nil {
				return typeErr(e, t)
			}
			u = p
		default:
			return typeErr(e, t)
		}
		if v.OverflowUint(u) {
			return typeErr(e, t)
		}
		v.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		f, ok := realValue(e)
		if !ok {
			return typeErr(e, t)
		}
		v.SetFloat(f)
		return nil
	case reflect.Complex64, reflect.Complex128:
		if f, ok := realValue(e); ok {
			v.SetComplex(complex(f, 0))
			return nil
		}
		if fn, ok := e.(Function); ok && HeadName(fn) == "Complex" && len(fn.Args) == 2 {
			re, ok1 := realValue(fn.Args[0])
			im, ok2 := realValue(fn.Args[1])
			if ok1 && ok2 {
				v.SetComplex(complex(re, im))
				return nil
			}
		}
		return typeErr(e, t)
	case reflect.String:
		switch x := e.(type) {
		case String:
			v.SetString(string(x))
		case Symbol:
			v.SetString(string(x))
		default:
			return typeErr(e, t)
		}
		return nil
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			if b, ok := e.(Binary); ok {
				if t.Kind() == reflect.Slice {
					v.SetBytes(append([]byte(nil), b...))
				} else if len(b) == t.Len() {
					reflect.Copy(v, reflect.ValueOf([]byte(b)))
				} else {
					return typeErr(e, t)
				}
				return nil
			}
		}
		elems, err := listElements(e)
		if err != nil {
			return typeErr(e, t)
		}
		if t.Kind() == reflect.Array {
			if len(elems) != t.Len() {
				return typeErr(e, t)
			}
		} else {
			v.Set(reflect.MakeSlice(t, len(elems), len(elems)))
		}
		for i, el := range elems {
			if err := unmarshalInto(el, v.Index(i)); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		a, ok := e.(Association)
		if !ok {
			return typeErr(e, t)
		}
		m := reflect.MakeMapWithSize(t, len(a))
		for _, r := range a {
			k := reflect.New(t.Key()).Elem()
			if err := unmarshalInto(r.Key, k); err != nil {
				return err
			}
			val := reflect.New(t.Elem()).Elem()
			if err := unmarshalInto(r.Value, val); err != nil {
				return err
			}
			m.SetMapIndex(k, val)
		}
		v.Set(m)
		return nil
	case reflect.Struct:
		a, ok := e.(Association)
		if !ok {
			return typeErr(e, t)
		}
		fields := structFields(t)
		for _, r := range a {
			key, ok := r.Key.(String)
			if !ok {
				continue
			}
			for _, f := range fields {
				if f.name == string(key) || strings.EqualFold(f.name, string(key)) {
					if err := unmarshalInto(r.Value, v.FieldByIndex(f.index)); err != nil {
						return err
					}
					break
				}
			}
		}
		return nil
	}
	return typeErr(e, t)
}

// listElements returns the parts of a List or the rows/elements of an Array.
func listElements(e Expr) ([]Expr, error) {
	switch x := e.(type) {
	case Function:
		if HeadName(x) == "List" {
			return x.Args, nil
		}
	case *Array:
		return arrayRows(x), nil
	}
	return nil, errorf("not a list")
}

// arrayRows splits an array along its first dimension: scalars for vectors,
// sub-arrays otherwise.
func arrayRows(a *Array) []Expr {
	n := a.Dims[0]
	out := make([]Expr, n)
	if len(a.Dims) == 1 {
		switch a.Type.Kind() {
		case 3:
			cs, _ := a.Complex128s()
			for i, c := range cs {
				out[i] = Apply(SymComplex, Real(real(c)), Real(imag(c)))
			}
		case 2:
			fs, _ := a.Float64s()
			for i, f := range fs {
				out[i] = Real(f)
			}
		default:
			is, ok := a.Int64s()
			if !ok { // UnsignedInteger64 beyond int64
				for i := range out {
					out[i] = BigInteger(strconv.FormatUint(leUint64(a.Data[8*i:]), 10))
				}
				return out
			}
			for i, x := range is {
				out[i] = Integer(x)
			}
		}
		return out
	}
	rowLen := a.Len() / n * a.Type.Size()
	for i := range out {
		out[i] = &Array{Numeric: a.Numeric, Type: a.Type, Dims: a.Dims[1:],
			Data: a.Data[i*rowLen : (i+1)*rowLen]}
	}
	return out
}

func leUint64(b []byte) uint64 {
	var u uint64
	for i := 7; i >= 0; i-- {
		u = u<<8 | uint64(b[i])
	}
	return u
}

// natural converts an expression to plain Go values (see Unmarshal).
func natural(e Expr) (any, error) {
	switch x := e.(type) {
	case Integer:
		return int64(x), nil
	case BigInteger:
		b, ok := new(big.Int).SetString(string(x), 10)
		if !ok {
			return nil, typeErr(e, reflect.TypeOf(b))
		}
		return b, nil
	case Real:
		return float64(x), nil
	case BigReal:
		return parseBigReal(string(x))
	case String:
		return string(x), nil
	case Binary:
		return []byte(x), nil
	case Symbol:
		switch x {
		case SymTrue:
			return true, nil
		case SymFalse:
			return false, nil
		case SymNull:
			return nil, nil
		}
		return x, nil
	case *Array:
		if len(x.Dims) == 1 {
			switch x.Type.Kind() {
			case 3:
				c, _ := x.Complex128s()
				return c, nil
			case 2:
				f, _ := x.Float64s()
				return f, nil
			default:
				if i, ok := x.Int64s(); ok {
					return i, nil
				}
			}
		}
		rows := arrayRows(x)
		out := make([]any, len(rows))
		for i, r := range rows {
			n, err := natural(r)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case Function:
		switch HeadName(x) {
		case "List":
			out := make([]any, len(x.Args))
			for i, a := range x.Args {
				n, err := natural(a)
				if err != nil {
					return nil, err
				}
				out[i] = n
			}
			return out, nil
		case "Complex":
			if len(x.Args) == 2 {
				re, ok1 := realValue(x.Args[0])
				im, ok2 := realValue(x.Args[1])
				if ok1 && ok2 {
					return complex(re, im), nil
				}
			}
		case "Rational":
			if f, ok := realValue(x); ok {
				return f, nil
			}
		}
		return x, nil // other expressions stay symbolic
	case Association:
		m := make(map[string]any, len(x))
		for _, r := range x {
			k, ok := r.Key.(String)
			key := string(k)
			if !ok {
				key = InputForm(r.Key)
			}
			n, err := natural(r.Value)
			if err != nil {
				return nil, err
			}
			m[key] = n
		}
		return m, nil
	}
	return nil, errorf("unknown expression %T", e)
}
