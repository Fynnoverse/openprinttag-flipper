package opt

import "testing"

// A tag whose main region was zeroed holds no CBOR map; writing must replace
// it instead of failing.
func TestEncodeOverZeroedMainRegion(t *testing.T) {
	fields := map[string]any{"material_class": "FFF", "material_name": "x"}
	base, err := Encode(nil, fields, nil, 80, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := Decode(base).Regions["main"]
	clear(base[r.AbsoluteOffset : r.AbsoluteOffset+r.Size])

	img, err := Encode(base, fields, map[string]any{}, 80, 4)
	if err != nil {
		t.Fatal(err)
	}
	if d := Decode(img); len(d.DecodeErrors) != 0 || d.Main["material_name"] != "x" {
		t.Fatalf("decoded %v, errors %v", d.Main, d.DecodeErrors)
	}
}
