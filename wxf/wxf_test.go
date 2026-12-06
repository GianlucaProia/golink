package wxf

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

func TestVarint(t *testing.T) {
	cases := map[uint64][]byte{0: {0}, 127: {127}, 128: {0x80, 0x01}, 500: {244, 3}, 16384: {0x80, 0x80, 0x01}}
	for n, want := range cases {
		if got := AppendVarint(nil, n); !bytes.Equal(got, want) {
			t.Errorf("varint(%d) = %v, want %v", n, got, want)
		}
		d := decoder{buf: want, lim: DefaultLimits}
		if got, err := d.varint(); err != nil || uint64(got) != n {
			t.Errorf("decode varint %v = %d, %v; want %d", want, got, err, n)
		}
	}
}

// Examples from the WXF format description.
func TestSpecExamples(t *testing.T) {
	cases := []struct {
		name string
		e    Expr
		want []byte
	}{
		{"hello", String("hello!"), []byte("8:S\x06hello!")},
		{"minus one", Integer(-1), []byte{'8', ':', 'C', 0xFF}},
		{"2^14", Integer(1 << 14), []byte{'8', ':', 'j', 0x00, 0x40}},
		{"4.", Real(4), []byte{'8', ':', 'r', 0, 0, 0, 0, 0, 0, 0x10, 0x40}},
		{"bytes", Binary{0, 42, 192}, []byte{'8', ':', 'B', 3, 0, 42, 192}},
		{"list", List(Integer(1), Integer(-1)), []byte{'8', ':', 'f', 2, 's', 4, 'L', 'i', 's', 't', 'C', 1, 'C', 0xFF}},
		{"assoc", Association{{Key: Integer(1), Value: Integer(2)}, {Key: String("a"), Value: String("b"), Delayed: true}},
			[]byte{'8', ':', 'A', 2, '-', 'C', 1, 'C', 2, ':', 'S', 1, 'a', 'S', 1, 'b'}},
	}
	for _, c := range cases {
		got, err := Serialize(c.e)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		back, err := Deserialize(got)
		if err != nil {
			t.Fatalf("%s: decode: %v", c.name, err)
		}
		if InputForm(back) != InputForm(c.e) {
			t.Errorf("%s: round trip gives %s, want %s", c.name, InputForm(back), InputForm(c.e))
		}
	}
}

func TestArraysAndCompression(t *testing.T) {
	exprs := []Expr{
		PackedReal64([]float64{1, 2.5, -3}),
		PackedInt64([]int64{1, 2, 300}),
		PackedInt64([]int64{1, 2, 3, 4, 5, 6}, 2, 3),
		PackedComplex128([]complex128{1 + 2i, -3}),
		&Array{Numeric: true, Type: UnsignedInteger8, Dims: []int{3}, Data: []byte{1, 2, 255}},
		List(BigInteger("1000000000000000000000000000000"), BigReal("3.14159`20."), Symbol("Global`x")),
	}
	for _, e := range exprs {
		for _, compressed := range []bool{false, true} {
			var b []byte
			var err error
			if compressed {
				b, err = SerializeCompressed(e)
			} else {
				b, err = Serialize(e)
			}
			if err != nil {
				t.Fatal(err)
			}
			back, err := Deserialize(b)
			if err != nil {
				t.Fatalf("%s: %v", InputForm(e), err)
			}
			if InputForm(back) != InputForm(e) {
				t.Errorf("round trip: got %s, want %s", InputForm(back), InputForm(e))
			}
		}
	}
	if got := InputForm(PackedInt64([]int64{1, 2, 3, 4, 5, 6}, 2, 3)); got != "{{1, 2, 3}, {4, 5, 6}}" {
		t.Errorf("matrix InputForm = %s", got)
	}
}

func TestMalformed(t *testing.T) {
	bad := [][]byte{
		nil, []byte("8"), []byte("9:C\x01"), []byte("8:"), []byte("8:S\x05ab"),
		[]byte("8:f\xff\xff\xff\xff\x0f"), []byte("8:C\x01\x02"), []byte{'8', ':', 0xC1, 0x99, 1, 1},
		[]byte{'8', ':', 0xC1, 0x23, 1, 0xff, 0xff, 0xff, 0x7f}, []byte("8:A\x01x"),
	}
	for _, b := range bad {
		if _, err := Deserialize(b); err == nil {
			t.Errorf("expected error for %q", b)
		}
	}
	// depth limit
	deep := []byte("8:")
	for i := 0; i < 2000; i++ {
		deep = append(deep, 'f', 1, 's', 1, 'f')
	}
	deep = append(deep, 'C', 0)
	if _, err := Deserialize(deep); err == nil {
		t.Error("expected depth error")
	}
}

// TestGolden checks byte-exact agreement with files produced by the Wolfram
// Language (testdata/wxf_golden.json, created by the script in the README).
func TestGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/wxf_golden.json")
	if err != nil {
		t.Skip("testdata/wxf_golden.json not present")
	}
	var g struct {
		Version string `json:"version"`
		Cases   []struct {
			Name      string `json:"name"`
			InputForm string `json:"inputform"`
			WXF       string `json:"wxf"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	t.Logf("golden files from %s", g.Version)
	for _, c := range g.Cases {
		data, err := base64.StdEncoding.DecodeString(c.WXF)
		if err != nil {
			t.Errorf("%s: base64: %v", c.Name, err)
			continue
		}
		e, err := Deserialize(data)
		if err != nil {
			t.Errorf("%s: decode: %v", c.Name, err)
			continue
		}
		var again []byte
		if bytes.HasPrefix(data, []byte("8C:")) {
			// compressed bytes depend on the zlib implementation: compare decoded content
			again, _ = SerializeCompressed(e)
			e2, err := Deserialize(again)
			if err != nil || InputForm(e2) != InputForm(e) {
				t.Errorf("%s: compressed round trip failed", c.Name)
			}
			continue
		}
		again, err = Serialize(e)
		if err != nil {
			t.Errorf("%s: encode: %v", c.Name, err)
			continue
		}
		if !bytes.Equal(again, data) {
			t.Errorf("%s (%s): re-encoded bytes differ\n wl: %v\n go: %v", c.Name, c.InputForm, data, again)
		} else {
			t.Logf("ok %-22s %s", c.Name, InputForm(e))
		}
	}
}

func FuzzDeserialize(f *testing.F) {
	seeds := []Expr{String("hello"), List(Integer(1), Real(2.5)), PackedReal64([]float64{1, 2}),
		Association{{Key: String("a"), Value: Integer(1)}}, Binary{1, 2}}
	for _, s := range seeds {
		b, _ := Serialize(s)
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		lim := Limits{MaxDepth: 64, MaxBytes: 1 << 20, MaxParts: 1 << 16}
		e, err := DeserializeWithLimits(data, lim)
		if err != nil {
			return
		}
		b, err := Serialize(e)
		if err != nil {
			t.Fatalf("decoded expression does not re-encode: %v", err)
		}
		e2, err := DeserializeWithLimits(b, Limits{MaxDepth: 64, MaxBytes: 1 << 22, MaxParts: 1 << 16})
		if err != nil {
			t.Fatalf("re-encoded data does not decode: %v", err)
		}
		b2, _ := Serialize(e2)
		if !bytes.Equal(b, b2) {
			t.Fatal("encoding is not stable")
		}
		_ = InputForm(e)
	})
}
