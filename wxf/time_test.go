package wxf

import (
	"strings"
	"testing"
	"time"
)

func date(list Expr, rest ...Expr) Expr {
	return Apply(SymDateObject, append([]Expr{list}, rest...)...)
}

func TestUnmarshalTime(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		e    Expr
		want time.Time
	}{
		{"instant with offset",
			date(List(Integer(2026), Integer(12), Integer(17), Integer(11), Integer(8), Real(30.25)),
				String("Instant"), String("Gregorian"), Real(1)),
			time.Date(2026, 12, 17, 11, 8, 30, 250_000_000, time.FixedZone("", 3600))},
		{"day, offset 0",
			date(List(Integer(2026), Integer(12), Integer(17)), String("Day"), String("Gregorian"), Real(0)),
			time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)},
		{"negative half-hour offset",
			date(List(Integer(2026), Integer(1), Integer(2), Integer(3), Integer(4), Integer(5)),
				String("Instant"), String("Gregorian"), Real(-3.5)),
			time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("", -12600))},
		{"IANA zone",
			date(List(Integer(2026), Integer(7), Integer(1), Integer(12), Integer(0), Integer(0)),
				String("Instant"), String("Gregorian"), String("Europe/Rome")),
			time.Date(2026, 7, 1, 12, 0, 0, 0, rome)},
		{"month only, local zone",
			date(List(Integer(2026), Integer(12))),
			time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)},
		{"packed date list",
			date(PackedInt64([]int64{2025, 3, 4}), String("Day"), String("Gregorian"), Integer(2)),
			time.Date(2025, 3, 4, 0, 0, 0, 0, time.FixedZone("", 7200))},
	}
	for _, c := range cases {
		var got time.Time
		if err := Unmarshal(c.e, &got); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !got.Equal(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		_, o1 := got.Zone()
		_, o2 := c.want.Zone()
		if o1 != o2 {
			t.Errorf("%s: offset %d, want %d", c.name, o1, o2)
		}
	}
}

func TestUnmarshalTimeErrors(t *testing.T) {
	bad := []Expr{
		String("2026-12-17"),
		date(List()),
		date(List(Integer(2026), Real(1.5))),
		date(List(String("x"))),
		date(List(Integer(2026)), String("Day"), String("Julian"), Real(0)),
		date(List(Integer(2026)), String("Year"), String("Gregorian"), String("Mars/Olympus")),
	}
	for _, e := range bad {
		var got time.Time
		err := Unmarshal(e, &got)
		if err == nil {
			t.Errorf("%s: no error, got %v", InputForm(e), got)
		} else if !strings.Contains(err.Error(), "time.Time") {
			t.Errorf("%s: error %q does not name time.Time", InputForm(e), err)
		}
	}
}

func TestMarshalTime(t *testing.T) {
	tm := time.Date(2026, 12, 17, 11, 8, 30, 500_000_000, time.FixedZone("CET", 3600))
	e, err := Marshal(tm)
	if err != nil {
		t.Fatal(err)
	}
	want := `DateObject[{2026, 12, 17, 11, 8, 30.5}, "Instant", "Gregorian", 1.]`
	if got := InputForm(e); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	// round trip, also inside a struct, a pointer and a slice
	type event struct {
		Name string
		At   time.Time
		End  *time.Time
	}
	in := []event{{"start", tm, &tm}, {"none", tm.UTC(), nil}}
	data, err := MarshalWXF(in)
	if err != nil {
		t.Fatal(err)
	}
	var out []event
	if err := UnmarshalWXF(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || !out[0].At.Equal(tm) || out[0].End == nil || !out[0].End.Equal(tm) ||
		!out[1].At.Equal(tm) || out[1].End != nil {
		t.Errorf("round trip: got %+v", out)
	}
	if _, off := out[0].At.Zone(); off != 3600 {
		t.Errorf("offset lost: %d", off)
	}
}
