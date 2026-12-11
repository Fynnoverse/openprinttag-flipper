package opt

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// yamlValue converts a yaml node into generic values, keeping mapping order
// (*orderedMap) like PyYAML + Python dicts do.
func yamlValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return yamlValue(n.Content[0])
	case yaml.AliasNode:
		return yamlValue(n.Alias)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := yamlValue(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		om := &orderedMap{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, err := yamlValue(n.Content[i])
			if err != nil {
				return nil, err
			}
			v, err := yamlValue(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			om.Set(pyStr(k), v)
		}
		return om, nil
	case yaml.ScalarNode:
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		return normYAML(v), nil
	}
	return nil, fmt.Errorf("unsupported yaml node kind %d", n.Kind)
}

func normYAML(v any) any {
	switch x := v.(type) {
	case int:
		return int64(x)
	case uint64:
		return intValue(x)
	}
	return v
}

func loadYAMLOrdered(name string) ([]*orderedMap, error) {
	raw, err := yamlFile(name)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	v, err := yamlValue(&doc)
	if err != nil {
		return nil, err
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: not a list", name)
	}
	out := make([]*orderedMap, 0, len(list))
	for _, it := range list {
		m, ok := it.(*orderedMap)
		if !ok {
			return nil, fmt.Errorf("%s: list item is not a mapping", name)
		}
		out = append(out, m)
	}
	return out, nil
}

func omGet(m *orderedMap, k string) any {
	v, _ := m.Get(k)
	return v
}

func omGetDef(m *orderedMap, k string, def any) any {
	if v, ok := m.Get(k); ok {
		return v
	}
	return def
}

func desc(d any) string {
	if l, ok := d.([]any); ok {
		parts := make([]string, len(l))
		for i, x := range l {
			parts[i] = pyStr(x)
		}
		return strings.Join(parts, " ")
	}
	if !pyTruthy(d) {
		return ""
	}
	return pyStr(d)
}

var (
	schemaOnce  sync.Once
	schemaValue any
	schemaErr   error
)

func buildSchemaFields(file string) ([]any, error) {
	rows, err := loadYAMLOrdered(file)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, row := range rows {
		if pyTruthy(omGet(row, "deprecated")) {
			continue
		}
		f := &orderedMap{}
		f.Set("key", omGet(row, "key"))
		f.Set("name", omGet(row, "name"))
		f.Set("type", omGet(row, "type"))
		f.Set("unit", omGet(row, "unit"))
		f.Set("category", omGet(row, "category"))
		f.Set("required", omGetDef(row, "required", false))
		f.Set("max_length", omGet(row, "max_length"))
		f.Set("min", omGet(row, "min"))
		f.Set("max", omGet(row, "max"))
		f.Set("example", omGet(row, "example"))
		f.Set("description", desc(omGet(row, "description")))
		if itemsFile, ok := row.Get("items_file"); ok {
			nameField := pyStr(omGetDef(row, "name_field", "name"))
			dispField := pyStr(omGetDef(row, "display_name_field", "display_name"))
			indexField := pyStr(omGetDef(row, "index_field", "key"))
			itemRows, err := loadYAMLOrdered(pyStr(itemsFile))
			if err != nil {
				return nil, err
			}
			items := []any{}
			for _, it := range itemRows {
				if pyTruthy(omGet(it, "deprecated")) {
					continue
				}
				item := &orderedMap{}
				key, ok := it.Get(indexField)
				if !ok {
					return nil, fmt.Errorf("%s: item without '%s'", itemsFile, indexField)
				}
				name, ok := it.Get(nameField)
				if !ok {
					return nil, fmt.Errorf("%s: item without '%s'", itemsFile, nameField)
				}
				label := omGet(it, dispField)
				if !pyTruthy(label) {
					label = omGet(it, "display_name")
				}
				if !pyTruthy(label) {
					label = name
				}
				item.Set("key", key)
				item.Set("name", name)
				item.Set("label", label)
				item.Set("category", omGet(it, "category"))
				item.Set("description", desc(omGet(it, "description")))
				item.Set("defaults", omGet(it, "default_properties"))
				items = append(items, item)
			}
			f.Set("items", items)
		}
		out = append(out, f)
	}
	return out, nil
}

func buildSchema() (any, error) {
	mainF, err := buildSchemaFields("main_fields.yaml")
	if err != nil {
		return nil, err
	}
	auxF, err := buildSchemaFields("aux_fields.yaml")
	if err != nil {
		return nil, err
	}
	catRows, err := loadYAMLOrdered("tag_categories_enum.yaml")
	if err != nil {
		return nil, err
	}
	cats := &orderedMap{}
	for _, c := range catRows {
		name, ok := c.Get("name")
		if !ok {
			continue
		}
		cats.Set(pyStr(name), omGetDef(c, "display_name", name))
	}
	s := &orderedMap{}
	s.Set("main", mainF)
	s.Set("aux", auxF)
	s.Set("tag_categories", cats)
	return s, nil
}

// Schema returns the field tables for the UI (equivalent of codec.schema()).
// The result marshals to the same JSON (including key order) as Python.
func Schema() any {
	schemaOnce.Do(func() { schemaValue, schemaErr = buildSchema() })
	if schemaErr != nil {
		panic("opt: embedded schema is invalid: " + schemaErr.Error())
	}
	return schemaValue
}

// --------------------------------------------------------------- .nfc file --

// FlipperNFC is the parsed content of a Flipper .nfc dump of an ISO15693 tag.
type FlipperNFC struct {
	UID        []byte `json:"uid"` // nil when the file has no UID line
	BlockCount int    `json:"block_count"`
	BlockSize  int    `json:"block_size"`
	Memory     []byte `json:"memory"`
}

func nfcGet(text, key string) (string, bool) {
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:\s*(.+)$`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// pyFromHex implements bytes.fromhex (whitespace between bytes is skipped).
func pyFromHex(s string) ([]byte, error) {
	var out []byte
	i := 0
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' }
	for {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			return out, nil
		}
		if i+1 >= len(s) {
			return nil, fmt.Errorf("non-hexadecimal number found in fromhex() arg at position %d", i+1)
		}
		b, err := hex.DecodeString(s[i : i+2])
		if err != nil {
			pos := i
			if _, err1 := hex.DecodeString(s[i:i+1] + "0"); err1 == nil {
				pos = i + 1
			}
			return nil, fmt.Errorf("non-hexadecimal number found in fromhex() arg at position %d", pos)
		}
		out = append(out, b[0])
		i += 2
	}
}

var pyHexIntRe = regexp.MustCompile(`^[+-]?(0[xX])?_?[0-9a-fA-F](_?[0-9a-fA-F])*$`)

func pyIntBase16(s string) (int, error) {
	t := strings.TrimSpace(s)
	if !pyHexIntRe.MatchString(t) {
		return 0, fmt.Errorf("invalid literal for int() with base 16: %s", pyStrRepr(s))
	}
	neg := strings.HasPrefix(t, "-")
	t = strings.TrimLeft(t, "+-")
	t = strings.TrimPrefix(strings.TrimPrefix(t, "0x"), "0X")
	t = strings.ReplaceAll(t, "_", "")
	var n int
	if _, err := fmt.Sscanf(t, "%x", &n); err != nil {
		return 0, err
	}
	if neg {
		n = -n
	}
	return n, nil
}

// ParseFlipperNFC parses a Flipper .nfc dump of an ISO15693 / SLIX tag
// (equivalent of codec.parse_flipper_nfc).
func ParseFlipperNFC(text string) (FlipperNFC, error) {
	data, ok := nfcGet(text, "Data Content")
	if !ok || data == "" {
		return FlipperNFC{}, errors.New("Keine 'Data Content'-Zeile (kein ISO15693-Dump?)")
	}
	mem, err := pyFromHex(strings.ReplaceAll(data, " ", ""))
	if err != nil {
		return FlipperNFC{}, err
	}
	out := FlipperNFC{Memory: mem, BlockCount: len(mem) / 4, BlockSize: 4}
	if uid, ok := nfcGet(text, "UID"); ok && uid != "" {
		if out.UID, err = pyFromHex(strings.ReplaceAll(uid, " ", "")); err != nil {
			return FlipperNFC{}, err
		}
	}
	if bc, ok := nfcGet(text, "Block Count"); ok && bc != "" {
		v, err := pyInt(bc)
		if err != nil {
			return FlipperNFC{}, err
		}
		n, ok := v.(int64)
		if !ok {
			return FlipperNFC{}, fmt.Errorf("block count out of range: %s", bc)
		}
		out.BlockCount = int(n)
	}
	if bs, ok := nfcGet(text, "Block Size"); ok && bs != "" {
		if out.BlockSize, err = pyIntBase16(bs); err != nil {
			return FlipperNFC{}, err
		}
	}
	return out, nil
}
