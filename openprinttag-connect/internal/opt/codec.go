// Package opt is a Go port of the OpenPrintTag codec of openprinttag-pc
// (opt_pc/codec.py), which itself sits on top of Prusa's reference
// implementation (utils/record.py, utils/fields.py and data/*.yaml from
// https://github.com/prusa3d/OpenPrintTag). Images produced by Encode are
// byte-identical to the Python implementation and Decode yields the same JSON.
package opt

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
)

// AuxDefault is the default size of the auxiliary region for fresh images.
const AuxDefault = 32

// ------------------------------------------------------------------ layout --

// UsableSize returns the number of bytes of a tag that hold the NDEF area.
func UsableSize(blockCount, blockSize int) int {
	total := blockCount * blockSize
	if blockSize == 4 && blockCount == 80 {
		total = 316 // ICODE SLIX2: block 79 is the counter
	}
	total = min(total, 255*8)
	return total / 8 * 8
}

// InitImage returns an empty OpenPrintTag structure of the given size,
// byte-identical to Prusa's nfc_initialize.py (no URI record). It returns nil
// when the parameters do not allow a valid layout.
func InitImage(size, blockSize, auxSize int) []byte {
	if size%8 != 0 || size > 255*8 || size <= 0 || blockSize <= 0 {
		return nil
	}
	tlvh := 2
	msgLen := size - 4 - 1 - tlvh
	if msgLen > 0xFE {
		tlvh += 2
		msgLen -= 2
	}
	hdr := 3 + len(mimeType)
	payloadStart := 4 + tlvh + hdr
	payloadSize := msgLen - hdr
	longRec := payloadSize > 255
	if longRec {
		hdr += 3
		payloadStart += 3
		payloadSize -= 3
		if payloadSize <= 255 {
			return nil
		}
	}
	auxRel := payloadSize - auxSize
	auxRel -= pyMod(payloadStart+auxRel, blockSize)

	var meta []byte
	switch {
	case auxRel < 24:
		meta = []byte{0xA1, 0x02, byte(auxRel)}
	case auxRel < 256:
		meta = []byte{0xA1, 0x02, 0x18, byte(auxRel)}
	default:
		meta = []byte{0xA1, 0x02, 0x19, byte(auxRel >> 8), byte(auxRel)}
	}
	// Python would index out of range (or wrap negative indexes) here.
	if auxRel < 0 || payloadSize < len(meta)+1 || payloadStart+payloadSize >= size {
		return nil
	}

	out := make([]byte, size)
	o := 0
	copy(out[o:], []byte{0xE1, 0x40, byte(size / 8), 0x01})
	o += 4
	if tlvh == 2 {
		copy(out[o:], []byte{0x03, byte(msgLen)})
	} else {
		copy(out[o:], []byte{0x03, 0xFF, byte(msgLen >> 8), byte(msgLen)})
	}
	o += tlvh
	if longRec {
		copy(out[o:], []byte{0xC2, byte(len(mimeType)), byte(payloadSize >> 24), byte(payloadSize >> 16), byte(payloadSize >> 8), byte(payloadSize)})
		o += 6
	} else {
		copy(out[o:], []byte{0xD2, byte(len(mimeType)), byte(payloadSize)})
		o += 3
	}
	copy(out[o:], mimeType)
	o += len(mimeType)

	copy(out[o:], meta)
	out[o+len(meta)] = 0xA0 // empty main
	out[o+auxRel] = 0xA0    // empty aux
	out[o+payloadSize] = 0xFE
	return out
}

func pyMod(a, b int) int {
	m := a % b
	if m != 0 && (m < 0) != (b < 0) {
		m += b
	}
	return m
}

// IsOPT reports whether image holds a parseable OpenPrintTag structure.
func IsOPT(image []byte) bool {
	_, err := parseRecord(image)
	return err == nil
}

// ------------------------------------------------------------------ decode --

// RegionInfo mirrors Region.info_dict().
type RegionInfo struct {
	PayloadOffset  int  `json:"payload_offset"`
	AbsoluteOffset int  `json:"absolute_offset"`
	Size           int  `json:"size"`
	UsedSize       int  `json:"used_size"`
	IsCorrupt      bool `json:"is_corrupt,omitempty"`
}

// Validation mirrors Record.validate().
type Validation struct {
	Warnings []string `json:"warnings"`
	Errors   []string `json:"errors"`
}

// Decoded is the result of Decode; it marshals to the same JSON as
// codec.decode() in Python.
//
// Field values: strings, int64 (or uint64/*big.Int for huge values) for
// integers, float64 for non-integral numbers, []any for lists, enum names as
// strings (unknown enum values stay integers), colors as "#rrggbb[aa]",
// UUIDs as strings, timestamps as int64 seconds.
type Decoded struct {
	OK    bool
	Blank bool   // only when !OK
	Error string // only when !OK

	URI     *string
	Regions map[string]RegionInfo // "main", "aux"

	Main        map[string]any
	MainUnknown map[string]string // CBOR key hex -> CBOR value hex
	HasAux      bool              // false: "aux" is null in JSON
	Aux         map[string]any
	AuxUnknown  map[string]string

	DecodeErrors    []string
	Validation      Validation
	RemainingWeight any // nil when not computable

	mainOrder, auxOrder []string
	errorsBefore        string // region name before which decode_errors was inserted
}

// MarshalJSON produces the JSON shape of codec.decode().
func (d Decoded) MarshalJSON() ([]byte, error) {
	out := &orderedMap{}
	if !d.OK {
		out.Set("ok", false)
		out.Set("blank", d.Blank)
		out.Set("error", d.Error)
		return out.MarshalJSON()
	}
	out.Set("ok", true)
	out.Set("uri", d.URI)
	regions := &orderedMap{}
	for _, n := range []string{"main", "aux"} {
		if ri, ok := d.Regions[n]; ok {
			regions.Set(n, ri)
		}
	}
	out.Set("regions", regions)
	put := func(name string, present bool, vals map[string]any, order []string, unknown map[string]string) {
		if d.errorsBefore == name && len(d.DecodeErrors) > 0 {
			out.Set("decode_errors", d.DecodeErrors)
		}
		if !present {
			out.Set(name, nil)
			return
		}
		out.Set(name, orderedFrom(vals, order))
		u := &orderedMap{}
		for _, k := range sortedKeys(unknown) {
			u.Set(k, unknown[k])
		}
		out.Set(name+"_unknown", u)
	}
	put("main", true, d.Main, d.mainOrder, d.MainUnknown)
	put("aux", d.HasAux, d.Aux, d.auxOrder, d.AuxUnknown)
	if len(d.DecodeErrors) > 0 && d.errorsBefore == "" {
		out.Set("decode_errors", d.DecodeErrors)
	}
	val := &orderedMap{}
	val.Set("warnings", d.Validation.Warnings)
	val.Set("errors", d.Validation.Errors)
	out.Set("validation", val)
	if d.RemainingWeight != nil {
		out.Set("remaining_weight", d.RemainingWeight)
	}
	return out.MarshalJSON()
}

// orderedFrom returns vals as an orderedMap, using order for the keys it
// lists and sorted order for the rest.
func orderedFrom(vals map[string]any, order []string) *orderedMap {
	om := &orderedMap{}
	if vals == nil {
		return om
	}
	for _, k := range order {
		if v, ok := vals[k]; ok {
			om.Set(k, v)
		}
	}
	for _, k := range sortedKeys(vals) {
		if _, ok := om.Get(k); !ok {
			om.Set(k, vals[k])
		}
	}
	return om
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Decode parses a tag image (equivalent of codec.decode).
func Decode(image []byte) Decoded {
	rec, err := parseRecord(image)
	if err != nil {
		blank := len(image) >= 4 && image[0] != 0xE1 && image[0] != 0xE2
		return Decoded{OK: false, Blank: blank, Error: "Keine OpenPrintTag-Daten: " + err.Error()}
	}
	d := Decoded{OK: true, URI: rec.uri, Regions: map[string]RegionInfo{}}
	for _, reg := range []*region{rec.main, rec.aux} {
		if reg == nil {
			continue
		}
		unknown := map[string]string{}
		data, err := reg.read(unknown)
		if err != nil {
			data = &orderedMap{}
			if len(d.DecodeErrors) == 0 {
				d.errorsBefore = reg.name
			}
			d.DecodeErrors = append(d.DecodeErrors, fmt.Sprintf("%s: %s", reg.name, err.Error()))
		}
		info := RegionInfo{
			PayloadOffset:  reg.offset,
			AbsoluteOffset: reg.offset + rec.payloadOffset,
			Size:           reg.end - reg.start,
			UsedSize:       reg.usedSize(),
			IsCorrupt:      reg.corrupt,
		}
		if reg.name == "main" {
			d.Main, d.mainOrder, d.MainUnknown = data.Map(), data.keys, unknown
		} else {
			d.HasAux = true
			d.Aux, d.auxOrder, d.AuxUnknown = data.Map(), data.keys, unknown
		}
		d.Regions[reg.name] = info
	}
	if v, err := rec.validate(); err != nil {
		d.Validation = Validation{Errors: []string{err.Error()}, Warnings: []string{}}
	} else {
		d.Validation = v
	}
	full, ok := d.Main["actual_netto_full_weight"]
	if !ok {
		full, ok = d.Main["nominal_netto_full_weight"]
	}
	if ok && full != nil {
		var consumed any = int64(0)
		if c, ok := d.Aux["consumed_weight"]; ok {
			consumed = c
		}
		d.RemainingWeight = remaining(full, consumed)
	}
	return d
}

// remaining computes round(full - consumed, 3) with Python number semantics.
func remaining(full, consumed any) any {
	fb, fInt := toBig(full)
	cb, cInt := toBig(consumed)
	if fInt && cInt {
		return normInt(new(big.Int).Sub(fb, cb))
	}
	ff, err1 := pyFloat(full)
	cf, err2 := pyFloat(consumed)
	if err1 != nil || err2 != nil {
		return nil
	}
	return pyRound3(ff - cf)
}

// ------------------------------------------------------------------ encode --

// EncodeError is returned when the data cannot be encoded (invalid value,
// unknown field, data too large for the region, ...).
type EncodeError struct{ Msg string }

func (e *EncodeError) Error() string { return e.Msg }

func clean(values map[string]any) *orderedMap {
	om := &orderedMap{}
	for _, k := range sortedKeys(values) {
		v := normInput(values[k])
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		if l, ok := v.([]any); ok && len(l) == 0 {
			continue
		}
		om.Set(k, v)
	}
	return om
}

func apply(reg *region, newValues map[string]any) error {
	nv := clean(newValues)
	if reg.corrupt {
		return reg.update(nv, nil, true)
	}
	old, err := reg.read(map[string]string{})
	if err != nil {
		return err
	}
	var removed []string
	for _, k := range old.keys {
		if _, ok := nv.Get(k); !ok {
			removed = append(removed, k)
		}
	}
	changed := &orderedMap{}
	for i, k := range nv.keys {
		ov, ok := old.Get(k)
		if !ok || !pyEqual(ov, nv.vals[i]) {
			changed.Set(k, nv.vals[i])
		}
	}
	if len(changed.keys) > 0 || len(removed) > 0 {
		return reg.update(changed, removed, false)
	}
	return nil
}

func toEncodeError(err error) error {
	if pe, ok := err.(*pyError); ok {
		switch pe.class {
		case "AssertionError":
			if pe.msg == "" {
				return &EncodeError{"Wert ungültig oder Daten zu groß für den Bereich"}
			}
			return &EncodeError{pe.msg}
		case "KeyError":
			return &EncodeError{"Unbekannter Wert " + pe.msg}
		}
		return &EncodeError{pe.class + ": " + pe.msg}
	}
	if ce, ok := err.(*cborDecodeError); ok {
		return &EncodeError{"CBORDecodeError: " + ce.msg}
	}
	return &EncodeError{err.Error()}
}

// Encode builds a new tag image (equivalent of codec.encode). When base is a
// valid OpenPrintTag image its layout and unknown fields are kept, otherwise
// a fresh layout for the given geometry is formatted. aux == nil leaves the
// aux region untouched. Values are expected as produced by encoding/json.
func Encode(base []byte, main, aux map[string]any, blockCount, blockSize int) ([]byte, error) {
	var buf []byte
	if len(base) == 0 || !IsOPT(base) {
		size := UsableSize(blockCount, blockSize)
		fresh := InitImage(size, blockSize, AuxDefault)
		if fresh == nil {
			return nil, &EncodeError{fmt.Sprintf("AssertionError: invalid tag geometry (%d blocks of %d bytes)", blockCount, blockSize)}
		}
		if len(base) > 0 {
			buf = bytes.Clone(base)
		} else {
			buf = make([]byte, max(blockCount*blockSize, 0))
		}
		if len(buf) < len(fresh) {
			buf = append(buf, make([]byte, len(fresh)-len(buf))...)
		}
		copy(buf, fresh)
	} else {
		buf = bytes.Clone(base)
	}
	rec, err := parseRecord(buf)
	if err != nil {
		// Python raises the raw exception here (outside the EncodeError
		// mapping); keep its "Class: message" form.
		if pe, ok := err.(*pyError); ok {
			return nil, &EncodeError{pe.class + ": " + pe.msg}
		}
		return nil, &EncodeError{err.Error()}
	}
	reset(rec.main)
	if aux != nil {
		reset(rec.aux)
	}
	if err := apply(rec.main, main); err != nil {
		return nil, toEncodeError(err)
	}
	if rec.aux != nil && aux != nil {
		if err := apply(rec.aux, aux); err != nil {
			return nil, toEncodeError(err)
		}
	}
	return buf, nil
}

// reset empties a region that holds no CBOR map, such as a zeroed one, so that
// it can be written again; there is nothing in it to keep.
func reset(r *region) {
	if r == nil || r.corrupt {
		return
	}
	mem := r.memory()
	if v, _, err := cborLoad(mem); err == nil {
		if _, ok := v.(*cborMap); ok {
			return
		}
	}
	if len(mem) > 0 {
		clear(mem)
		mem[0] = 0xA0 // an empty map
	}
}

// ------------------------------------------------------------------- UUIDs --

var (
	nsBrand    = mustUUID("5269dfb7-1559-440a-85be-aba5f3eff2d2")
	nsMaterial = mustUUID("616fc86d-7d99-4953-96c7-46d2836b9be9")
	nsPackage  = mustUUID("6f7d485e-db8d-4979-904e-a231cd6602b2")
	nsInstance = mustUUID("31062f81-b5bd-4f86-a5f8-46367e841508")
)

func mustUUID(s string) []byte {
	b, err := parseUUID(s)
	if err != nil {
		panic(err)
	}
	return b
}

func uuid5(ns, data []byte) string {
	h := sha1.Sum(append(append([]byte{}, ns...), data...))
	h[6] = h[6]&0x0F | 0x50
	h[8] = h[8]&0x3F | 0x80
	return formatUUID(h[:16])
}

// DeriveUUIDs returns the UUIDs derived as the spec describes (brand from
// brand_name, material from brand+material_name, package from brand+gtin,
// instance from the 8-byte NFC UID).
func DeriveUUIDs(main map[string]any, uid []byte) map[string]string {
	out := map[string]string{}
	get := func(k string) any { return normInput(main[k]) }
	brand := get("brand_uuid")
	if !pyTruthy(brand) && pyTruthy(get("brand_name")) {
		brand = uuid5(nsBrand, []byte(pyStr(get("brand_name"))))
	}
	if pyTruthy(brand) {
		out["brand_uuid"] = pyStr(brand)
		if b, err := parseUUID(brand); err == nil {
			if mn := get("material_name"); pyTruthy(mn) {
				out["material_uuid"] = uuid5(nsMaterial, append(append([]byte{}, b...), pyStr(mn)...))
			}
			if g := get("gtin"); pyTruthy(g) {
				out["package_uuid"] = uuid5(nsPackage, append(append([]byte{}, b...), pyStr(g)...))
			}
		}
	}
	if len(uid) == 8 {
		u := bytes.Clone(uid)
		if u[0] != 0xE0 {
			for i, j := 0, len(u)-1; i < j; i, j = i+1, j-1 {
				u[i], u[j] = u[j], u[i]
			}
		}
		out["instance_uuid"] = uuid5(nsInstance, u)
	}
	return out
}

var _ json.Marshaler = Decoded{}
