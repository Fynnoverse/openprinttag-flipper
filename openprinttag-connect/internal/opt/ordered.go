package opt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf16"
)

// pyJSONString encodes a string like Python's json.dumps (ensure_ascii=True).
func pyJSONString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 0x10000:
			r1, r2 := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, r1, r2)
		case r < 0x20 || r > 0x7f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// orderedMap is a string-keyed map that remembers insertion order and
// marshals to JSON in that order (like a Python dict).
type orderedMap struct {
	keys []string
	vals []any
}

func (m *orderedMap) Set(k string, v any) {
	for i, kk := range m.keys {
		if kk == k {
			m.vals[i] = v
			return
		}
	}
	m.keys = append(m.keys, k)
	m.vals = append(m.vals, v)
}

func (m *orderedMap) Get(k string) (any, bool) {
	for i, kk := range m.keys {
		if kk == k {
			return m.vals[i], true
		}
	}
	return nil, false
}

func (m *orderedMap) Map() map[string]any {
	out := make(map[string]any, len(m.keys))
	for i, k := range m.keys {
		out[k] = m.vals[i]
	}
	return out
}

func (m *orderedMap) MarshalJSON() ([]byte, error) {
	if m == nil {
		return []byte("null"), nil
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range m.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(pyJSONString(k))
		b.WriteByte(':')
		vb, err := marshalValue(m.vals[i])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// marshalValue marshals generic values the way Python's json module would
// (floats keep a ".0" when integral, NaN/Infinity tokens are emitted as null
// since they are not valid JSON).
func marshalValue(v any) ([]byte, error) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return []byte("null"), nil
		}
		return []byte(pyFloatRepr(x)), nil
	case *big.Int:
		return []byte(x.String()), nil
	case string:
		return []byte(pyJSONString(x)), nil
	case *string:
		if x == nil {
			return []byte("null"), nil
		}
		return []byte(pyJSONString(*x)), nil
	case []string:
		l := make([]any, len(x))
		for i, s := range x {
			l[i] = s
		}
		return marshalValue(l)
	case []any:
		var b bytes.Buffer
		b.WriteByte('[')
		for i, it := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			ib, err := marshalValue(it)
			if err != nil {
				return nil, err
			}
			b.Write(ib)
		}
		b.WriteByte(']')
		return b.Bytes(), nil
	case *orderedMap:
		return x.MarshalJSON()
	case map[string]any:
		om := &orderedMap{}
		for _, k := range sortedKeys(x) {
			om.Set(k, x[k])
		}
		return om.MarshalJSON()
	case map[string]string:
		om := &orderedMap{}
		for _, k := range sortedKeys(x) {
			om.Set(k, x[k])
		}
		return om.MarshalJSON()
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
