package wxf

import (
	"errors"
	"math/big"
	"reflect"
	"testing"
	"unicode/utf8"
)

type point struct {
	X, Y  float64
	Label string `wxf:"label,omitempty"`
	skip  int
}

type pdu struct {
	TransactionID uint16
	UnitID        uint8
	FunctionCode  uint8
	Registers     []uint16
	Raw           []byte
	Tags          map[string]int
	Origin        *point
	Err           error `wxf:"Error"`
}

func TestMarshalShapes(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, "Null"},
		{true, "True"},
		{int8(-3), "-3"},
		{uint64(1 << 63), "9223372036854775808"},
		{1.5, "1.5"},
		{"ciao", `"ciao"`},
		{[]byte{1, 2}, `ByteArray["AQI="]`},
		{[]int{1, 2, 300}, "{1, 2, 300}"},
		{[][]float64{{1, 2}, {3, 4}}, "{{1., 2.}, {3., 4.}}"},
		{[][]float64{{1, 2}, {3}}, "{{1., 2.}, {3.}}"},
		{[]any{1, "a", true}, `{1, "a", True}`},
		{map[string]int{"b": 2, "a": 1}, `<|"a" -> 1, "b" -> 2|>`},
		{point{X: 1, Y: 2, skip: 7}, `<|"X" -> 1., "Y" -> 2.|>`}, // unexported field left out
		{complex(1, -2), "Complex[1., -2.]"},
		{big.NewInt(42), "42"},
		{errors.New("boom"), `Failure["GoError", <|"Message" -> "boom"|>]`},
		{[]string{}, "{}"},
	}
	for _, c := range cases {
		e, err := Marshal(c.in)
		if err != nil {
			t.Fatalf("%v: %v", c.in, err)
		}
		if got := InputForm(e); got != c.want {
			t.Errorf("Marshal(%#v) = %s, want %s", c.in, got, c.want)
		}
	}
	if e, _ := Marshal([]float64{1, 2}); reflect.TypeOf(e) != reflect.TypeOf(&Array{}) {
		t.Errorf("[]float64 should become a packed array, got %T", e)
	}
}

func TestRoundTripStruct(t *testing.T) {
	in := pdu{TransactionID: 1, UnitID: 17, FunctionCode: 3, Registers: []uint16{555, 0, 100},
		Raw: []byte{0, 1, 2}, Tags: map[string]int{"line": 2}, Origin: &point{X: 1.5, Y: -2, Label: "p"}}
	data, err := MarshalWXF(in)
	if err != nil {
		t.Fatal(err)
	}
	var out pdu
	if err := UnmarshalWXF(data, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip mismatch:\n in  %+v\n out %+v", in, out)
	}
}

func TestUnmarshalNatural(t *testing.T) {
	e := Association{
		{Key: String("n"), Value: Integer(3)},
		{Key: String("v"), Value: PackedReal64([]float64{1, 2})},
		{Key: String("l"), Value: List(String("a"), SymTrue, SymNull)},
		{Key: String("m"), Value: PackedInt64([]int64{1, 2, 3, 4}, 2, 2)},
	}
	var out any
	if err := Unmarshal(e, &out); err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["n"] != int64(3) || !reflect.DeepEqual(m["v"], []float64{1, 2}) ||
		!reflect.DeepEqual(m["l"], []any{"a", true, nil}) ||
		!reflect.DeepEqual(m["m"], []any{[]int64{1, 2}, []int64{3, 4}}) {
		t.Errorf("natural conversion: %#v", m)
	}
	var f float64
	if err := Unmarshal(BigReal("3.14159265358979323846`20."), &f); err != nil || f < 3.14159 || f > 3.1416 {
		t.Errorf("BigReal to float64: %v %v", f, err)
	}
	var x int8
	if err := Unmarshal(Integer(300), &x); err == nil {
		t.Error("expected overflow error")
	}
	var mat [][]float64
	if err := Unmarshal(PackedReal64([]float64{1, 2, 3, 4, 5, 6}, 2, 3), &mat); err != nil ||
		!reflect.DeepEqual(mat, [][]float64{{1, 2, 3}, {4, 5, 6}}) {
		t.Errorf("matrix: %v %v", mat, err)
	}
}

func TestShorten(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{
		{"short", 60, "short"},
		{"abcdef", 3, "abc..."},
		{"abè", 3, "ab..."}, // "è" takes bytes 2 and 3: not cut in the middle
		{"èèè", 4, "èè..."},
	} {
		got := shorten(c.s, c.n)
		if got != c.want || !utf8.ValidString(got) {
			t.Errorf("shorten(%q, %d) = %q, want %q", c.s, c.n, got, c.want)
		}
	}
}
