package wxf

import (
	"math"
	"reflect"
	"time"

	// The IANA time zone database, embedded in the program: a DateObject
	// with TimeZone -> "Europe/Rome" must work on machines without the
	// database, such as Windows without Go installed.
	_ "time/tzdata"
)

var timeType = reflect.TypeOf(time.Time{})

// marshalTime turns t into
//
//	DateObject[{y, m, d, h, min, s}, "Instant", "Gregorian", offset]
//
// with the seconds as a Real (fractions included) and the time zone as the
// offset from UTC in hours, as the Wolfram Language writes it.
func marshalTime(t time.Time) Expr {
	_, off := t.Zone()
	sec := float64(t.Second()) + float64(t.Nanosecond())/1e9
	return Apply(SymDateObject,
		List(Integer(t.Year()), Integer(t.Month()), Integer(t.Day()),
			Integer(t.Hour()), Integer(t.Minute()), Real(sec)),
		String("Instant"), String("Gregorian"), Real(float64(off)/3600))
}

// unmarshalTime reads a DateObject. The date list may be shorter than six
// elements (DateObject[{2026, 12}] is December 2026): the missing parts are
// the start of the period. The time zone can be an offset in hours, an IANA
// name ("Europe/Rome") or absent/Automatic/None, which mean the local zone.
// Only the Gregorian calendar is accepted.
func unmarshalTime(e Expr) (time.Time, bool) {
	fn, ok := e.(Function)
	if !ok || fn.Head != SymDateObject || len(fn.Args) == 0 {
		return time.Time{}, false
	}
	elems, err := listElements(fn.Args[0])
	if err != nil || len(elems) == 0 || len(elems) > 6 {
		return time.Time{}, false
	}
	parts := [6]float64{0, 1, 1, 0, 0, 0}
	for i, el := range elems {
		f, ok := realValue(el)
		if !ok {
			return time.Time{}, false
		}
		parts[i] = f
	}
	if len(fn.Args) > 2 {
		if c, ok := fn.Args[2].(String); ok && c != "Gregorian" {
			return time.Time{}, false
		}
	}
	loc := time.Local
	if len(fn.Args) > 3 {
		switch z := fn.Args[3].(type) {
		case String:
			l, err := time.LoadLocation(string(z))
			if err != nil {
				return time.Time{}, false
			}
			loc = l
		default:
			if h, ok := realValue(z); ok {
				off := int(math.Round(h * 3600))
				if off == 0 {
					loc = time.UTC
				} else {
					loc = time.FixedZone("", off)
				}
			}
		}
	}
	for _, p := range parts[:5] {
		if p != math.Trunc(p) || math.Abs(p) > 1e9 {
			return time.Time{}, false
		}
	}
	whole, frac := math.Modf(parts[5])
	if math.Abs(whole) > 1e9 {
		return time.Time{}, false
	}
	ns := int(math.Round(frac * 1e9))
	return time.Date(int(parts[0]), time.Month(parts[1]), int(parts[2]),
		int(parts[3]), int(parts[4]), int(whole), ns, loc), true
}
