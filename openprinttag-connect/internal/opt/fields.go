package opt

// Port of Prusa's fields.py: field tables loaded from the embedded YAML files
// and per-type value conversion.

import (
	"embed"
	"encoding/hex"
	"fmt"
	"math/big"
	"path"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

//go:embed data/*.yaml
var dataFS embed.FS

type field struct {
	key      int64
	name     string
	typ      string
	required any // false, true or "recommended"
	maxLen   int
	// enums
	itemsByKey  map[int64]string
	itemsByName map[string]int64
}

type fieldSet struct {
	byKey   map[int64]*field
	byName  map[string]*field
	ordered []*field // YAML order (Python dict insertion order)
}

func yamlFile(name string) ([]byte, error) {
	return dataFS.ReadFile(path.Join("data", name))
}

func loadYAMLList(name string) ([]map[string]any, error) {
	raw, err := yamlFile(name)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := yaml.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return rows, nil
}

func yamlInt(v any) (int64, error) {
	r, err := pyInt(normInput(v))
	if err != nil {
		return 0, err
	}
	switch x := r.(type) {
	case int64:
		return x, nil
	}
	return 0, fmt.Errorf("integer out of range: %v", v)
}

func strOr(m map[string]any, key, def string) string {
	if v, ok := m[key]; ok && v != nil {
		return pyStr(v)
	}
	return def
}

func loadFieldSet(name string) (*fieldSet, error) {
	rows, err := loadYAMLList(name)
	if err != nil {
		return nil, err
	}
	fs := &fieldSet{byKey: map[int64]*field{}, byName: map[string]*field{}}
	for _, row := range rows {
		if pyTruthy(normInput(row["deprecated"])) {
			continue
		}
		f := &field{name: pyStr(row["name"]), typ: pyStr(row["type"])}
		if f.key, err = yamlInt(row["key"]); err != nil {
			return nil, err
		}
		f.required = false
		if r, ok := row["required"]; ok {
			f.required = r
		}
		switch f.typ {
		case "bool", "int", "number", "timestamp", "color_rgba", "color_lab", "uuid":
		case "string", "enum_array":
			ml, err := yamlInt(row["max_length"])
			if err != nil {
				return nil, fmt.Errorf("%s: field %s: max_length: %w", name, f.name, err)
			}
			f.maxLen = int(ml)
		case "enum":
		default:
			return nil, fmt.Errorf("unknown field type '%s'", f.typ)
		}
		if f.typ == "enum" || f.typ == "enum_array" {
			items, err := loadYAMLList(pyStr(row["items_file"]))
			if err != nil {
				return nil, err
			}
			idx := strOr(row, "index_field", "key")
			nameF := strOr(row, "name_field", "name")
			f.itemsByKey = map[int64]string{}
			f.itemsByName = map[string]int64{}
			for _, it := range items {
				if pyTruthy(normInput(it["deprecated"])) {
					continue
				}
				k, err := yamlInt(it[idx])
				if err != nil {
					return nil, err
				}
				n := pyStr(it[nameF])
				f.itemsByKey[k] = n
				f.itemsByName[n] = k
			}
		}
		if _, dup := fs.byKey[f.key]; dup {
			return nil, fmt.Errorf("field %s duplicit key %d", f.name, f.key)
		}
		fs.byKey[f.key] = f
		fs.byName[f.name] = f
		fs.ordered = append(fs.ordered, f)
	}
	return fs, nil
}

var (
	fieldsOnce sync.Once
	fieldsErr  error
	metaFields *fieldSet
	mainFields *fieldSet
	auxFields  *fieldSet
)

func loadFields() error {
	fieldsOnce.Do(func() {
		if metaFields, fieldsErr = loadFieldSet("meta_fields.yaml"); fieldsErr != nil {
			return
		}
		if mainFields, fieldsErr = loadFieldSet("main_fields.yaml"); fieldsErr != nil {
			return
		}
		auxFields, fieldsErr = loadFieldSet("aux_fields.yaml")
	})
	return fieldsErr
}

// ----------------------------------------------------------------- decode --

func assertErr(msg string) *pyError { return &pyError{"AssertionError", msg} }

func enumDecodeItem(f *field, v any) (any, error) {
	// isinstance(data, int) (bool is an int in Python)
	b, ok := toBig(v)
	if !ok {
		return nil, pyErr("ValueError", "Enum item not integer")
	}
	if b.IsInt64() {
		if n, found := f.itemsByKey[b.Int64()]; found {
			return n, nil
		}
	}
	return v, nil
}

func (f *field) decode(v any) (any, error) {
	switch f.typ {
	case "bool":
		return pyTruthy(v), nil
	case "int", "timestamp":
		return pyInt(v)
	case "number":
		return compactFloatDecode(v)
	case "string":
		return pyStr(v), nil
	case "enum":
		return enumDecodeItem(f, v)
	case "enum_array":
		l, ok := v.([]any)
		if !ok {
			return nil, assertErr("")
		}
		out := make([]any, 0, len(l))
		for _, it := range l {
			d, err := enumDecodeItem(f, it)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, nil
	case "color_rgba":
		b, ok := v.([]byte)
		if !ok {
			return nil, assertErr("")
		}
		return "#" + hex.EncodeToString(b), nil
	case "color_lab":
		l, ok := v.([]any)
		if !ok || len(l) != 3 {
			return nil, assertErr("")
		}
		out := make([]any, 3)
		for i, it := range l {
			d, err := compactFloatDecode(it)
			if err != nil {
				return nil, err
			}
			out[i] = d
		}
		return out, nil
	case "uuid":
		b, ok := v.([]byte)
		if !ok {
			return nil, pyErr("TypeError", "bytes is not a 16-char string")
		}
		if len(b) != 16 {
			return nil, pyErr("ValueError", "bytes is not a 16-char string")
		}
		return formatUUID(b), nil
	}
	return nil, fmt.Errorf("unknown field type %s", f.typ)
}

func formatUUID(b []byte) string {
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// parseUUID implements uuid.UUID(hex).bytes.
func parseUUID(v any) ([]byte, error) {
	s, ok := v.(string)
	if !ok {
		return nil, pyErr("AttributeError", "'%s' object has no attribute 'replace'", pyTypeName(v))
	}
	s = strings.ReplaceAll(s, "urn:", "")
	s = strings.ReplaceAll(s, "uuid:", "")
	s = strings.Trim(s, "{}")
	s = strings.ReplaceAll(s, "-", "")
	if len(s) != 32 {
		return nil, pyErr("ValueError", "badly formed hexadecimal UUID string")
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, pyErr("ValueError", "badly formed hexadecimal UUID string")
	}
	return b, nil
}

// decodeMap implements Fields.decode. unknown (if non-nil) receives the hex
// dumps of unknown keys; it is filled up to the point of a failure, like the
// Python dict passed by reference.
func (fs *fieldSet) decodeMap(raw any, unknown map[string]string) (*orderedMap, error) {
	m, ok := raw.(*cborMap)
	if !ok {
		return nil, pyErr("AttributeError", "'%s' object has no attribute 'items'", pyTypeName(raw))
	}
	out := &orderedMap{}
	for i, k := range m.keys {
		var f *field
		if kk, ok := fieldKey(k); ok {
			f = fs.byKey[kk]
		}
		if f == nil {
			if unknown != nil {
				kb, err := cborDumps(k)
				if err != nil {
					return nil, err
				}
				vb, err := cborDumps(m.vals[i])
				if err != nil {
					return nil, err
				}
				unknown[hex.EncodeToString(kb)] = hex.EncodeToString(vb)
				continue
			}
			return nil, assertErr(fmt.Sprintf("Unknown CBOR key '%s'", pyStr(k)))
		}
		d, err := f.decode(m.vals[i])
		if err != nil {
			return nil, err
		}
		out.Set(f.name, d)
	}
	return out, nil
}

// fieldKey returns the integer a CBOR map key hashes equal to.
func fieldKey(k any) (int64, bool) {
	switch x := k.(type) {
	case bool, int64, uint64, *big.Int:
		b, _ := toBig(x)
		if b.IsInt64() {
			return b.Int64(), true
		}
	case float64:
		if floatIsInteger(x) {
			if n, ok := floatToInt(x).(int64); ok {
				return n, true
			}
		}
	}
	return 0, false
}

// ----------------------------------------------------------------- encode --

var colorRe = regexp.MustCompile(`^#([0-9a-f]{6}([0-9a-f]{2})?)\n?$`)

func enumEncodeItem(f *field, v any) (any, error) {
	switch x := v.(type) {
	case string:
		k, ok := f.itemsByName[x]
		if !ok {
			return nil, &pyError{"KeyError", pyRepr(x)}
		}
		return int64(k), nil
	case bool, int64, uint64, *big.Int:
		return x, nil
	}
	return nil, pyErr("ValueError", "Enum values must be either")
}

func (f *field) encode(v any) (any, error) {
	switch f.typ {
	case "bool":
		return pyTruthy(v), nil
	case "int", "timestamp":
		return pyInt(v)
	case "number":
		return compactFloatOf(v)
	case "string":
		s := pyStr(v)
		if utf8.RuneCountInString(s) > f.maxLen {
			return nil, assertErr("")
		}
		return s, nil
	case "enum":
		return enumEncodeItem(f, v)
	case "enum_array":
		l, ok := v.([]any)
		if !ok {
			return nil, assertErr("")
		}
		out := make([]any, 0, len(l))
		for _, it := range l {
			e, err := enumEncodeItem(f, it)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		if len(out) > f.maxLen {
			return nil, assertErr("")
		}
		return out, nil
	case "color_rgba":
		s, ok := v.(string)
		if !ok {
			return nil, assertErr("")
		}
		m := colorRe.FindStringSubmatch(s)
		if m == nil {
			return nil, assertErr("")
		}
		b, _ := hex.DecodeString(m[1])
		return b, nil
	case "color_lab":
		l, ok := v.([]any)
		if !ok || len(l) != 3 {
			return nil, assertErr("")
		}
		items := make([]any, 3)
		for i, it := range l {
			c, err := compactFloatOf(it)
			if err != nil {
				return nil, err
			}
			items[i] = c
		}
		return labArray{items}, nil
	case "uuid":
		return parseUUID(v)
	}
	return nil, fmt.Errorf("unknown field type %s", f.typ)
}

// update implements Fields.update with the record's EncodeConfig
// (canonical, indefinite containers).
func (fs *fieldSet) update(original []byte, updates *orderedMap, remove []string) ([]byte, error) {
	result := &cborMap{}
	if original != nil {
		v, _, err := cborLoad(original)
		if err != nil {
			return nil, err
		}
		m, ok := v.(*cborMap)
		if !ok {
			return nil, pyErr("AttributeError", "'%s' object has no attribute 'copy'", pyTypeName(v))
		}
		result = m
	}
	for _, name := range remove {
		f := fs.byName[name]
		if f == nil {
			return nil, assertErr(fmt.Sprintf("Unknown field '%s'", name))
		}
		if !result.Delete(f.key) {
			return nil, &pyError{"KeyError", fmt.Sprint(f.key)}
		}
	}
	for i, name := range updates.keys {
		f := fs.byName[name]
		if f == nil {
			return nil, assertErr(fmt.Sprintf("Unknown field '%s'", name))
		}
		e, err := f.encode(updates.vals[i])
		if err != nil {
			return nil, err
		}
		result.Set(f.key, e)
	}
	for i, v := range result.vals {
		if fv, ok := v.(float64); ok {
			c, _ := compactFloatOf(fv)
			result.vals[i] = c
		}
	}
	return cborEncode(result, true, true)
}
