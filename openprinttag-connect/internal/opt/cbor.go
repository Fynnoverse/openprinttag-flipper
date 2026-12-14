package opt

// Minimal CBOR codec that mirrors the behaviour of the Python cbor2 library
// (version 5.x) as used by Prusa's reference implementation:
//
//   - decoding produces a generic value tree (see below) the way cbor2.load
//     would produce Python objects,
//   - encoding reproduces cbor2's canonical mode (minimal floats, map keys
//     sorted by (encoded length, encoded bytes)) with or without indefinite
//     containers, and its default mode (cbor2.dumps: definite containers,
//     8-byte floats) used for the hex dump of unknown fields.
//
// Generic value representation:
//
//	int64, uint64, *big.Int  integers (Python int)
//	float64                  floats   (Python float)
//	bool, nil                true/false, null
//	cborUndefined            undefined
//	cborSimple               other simple values
//	[]byte                   byte string
//	string                   text string
//	[]any                    array (Python list / tuple)
//	*cborMap                 map (Python dict, insertion ordered)
//	cborTag                  semantic tag cbor2 does not convert
//	compactFloat             value already processed by CompactFloat
//	labArray                 list encoded as definite canonical array

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"unicode/utf8"
)

type cborUndefined struct{}

type cborSimple uint8

type cborTag struct {
	Num uint64
	Val any
}

// compactFloat holds the result of fields.CompactFloat(x): an int or a float
// that is always encoded canonically (minimal width).
type compactFloat struct{ v any }

// labArray mirrors LABCborData: a definite-length, canonically encoded array.
type labArray struct{ items []any }

// cborMap is an insertion-ordered map with Python dict key semantics.
// idx maps hashKey of each key to its position, so a lookup does not hash every
// key again (a tag with many keys must not cost quadratic time). Keys are
// decoded immutable, so their hash does not change after they are stored.
type cborMap struct {
	keys []any
	vals []any
	idx  map[string]int
}

func (m *cborMap) Len() int { return len(m.keys) }

// reindex builds idx for a map whose keys were set without it.
func (m *cborMap) reindex() {
	m.idx = make(map[string]int, len(m.keys))
	for i, k := range m.keys {
		hk := hashKey(k)
		if _, dup := m.idx[hk]; !dup {
			m.idx[hk] = i
		}
	}
}

func (m *cborMap) index(k any) int {
	if m.idx == nil {
		m.reindex()
	}
	if i, ok := m.idx[hashKey(k)]; ok {
		return i
	}
	return -1
}

// Set behaves like Python's d[k] = v (keeps the original key object and its
// position when an equal key is already present).
func (m *cborMap) Set(k, v any) {
	if m.idx == nil {
		m.reindex()
	}
	hk := hashKey(k)
	if i, ok := m.idx[hk]; ok {
		m.vals[i] = v
		return
	}
	m.idx[hk] = len(m.keys)
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
}

func (m *cborMap) Get(k any) (any, bool) {
	if i := m.index(k); i >= 0 {
		return m.vals[i], true
	}
	return nil, false
}

func (m *cborMap) Delete(k any) bool {
	i := m.index(k)
	if i < 0 {
		return false
	}
	m.keys = append(m.keys[:i], m.keys[i+1:]...)
	m.vals = append(m.vals[:i], m.vals[i+1:]...)
	m.idx = nil // positions after i moved; rebuilt on the next lookup
	return true
}

// hashKey returns a string that is equal for values Python considers equal
// dict keys (1 == 1.0 == True).
func hashKey(v any) string {
	switch x := v.(type) {
	case nil:
		return "N"
	case bool:
		if x {
			return "i1"
		}
		return "i0"
	case int64:
		return "i" + strconv.FormatInt(x, 10)
	case uint64:
		return "i" + strconv.FormatUint(x, 10)
	case *big.Int:
		return "i" + x.String()
	case float64:
		if !math.IsInf(x, 0) && !math.IsNaN(x) && x == math.Trunc(x) {
			bf := new(big.Float).SetFloat64(x)
			bi, _ := bf.Int(nil)
			return "i" + bi.String()
		}
		return "f" + strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		return "s" + x
	case []byte:
		return "b" + string(x)
	case []any:
		var b bytes.Buffer
		b.WriteString("[")
		for _, it := range x {
			b.WriteString(hashKey(it))
			b.WriteString(",")
		}
		b.WriteString("]")
		return b.String()
	case *cborMap:
		var b bytes.Buffer
		b.WriteString("{")
		for i := range x.keys {
			b.WriteString(hashKey(x.keys[i]))
			b.WriteString(":")
			b.WriteString(hashKey(x.vals[i]))
			b.WriteString(",")
		}
		b.WriteString("}")
		return b.String()
	case cborTag:
		return "t" + strconv.FormatUint(x.Num, 10) + "(" + hashKey(x.Val) + ")"
	case cborSimple:
		return "S" + strconv.Itoa(int(x))
	case cborUndefined:
		return "U"
	}
	return fmt.Sprintf("?%T%v", v, v)
}

// ------------------------------------------------------------------ decode --

var errCBOR = errors.New("CBOR decode error")

type cborDecodeError struct{ msg string }

func (e *cborDecodeError) Error() string { return e.msg }

func cborErr(format string, args ...any) error {
	return &cborDecodeError{fmt.Sprintf(format, args...)}
}

type cborDecoder struct {
	data  []byte
	pos   int
	depth int
}

// cborLoad decodes one CBOR item from the start of data, returning the value
// and the number of bytes consumed (cbor2.load + fp.tell()).
func cborLoad(data []byte) (any, int, error) {
	d := &cborDecoder{data: data}
	v, err := d.decode(false)
	if err != nil {
		return nil, 0, err
	}
	if _, isBreak := v.(cborBreak); isBreak {
		return nil, 0, cborErr("break marker outside of an indefinite length item")
	}
	return v, d.pos, nil
}

type cborBreak struct{}

func (d *cborDecoder) read(n uint64) ([]byte, error) {
	if n > uint64(len(d.data)-d.pos) {
		return nil, cborErr("premature end of stream (expected to read %d bytes, got %d instead)", n, len(d.data)-d.pos)
	}
	b := d.data[d.pos : d.pos+int(n)]
	d.pos += int(n)
	return b, nil
}

// length decodes the argument of an initial byte; ok=false means indefinite.
func (d *cborDecoder) length(subtype byte, allowIndefinite bool) (uint64, bool, error) {
	switch {
	case subtype < 24:
		return uint64(subtype), true, nil
	case subtype == 24:
		b, err := d.read(1)
		if err != nil {
			return 0, false, err
		}
		return uint64(b[0]), true, nil
	case subtype == 25:
		b, err := d.read(2)
		if err != nil {
			return 0, false, err
		}
		return uint64(binary.BigEndian.Uint16(b)), true, nil
	case subtype == 26:
		b, err := d.read(4)
		if err != nil {
			return 0, false, err
		}
		return uint64(binary.BigEndian.Uint32(b)), true, nil
	case subtype == 27:
		b, err := d.read(8)
		if err != nil {
			return 0, false, err
		}
		return binary.BigEndian.Uint64(b), true, nil
	case subtype == 31 && allowIndefinite:
		return 0, false, nil
	}
	return 0, false, cborErr("unknown unsigned integer subtype 0x%x", subtype)
}

func intValue(u uint64) any {
	if u <= math.MaxInt64 {
		return int64(u)
	}
	return u
}

func negValue(u uint64) any {
	if u <= math.MaxInt64 {
		return -1 - int64(u)
	}
	b := new(big.Int).SetUint64(u)
	b.Add(b, big.NewInt(1))
	return b.Neg(b)
}

func (d *cborDecoder) decode(immutable bool) (any, error) {
	d.depth++
	defer func() { d.depth-- }()
	if d.depth > 900 {
		return nil, cborErr("maximum recursion depth exceeded")
	}
	ib, err := d.read(1)
	if err != nil {
		return nil, err
	}
	major := ib[0] >> 5
	sub := ib[0] & 0x1f
	switch major {
	case 0:
		n, _, err := d.length(sub, false)
		if err != nil {
			return nil, err
		}
		return intValue(n), nil
	case 1:
		n, _, err := d.length(sub, false)
		if err != nil {
			return nil, err
		}
		return negValue(n), nil
	case 2, 3:
		n, def, err := d.length(sub, true)
		if err != nil {
			return nil, err
		}
		var raw []byte
		if def {
			b, err := d.read(n)
			if err != nil {
				return nil, err
			}
			raw = append([]byte(nil), b...)
		} else {
			raw = []byte{}
			for {
				cb, err := d.read(1)
				if err != nil {
					return nil, err
				}
				if cb[0] == 0xff {
					break
				}
				if cb[0]>>5 != major {
					return nil, cborErr("non-string found in indefinite length string")
				}
				cn, cdef, err := d.length(cb[0]&0x1f, true)
				if err != nil {
					return nil, err
				}
				if !cdef {
					return nil, cborErr("indefinite length string chunk")
				}
				b, err := d.read(cn)
				if err != nil {
					return nil, err
				}
				if major == 3 && !utf8.Valid(b) {
					return nil, cborErr("error decoding unicode string")
				}
				raw = append(raw, b...)
			}
		}
		if major == 2 {
			return raw, nil
		}
		if !utf8.Valid(raw) {
			return nil, cborErr("error decoding unicode string")
		}
		return string(raw), nil
	case 4:
		n, def, err := d.length(sub, true)
		if err != nil {
			return nil, err
		}
		out := []any{}
		if def {
			for i := uint64(0); i < n; i++ {
				v, err := d.decode(immutable)
				if err != nil {
					return nil, err
				}
				if _, ok := v.(cborBreak); ok {
					return nil, cborErr("unexpected break")
				}
				out = append(out, v)
			}
		} else {
			for {
				v, err := d.decode(immutable)
				if err != nil {
					return nil, err
				}
				if _, ok := v.(cborBreak); ok {
					break
				}
				out = append(out, v)
			}
		}
		return out, nil
	case 5:
		n, def, err := d.length(sub, true)
		if err != nil {
			return nil, err
		}
		m := &cborMap{}
		for i := uint64(0); !def || i < n; i++ {
			k, err := d.decode(true)
			if err != nil {
				return nil, err
			}
			if _, ok := k.(cborBreak); ok {
				if def {
					return nil, cborErr("unexpected break")
				}
				break
			}
			v, err := d.decode(false)
			if err != nil {
				return nil, err
			}
			if _, ok := v.(cborBreak); ok {
				return nil, cborErr("unexpected break")
			}
			m.Set(k, v)
		}
		return m, nil
	case 6:
		n, _, err := d.length(sub, false)
		if err != nil {
			return nil, err
		}
		v, err := d.decode(immutable)
		if err != nil {
			return nil, err
		}
		if _, ok := v.(cborBreak); ok {
			return nil, cborErr("unexpected break")
		}
		switch n {
		case 2, 3:
			b, ok := v.([]byte)
			if !ok {
				return nil, cborErr("invalid bignum value")
			}
			bi := new(big.Int).SetBytes(b)
			if n == 3 {
				bi.Neg(bi)
				bi.Sub(bi, big.NewInt(1))
			}
			return normInt(bi), nil
		case 55799:
			return v, nil
		}
		return cborTag{n, v}, nil
	default: // 7
		switch {
		case sub < 20:
			return cborSimple(sub), nil
		case sub == 20:
			return false, nil
		case sub == 21:
			return true, nil
		case sub == 22:
			return nil, nil
		case sub == 23:
			return cborUndefined{}, nil
		case sub == 24:
			b, err := d.read(1)
			if err != nil {
				return nil, err
			}
			return cborSimple(b[0]), nil
		case sub == 25:
			b, err := d.read(2)
			if err != nil {
				return nil, err
			}
			return halfToFloat(binary.BigEndian.Uint16(b)), nil
		case sub == 26:
			b, err := d.read(4)
			if err != nil {
				return nil, err
			}
			return float64(math.Float32frombits(binary.BigEndian.Uint32(b))), nil
		case sub == 27:
			b, err := d.read(8)
			if err != nil {
				return nil, err
			}
			return math.Float64frombits(binary.BigEndian.Uint64(b)), nil
		case sub == 31:
			return cborBreak{}, nil
		}
		return nil, cborErr("undefined reserved major type 7 subtype 0x%x", sub)
	}
}

// normInt converts a big.Int to int64/uint64 when it fits.
func normInt(b *big.Int) any {
	if b.IsInt64() {
		return b.Int64()
	}
	if b.IsUint64() {
		return b.Uint64()
	}
	return b
}

// ------------------------------------------------------------------ encode --

type cborEncoder struct {
	canonical  bool
	indefinite bool
	buf        bytes.Buffer
}

func cborEncode(v any, canonical, indefinite bool) ([]byte, error) {
	e := &cborEncoder{canonical: canonical, indefinite: indefinite}
	if err := e.encode(v); err != nil {
		return nil, err
	}
	return e.buf.Bytes(), nil
}

// cborDumps mirrors cbor2.dumps with default options.
func cborDumps(v any) ([]byte, error) { return cborEncode(v, false, false) }

func (e *cborEncoder) head(major byte, n uint64) {
	major <<= 5
	switch {
	case n < 24:
		e.buf.WriteByte(major | byte(n))
	case n < 256:
		e.buf.WriteByte(major | 24)
		e.buf.WriteByte(byte(n))
	case n < 65536:
		e.buf.WriteByte(major | 25)
		e.buf.Write(binary.BigEndian.AppendUint16(nil, uint16(n)))
	case n < 1<<32:
		e.buf.WriteByte(major | 26)
		e.buf.Write(binary.BigEndian.AppendUint32(nil, uint32(n)))
	default:
		e.buf.WriteByte(major | 27)
		e.buf.Write(binary.BigEndian.AppendUint64(nil, n))
	}
}

var two64 = new(big.Int).Lsh(big.NewInt(1), 64)

func (e *cborEncoder) encodeBig(b *big.Int) error {
	if b.Sign() >= 0 {
		if b.Cmp(two64) < 0 {
			e.head(0, b.Uint64())
			return nil
		}
		e.head(6, 2)
		e.head(2, uint64(len(b.Bytes())))
		e.buf.Write(b.Bytes())
		return nil
	}
	m := new(big.Int).Neg(b)
	m.Sub(m, big.NewInt(1)) // -value - 1
	if m.Cmp(two64) < 0 {
		e.head(1, m.Uint64())
		return nil
	}
	e.head(6, 3)
	e.head(2, uint64(len(m.Bytes())))
	e.buf.Write(m.Bytes())
	return nil
}

func (e *cborEncoder) encodeFloat(f float64, minimal bool) {
	switch {
	case math.IsNaN(f):
		e.buf.Write([]byte{0xf9, 0x7e, 0x00})
		return
	case math.IsInf(f, 1):
		e.buf.Write([]byte{0xf9, 0x7c, 0x00})
		return
	case math.IsInf(f, -1):
		e.buf.Write([]byte{0xf9, 0xfc, 0x00})
		return
	}
	if minimal {
		f32 := float32(f)
		if !math.IsInf(float64(f32), 0) && float64(f32) == f {
			if h, ok := floatToHalfExact(f); ok {
				e.buf.WriteByte(0xf9)
				e.buf.Write(binary.BigEndian.AppendUint16(nil, h))
				return
			}
			e.buf.WriteByte(0xfa)
			e.buf.Write(binary.BigEndian.AppendUint32(nil, math.Float32bits(f32)))
			return
		}
	}
	e.buf.WriteByte(0xfb)
	e.buf.Write(binary.BigEndian.AppendUint64(nil, math.Float64bits(f)))
}

func (e *cborEncoder) encode(v any) error {
	switch x := v.(type) {
	case nil:
		e.buf.WriteByte(0xf6)
	case bool:
		if x {
			e.buf.WriteByte(0xf5)
		} else {
			e.buf.WriteByte(0xf4)
		}
	case cborUndefined:
		e.buf.WriteByte(0xf7)
	case cborSimple:
		if x < 24 {
			e.buf.WriteByte(0xe0 | byte(x))
		} else {
			e.buf.WriteByte(0xf8)
			e.buf.WriteByte(byte(x))
		}
	case int:
		return e.encode(int64(x))
	case int64:
		if x >= 0 {
			e.head(0, uint64(x))
		} else {
			e.head(1, uint64(-(x + 1)))
		}
	case uint64:
		e.head(0, x)
	case *big.Int:
		return e.encodeBig(x)
	case float64:
		e.encodeFloat(x, e.canonical)
	case compactFloat:
		sub := &cborEncoder{canonical: true, indefinite: false}
		if err := sub.encode(x.v); err != nil {
			return err
		}
		e.buf.Write(sub.buf.Bytes())
	case labArray:
		sub := &cborEncoder{canonical: true, indefinite: false}
		if err := sub.encode(x.items); err != nil {
			return err
		}
		e.buf.Write(sub.buf.Bytes())
	case []byte:
		e.head(2, uint64(len(x)))
		e.buf.Write(x)
	case string:
		e.head(3, uint64(len(x)))
		e.buf.WriteString(x)
	case []any:
		if e.indefinite {
			e.buf.WriteByte(0x9f)
		} else {
			e.head(4, uint64(len(x)))
		}
		for _, it := range x {
			if err := e.encode(it); err != nil {
				return err
			}
		}
		if e.indefinite {
			e.buf.WriteByte(0xff)
		}
	case *cborMap:
		if e.indefinite {
			e.buf.WriteByte(0xbf)
		} else {
			e.head(5, uint64(x.Len()))
		}
		if e.canonical {
			type ent struct {
				k []byte
				v any
			}
			ents := make([]ent, 0, x.Len())
			for i, k := range x.keys {
				sub := &cborEncoder{canonical: e.canonical, indefinite: e.indefinite}
				if err := sub.encode(k); err != nil {
					return err
				}
				ents = append(ents, ent{sub.buf.Bytes(), x.vals[i]})
			}
			sort.SliceStable(ents, func(i, j int) bool {
				if len(ents[i].k) != len(ents[j].k) {
					return len(ents[i].k) < len(ents[j].k)
				}
				return bytes.Compare(ents[i].k, ents[j].k) < 0
			})
			for _, en := range ents {
				e.buf.Write(en.k)
				if err := e.encode(en.v); err != nil {
					return err
				}
			}
		} else {
			for i, k := range x.keys {
				if err := e.encode(k); err != nil {
					return err
				}
				if err := e.encode(x.vals[i]); err != nil {
					return err
				}
			}
		}
		if e.indefinite {
			e.buf.WriteByte(0xff)
		}
	case cborTag:
		e.head(6, x.Num)
		return e.encode(x.Val)
	default:
		return fmt.Errorf("cannot serialize type %T", v)
	}
	return nil
}

// ------------------------------------------------------------ half floats --

func halfToFloat(h uint16) float64 {
	sign := 1.0
	if h&0x8000 != 0 {
		sign = -1
	}
	exp := int(h>>10) & 0x1f
	mant := float64(h & 0x3ff)
	switch exp {
	case 0:
		return sign * math.Ldexp(mant, -24)
	case 31:
		if mant == 0 {
			return math.Inf(int(sign))
		}
		return math.NaN()
	}
	return sign * math.Ldexp(mant+1024, exp-25)
}

// floatToHalfRNE converts a float64 to the nearest IEEE half (round half to
// even, overflow to infinity) like numpy.float16(x).
func floatToHalfRNE(f float64) uint16 {
	bits := math.Float64bits(f)
	sign := uint16(bits>>48) & 0x8000
	if math.IsNaN(f) {
		return sign | 0x7e00
	}
	a := math.Abs(f)
	if math.IsInf(f, 0) {
		return sign | 0x7c00
	}
	if a == 0 {
		return sign
	}
	// Scale so that the half ULP at a's binade becomes 1, then round to even.
	_, e := math.Frexp(a) // a = m * 2^e, m in [0.5,1)
	// Half precision: normal exponent range is 2^-14..2^15, 10 fraction bits.
	ulpExp := e - 11 // exponent of the unit in the last place
	if ulpExp < -24 {
		ulpExp = -24 // subnormal spacing
	}
	q := math.RoundToEven(math.Ldexp(a, -ulpExp))
	r := math.Ldexp(q, ulpExp)
	if r >= 65520 || r > 65504 {
		return sign | 0x7c00
	}
	return sign | halfBits(r)
}

// halfBits encodes a non-negative value that is exactly representable as half.
func halfBits(r float64) uint16 {
	if r == 0 {
		return 0
	}
	if r < math.Ldexp(1, -14) {
		return uint16(math.Ldexp(r, 24))
	}
	m, e := math.Frexp(r) // r = m*2^e, m in [0.5,1)
	exp := e - 1 + 15
	frac := uint16(math.Ldexp(m*2-1, 10))
	return uint16(exp)<<10 | frac
}

// floatToHalfExact returns the half encoding if f is exactly representable.
func floatToHalfExact(f float64) (uint16, bool) {
	h := floatToHalfRNE(f)
	if h&0x7c00 == 0x7c00 {
		return 0, false
	}
	if halfToFloat(h) != f {
		return 0, false
	}
	return h, true
}
