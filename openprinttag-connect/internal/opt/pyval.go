package opt

// Helpers that reproduce the Python semantics the reference implementation
// relies on (int(), float(), str(), ==, truthiness, round(), numpy float16 /
// float32 conversions).

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// pyError carries a Python exception class name and message.
type pyError struct {
	class string
	msg   string
}

func (e *pyError) Error() string { return e.msg }

func pyErr(class, format string, args ...any) *pyError {
	return &pyError{class, fmt.Sprintf(format, args...)}
}

// pyTypeName returns the Python type name of a generic value.
func pyTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case int, int64, uint64, *big.Int:
		return "int"
	case float64:
		return "float"
	case string:
		return "str"
	case []byte:
		return "bytes"
	case []any:
		return "list"
	case *cborMap, map[string]any:
		return "dict"
	case cborTag:
		return "CBORTag"
	case cborSimple:
		return "CBORSimpleValue"
	case cborUndefined:
		return "UndefinedType"
	}
	return fmt.Sprintf("%T", v)
}

// normInput converts values produced by encoding/json (float64, json.Number,
// []any, map[string]any, ...) into the generic representation used here. JSON
// numbers without a fractional part become ints, as Python's json module does.
func normInput(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<63 {
			return int64(x)
		}
		return x
	case float32:
		return normInput(float64(x))
	case int:
		return int64(x)
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case uint:
		return intValue(uint64(x))
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case uint64:
		return intValue(x)
	case json.Number:
		s := string(x)
		if !strings.ContainsAny(s, ".eE") {
			if b, ok := new(big.Int).SetString(s, 10); ok {
				return normInt(b)
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return s
		}
		return f
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = normInput(it)
		}
		return out
	case []string:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = it
		}
		return out
	case []int:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = int64(it)
		}
		return out
	case []float64:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = normInput(it)
		}
		return out
	}
	return v
}

func isNumber(v any) bool {
	switch v.(type) {
	case bool, int64, uint64, *big.Int, float64:
		return true
	}
	return false
}

func toBig(v any) (*big.Int, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewInt(1), true
		}
		return big.NewInt(0), true
	case int64:
		return big.NewInt(x), true
	case uint64:
		return new(big.Int).SetUint64(x), true
	case *big.Int:
		return x, true
	}
	return nil, false
}

// pyEqual implements Python's == for the value types that occur here.
func pyEqual(a, b any) bool {
	if isNumber(a) && isNumber(b) {
		fa, aIsF := a.(float64)
		fb, bIsF := b.(float64)
		switch {
		case aIsF && bIsF:
			return fa == fb
		case aIsF || bIsF:
			f, other := fa, b
			if bIsF {
				f, other = fb, a
			}
			if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
				return false
			}
			bf, _ := new(big.Float).SetFloat64(f).Int(nil)
			ob, _ := toBig(other)
			return bf.Cmp(ob) == 0
		default:
			ab, _ := toBig(a)
			bb, _ := toBig(b)
			return ab.Cmp(bb) == 0
		}
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []byte:
		y, ok := b.([]byte)
		return ok && string(x) == string(y)
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !pyEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	return hashKey(a) == hashKey(b)
}

func pyTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case uint64:
		return x != 0
	case *big.Int:
		return x.Sign() != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []byte:
		return len(x) != 0
	case []any:
		return len(x) != 0
	case map[string]any:
		return len(x) != 0
	case *cborMap:
		return x.Len() != 0
	}
	return true
}

var pyIntRe = regexp.MustCompile(`^[+-]?[0-9](_?[0-9])*$`)

// pyInt implements int(x).
func pyInt(v any) (any, error) {
	switch x := v.(type) {
	case bool:
		if x {
			return int64(1), nil
		}
		return int64(0), nil
	case int64, uint64:
		return x, nil
	case *big.Int:
		return normInt(x), nil
	case float64:
		if math.IsNaN(x) {
			return nil, pyErr("ValueError", "cannot convert float NaN to integer")
		}
		if math.IsInf(x, 0) {
			return nil, pyErr("OverflowError", "cannot convert float infinity to integer")
		}
		bi, _ := new(big.Float).SetFloat64(math.Trunc(x)).Int(nil)
		return normInt(bi), nil
	case string, []byte:
		s := ""
		if b, ok := x.([]byte); ok {
			s = string(b)
		} else {
			s = x.(string)
		}
		t := strings.TrimSpace(s)
		if pyIntRe.MatchString(t) {
			bi, ok := new(big.Int).SetString(strings.ReplaceAll(strings.TrimPrefix(t, "+"), "_", ""), 10)
			if ok {
				return normInt(bi), nil
			}
		}
		return nil, pyErr("ValueError", "invalid literal for int() with base 10: %s", pyRepr(v))
	}
	return nil, pyErr("TypeError", "int() argument must be a string, a bytes-like object or a real number, not '%s'", pyTypeName(v))
}

var pyFloatRe = regexp.MustCompile(`^[+-]?(([0-9](_?[0-9])*)?\.?[0-9](_?[0-9])*|[0-9](_?[0-9])*\.)([eE][+-]?[0-9](_?[0-9])*)?$`)

// pyFloat implements float(x).
func pyFloat(v any) (float64, error) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case int64:
		return float64(x), nil
	case uint64:
		return float64(x), nil
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		if math.IsInf(f, 0) {
			return 0, pyErr("OverflowError", "int too large to convert to float")
		}
		return f, nil
	case float64:
		return x, nil
	case string:
		t := strings.TrimSpace(x)
		low := strings.ToLower(strings.TrimLeft(t, "+-"))
		switch low {
		case "inf", "infinity":
			if strings.HasPrefix(t, "-") {
				return math.Inf(-1), nil
			}
			return math.Inf(1), nil
		case "nan":
			return math.NaN(), nil
		}
		if pyFloatRe.MatchString(t) {
			f, err := strconv.ParseFloat(strings.ReplaceAll(t, "_", ""), 64)
			if err == nil || math.IsInf(f, 0) {
				return f, nil
			}
		}
		return 0, pyErr("ValueError", "could not convert string to float: %s", pyRepr(v))
	}
	return 0, pyErr("TypeError", "float() argument must be a string or a real number, not '%s'", pyTypeName(v))
}

// pyFloatRepr implements repr(float).
func pyFloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'e', -1, 64) // d.ddde±XX
	sign := ""
	if s[0] == '-' {
		sign, s = "-", s[1:]
	}
	mant, expS, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expS)
	digits := strings.Replace(mant, ".", "", 1)
	decpt := exp + 1
	if decpt > -4 && decpt <= 16 {
		var out string
		switch {
		case decpt <= 0:
			out = "0." + strings.Repeat("0", -decpt) + digits
		case decpt >= len(digits):
			out = digits + strings.Repeat("0", decpt-len(digits)) + ".0"
		default:
			out = digits[:decpt] + "." + digits[decpt:]
		}
		return sign + out
	}
	m := digits[:1]
	if len(digits) > 1 {
		m += "." + digits[1:]
	}
	es := "+"
	if exp < 0 {
		es, exp = "-", -exp
	}
	return fmt.Sprintf("%s%se%s%02d", sign, m, es, exp)
}

// pyRepr implements repr() for the generic value types.
func pyRepr(v any) string {
	switch x := v.(type) {
	case string:
		return pyStrRepr(x)
	case []byte:
		var b strings.Builder
		b.WriteString("b'")
		for _, c := range x {
			switch {
			case c == '\'' || c == '\\':
				b.WriteByte('\\')
				b.WriteByte(c)
			case c == '\n':
				b.WriteString(`\n`)
			case c == '\r':
				b.WriteString(`\r`)
			case c == '\t':
				b.WriteString(`\t`)
			case c < 0x20 || c >= 0x7f:
				fmt.Fprintf(&b, `\x%02x`, c)
			default:
				b.WriteByte(c)
			}
		}
		b.WriteString("'")
		return b.String()
	case []any:
		parts := make([]string, len(x))
		for i, it := range x {
			parts[i] = pyRepr(it)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *cborMap:
		parts := make([]string, x.Len())
		for i := range x.keys {
			parts[i] = pyRepr(x.keys[i]) + ": " + pyRepr(x.vals[i])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return pyStr(v)
}

func pyStrRepr(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	var b strings.Builder
	b.WriteString(q)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case string(r) == q:
			b.WriteString(`\` + q)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString(q)
	return b.String()
}

// pyStr implements str().
func pyStr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case *big.Int:
		return x.String()
	case float64:
		return pyFloatRepr(x)
	case cborTag:
		return fmt.Sprintf("CBORTag(%d, %s)", x.Num, pyRepr(x.Val))
	case cborSimple:
		return fmt.Sprintf("CBORSimpleValue(value=%d)", int(x))
	case cborUndefined:
		return "undefined"
	case []byte, []any, *cborMap:
		return pyRepr(v)
	}
	return fmt.Sprint(v)
}

// pyRound3 implements round(x, 3) for floats.
func pyRound3(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return f
	}
	r, err := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 3, 64), 64)
	if err != nil {
		return f
	}
	if r == 0 {
		return math.Copysign(0, f)
	}
	return r
}

// floatIsInteger implements float.is_integer().
func floatIsInteger(f float64) bool {
	return !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f)
}

func floatToInt(f float64) any {
	bi, _ := new(big.Float).SetFloat64(f).Int(nil)
	return normInt(bi)
}

// compactFloatOf implements fields.CompactFloat(num).
func compactFloatOf(v any) (compactFloat, error) {
	num, err := pyFloat(v)
	if err != nil {
		return compactFloat{}, err
	}
	if floatIsInteger(num) {
		return compactFloat{floatToInt(num)}, nil
	}
	h := halfToFloat(floatToHalfRNE(num))
	if math.Abs(num-h) < 0.001 {
		return compactFloat{h}, nil
	}
	f32 := float64(float32(num))
	if math.Abs(num-f32) < 0.001 {
		return compactFloat{f32}, nil
	}
	return compactFloat{num}, nil
}

// compactFloatDecode implements fields.CompactFloat.decode(data).
func compactFloatDecode(v any) (any, error) {
	num, err := pyFloat(v)
	if err != nil {
		return nil, err
	}
	if floatIsInteger(num) {
		return floatToInt(num), nil
	}
	return pyRound3(num), nil
}
