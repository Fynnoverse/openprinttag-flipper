package opt

// Golden tests: testdata/golden.json was generated with the Python reference
// (openprinttag-pc opt_pc.codec on top of Prusa's record.py / fields.py).

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type golden struct {
	Decode []struct {
		Name  string `json:"name"`
		Image string `json:"image"`
		JSON  string `json:"json"`
	} `json:"decode"`
	Init []struct {
		Size      int    `json:"size"`
		BlockSize int    `json:"block_size"`
		Aux       int    `json:"aux"`
		Hex       string `json:"hex"`
	} `json:"init"`
	Usable []struct{ BC, BS, N int } `json:"usable"`
	Encode []struct {
		Name    string         `json:"name"`
		Base    *string        `json:"base"`
		Main    map[string]any `json:"main"`
		Aux     map[string]any `json:"aux"`
		BC      int            `json:"bc"`
		BS      int            `json:"bs"`
		Hex     string         `json:"hex"`
		Decoded string         `json:"decoded"`
		Error   *string        `json:"error"`
	} `json:"encode"`
	UUIDs []struct {
		Main map[string]any    `json:"main"`
		UID  *string           `json:"uid"`
		Out  map[string]string `json:"out"`
	} `json:"uuids"`
	Schema string `json:"schema"`
	NFC    []struct {
		Text  string  `json:"text"`
		UID   *string `json:"uid"`
		BC    int     `json:"bc"`
		BS    int     `json:"bs"`
		Mem   string  `json:"mem"`
		Error *string `json:"error"`
	} `json:"nfc"`
}

func loadGolden(t *testing.T) *golden {
	t.Helper()
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return &g
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sameJSON compares two JSON documents semantically.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("invalid JSON %s: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("invalid JSON %s: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

// compactPy turns Python json.dumps output (", " / ": " separators) into the
// compact form produced by Go.
func compactPy(t *testing.T, s string) string {
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(s)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func checkDecoded(t *testing.T, name string, img []byte, want string) {
	t.Helper()
	got, err := marshalNoHTML(Decode(img))
	if err != nil {
		t.Fatalf("%s: marshal: %v", name, err)
	}
	if !sameJSON(t, got, []byte(want)) {
		t.Errorf("%s: decode mismatch\n go: %s\n py: %s", name, got, want)
		return
	}
	// Also byte-compare the (compacted) JSON text: key order and number
	// formatting must match Python. Error texts of exotic failures may differ,
	// so only successful decodes are compared textually.
	if !bytes.Contains([]byte(want), []byte(`"ok": false`)) && string(got) != compactPy(t, want) {
		t.Errorf("%s: JSON text differs\n go: %s\n py: %s", name, got, compactPy(t, want))
	}
}

func TestGoldenDecode(t *testing.T) {
	g := loadGolden(t)
	for _, c := range g.Decode {
		checkDecoded(t, c.Name, unhex(t, c.Image), c.JSON)
	}
}

func TestGoldenInitAndUsable(t *testing.T) {
	g := loadGolden(t)
	if len(g.Init) == 0 {
		t.Fatal("no init cases")
	}
	for _, c := range g.Init {
		got := InitImage(c.Size, c.BlockSize, c.Aux)
		if hex.EncodeToString(got) != c.Hex {
			t.Errorf("InitImage(%d,%d,%d) mismatch", c.Size, c.BlockSize, c.Aux)
		}
	}
	for _, c := range g.Usable {
		if got := UsableSize(c.BC, c.BS); got != c.N {
			t.Errorf("UsableSize(%d,%d) = %d, want %d", c.BC, c.BS, got, c.N)
		}
	}
}

func TestGoldenEncode(t *testing.T) {
	g := loadGolden(t)
	for _, c := range g.Encode {
		var base []byte
		if c.Base != nil {
			base = unhex(t, *c.Base)
		}
		baseCopy := bytes.Clone(base)
		got, err := Encode(base, c.Main, c.Aux, c.BC, c.BS)
		if !bytes.Equal(base, baseCopy) {
			t.Errorf("%s: Encode modified its base argument", c.Name)
		}
		if c.Error != nil {
			if err == nil {
				t.Errorf("%s: expected error %q, got image", c.Name, *c.Error)
				continue
			}
			want := *c.Error
			if want[0] == '!' { // Python raised a non-EncodeError exception
				want = want[1:]
			}
			if err.Error() != want {
				t.Logf("%s: error text differs: go %q, py %q", c.Name, err.Error(), want)
			}
			if _, ok := err.(*EncodeError); !ok {
				t.Errorf("%s: error is %T, want *EncodeError", c.Name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.Name, err)
			continue
		}
		if hex.EncodeToString(got) != c.Hex {
			t.Errorf("%s: image mismatch\n go: %x\n py: %s", c.Name, got, c.Hex)
			continue
		}
		// Roundtrip: decoding our output gives the Python decode result.
		checkDecoded(t, c.Name+" (decoded)", got, c.Decoded)
	}
}

func TestGoldenErrorTexts(t *testing.T) {
	// Exact error-text comparison is reported separately so that wording
	// differences are visible but do not hide structural failures.
	g := loadGolden(t)
	n, same := 0, 0
	for _, c := range g.Encode {
		if c.Error == nil {
			continue
		}
		var base []byte
		if c.Base != nil {
			base = unhex(t, *c.Base)
		}
		_, err := Encode(base, c.Main, c.Aux, c.BC, c.BS)
		want := *c.Error
		if want[0] == '!' {
			want = want[1:]
		}
		n++
		if err != nil && err.Error() == want {
			same++
		} else {
			t.Logf("%s: go %v / py %q", c.Name, err, want)
		}
	}
	t.Logf("error texts identical: %d/%d", same, n)
}

func TestGoldenUUIDs(t *testing.T) {
	g := loadGolden(t)
	for _, c := range g.UUIDs {
		var uid []byte
		if c.UID != nil {
			uid = unhex(t, *c.UID)
		}
		got := DeriveUUIDs(c.Main, uid)
		if !reflect.DeepEqual(got, c.Out) && !(len(got) == 0 && len(c.Out) == 0) {
			t.Errorf("DeriveUUIDs(%v, %x) = %v, want %v", c.Main, uid, got, c.Out)
		}
	}
}

func TestGoldenSchema(t *testing.T) {
	g := loadGolden(t)
	got, err := marshalNoHTML(Schema())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != compactPy(t, g.Schema) {
		if !sameJSON(t, got, []byte(g.Schema)) {
			t.Fatalf("schema differs semantically")
		}
		t.Errorf("schema JSON text differs (order/format)")
	}
}

func TestGoldenNFC(t *testing.T) {
	g := loadGolden(t)
	for i, c := range g.NFC {
		got, err := ParseFlipperNFC(c.Text)
		if c.Error != nil {
			if err == nil {
				t.Errorf("nfc %d: expected error %q", i, *c.Error)
			} else if err.Error() != *c.Error {
				t.Logf("nfc %d: error text go %q py %q", i, err.Error(), *c.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("nfc %d: %v", i, err)
			continue
		}
		wantUID := ""
		if c.UID != nil {
			wantUID = *c.UID
		}
		if hex.EncodeToString(got.UID) != wantUID || (c.UID == nil) != (got.UID == nil) ||
			got.BlockCount != c.BC || got.BlockSize != c.BS || hex.EncodeToString(got.Memory) != c.Mem {
			t.Errorf("nfc %d: got %+v", i, got)
		}
	}
}

// TestRoundtrip checks Decode(Encode(x)) for edits made from decoded data.
func TestRoundtrip(t *testing.T) {
	for _, f := range []string{"01_data.bin", "02_data.bin", "03_data.bin", "04_data.bin", "05_data.bin", "sample_tag.bin"} {
		base, err := os.ReadFile("testdata/" + f)
		if err != nil {
			t.Fatal(err)
		}
		d := Decode(base)
		if !d.OK {
			t.Fatalf("%s: %s", f, d.Error)
		}
		// through JSON, like the web UI
		raw, _ := json.Marshal(d)
		var dj struct {
			Main map[string]any `json:"main"`
			Aux  map[string]any `json:"aux"`
		}
		if err := json.Unmarshal(raw, &dj); err != nil {
			t.Fatal(err)
		}
		// (Unchanged data is checked byte-exactly by the golden "identity"
		// cases; empty lists such as "tags": [] are dropped by _clean, so a
		// plain re-encode is not always byte-identical to the input.)
		dj.Main["material_name"] = "Roundtrip Test"
		dj.Main["density"] = 1.24
		dj.Main["tags"] = []any{"glitter", "abrasive"}
		if dj.Aux != nil {
			dj.Aux["consumed_weight"] = 12.5
		}
		img, err := Encode(base, dj.Main, dj.Aux, 80, 4)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		d2 := Decode(img)
		if !d2.OK || d2.Main["material_name"] != "Roundtrip Test" || d2.Main["density"] != 1.24 ||
			!reflect.DeepEqual(d2.Main["tags"], []any{"glitter", "abrasive"}) {
			t.Errorf("%s: roundtrip mismatch: %+v", f, d2.Main)
		}
		if dj.Aux != nil && d2.Aux["consumed_weight"] != 12.5 {
			t.Errorf("%s: aux roundtrip mismatch: %+v", f, d2.Aux)
		}
		if !reflect.DeepEqual(d2.MainUnknown, d.MainUnknown) {
			t.Errorf("%s: unknown fields lost", f)
		}
		if d2.Regions["main"].AbsoluteOffset != d.Regions["main"].AbsoluteOffset {
			t.Errorf("%s: layout changed", f)
		}
	}
}

// marshalNoHTML marshals without Go's HTML escaping (<, >, & -> < ...),
// which Python's json module does not do.
func marshalNoHTML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
