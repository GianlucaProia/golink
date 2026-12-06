package wxf

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// InputForm renders e approximately as the Wolfram Language would print it
// with InputForm. It is meant for debugging and test messages.
func InputForm(e Expr) string {
	var sb strings.Builder
	writeExpr(&sb, e)
	return sb.String()
}

func formatReal(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	mant, exp, hasExp := strings.Cut(s, "e")
	if !strings.ContainsAny(mant, ".nI") { // nan, Inf have no dot
		mant += "."
	}
	if !hasExp {
		return mant
	}
	exp = strings.TrimPrefix(exp, "+")
	if e, err := strconv.Atoi(exp); err == nil {
		exp = strconv.Itoa(e)
	}
	return mant + "*^" + exp
}

func writeArgs(sb *strings.Builder, args []Expr) {
	for i, a := range args {
		if i > 0 {
			sb.WriteString(", ")
		}
		writeExpr(sb, a)
	}
}

func writeExpr(sb *strings.Builder, e Expr) {
	switch v := e.(type) {
	case Integer:
		sb.WriteString(strconv.FormatInt(int64(v), 10))
	case BigInteger:
		sb.WriteString(string(v))
	case Real:
		sb.WriteString(formatReal(float64(v)))
	case BigReal:
		sb.WriteString(string(v))
	case String:
		sb.WriteString(strconv.Quote(string(v)))
	case Symbol:
		sb.WriteString(string(v))
	case Binary:
		sb.WriteString(`ByteArray["` + base64.StdEncoding.EncodeToString(v) + `"]`)
	case Function:
		switch HeadName(v) {
		case "List":
			sb.WriteString("{")
			writeArgs(sb, v.Args)
			sb.WriteString("}")
			return
		case "Rule", "RuleDelayed":
			if len(v.Args) == 2 {
				writeExpr(sb, v.Args[0])
				if HeadName(v) == "Rule" {
					sb.WriteString(" -> ")
				} else {
					sb.WriteString(" :> ")
				}
				writeExpr(sb, v.Args[1])
				return
			}
		}
		writeExpr(sb, v.Head)
		sb.WriteString("[")
		writeArgs(sb, v.Args)
		sb.WriteString("]")
	case Association:
		sb.WriteString("<|")
		for i, r := range v {
			if i > 0 {
				sb.WriteString(", ")
			}
			writeExpr(sb, r.Key)
			if r.Delayed {
				sb.WriteString(" :> ")
			} else {
				sb.WriteString(" -> ")
			}
			writeExpr(sb, r.Value)
		}
		sb.WriteString("|>")
	case *Array:
		if v.Numeric {
			sb.WriteString("NumericArray[")
		}
		writeArray(sb, v)
		if v.Numeric {
			sb.WriteString(`, "` + v.Type.Name() + `"]`)
		}
	default:
		sb.WriteString("$Unknown")
	}
}

func writeArray(sb *strings.Builder, a *Array) {
	var elems []string
	switch a.Type.Kind() {
	case 3:
		cs, _ := a.Complex128s()
		for _, c := range cs {
			elems = append(elems, "Complex["+formatReal(real(c))+", "+formatReal(imag(c))+"]")
		}
	case 2:
		fs, _ := a.Float64s()
		for _, f := range fs {
			elems = append(elems, formatReal(f))
		}
	default:
		if is, ok := a.Int64s(); ok {
			for _, n := range is {
				elems = append(elems, strconv.FormatInt(n, 10))
			}
		}
	}
	var rec func(level, offset int) int
	rec = func(level, offset int) int {
		sb.WriteString("{")
		for i := 0; i < a.Dims[level]; i++ {
			if i > 0 {
				sb.WriteString(", ")
			}
			if level == len(a.Dims)-1 {
				if offset < len(elems) {
					sb.WriteString(elems[offset])
				}
				offset++
			} else {
				offset = rec(level+1, offset)
			}
		}
		sb.WriteString("}")
		return offset
	}
	rec(0, 0)
}
