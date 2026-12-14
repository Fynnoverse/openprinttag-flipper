package opt

// Port of Prusa's record.py for the "nfcv" root (ISO 15693 capability
// container + NDEF TLV + NDEF message with an application/vnd.openprinttag
// record).

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const mimeType = "application/vnd.openprinttag"

// maxMetaSize is the largest memory region the specification allows.
const maxMetaSize = 512

type region struct {
	name    string
	offset  int // relative to payload start (as stored in meta; may be any int)
	start   int // absolute start in the image
	end     int // absolute end in the image
	corrupt bool
	fields  *fieldSet
	rec     *record
}

type record struct {
	data          []byte
	payloadOffset int
	payloadEnd    int
	uri           *string
	meta          *region
	main          *region
	aux           *region
}

func (r *region) memory() []byte { return r.rec.data[r.start:r.end] }

func (r *record) regionList() []*region {
	out := []*region{r.meta, r.main}
	if r.aux != nil {
		out = append(out, r.aux)
	}
	return out
}

var errIndex = &pyError{"IndexError", "index out of range"}

// parseRecord implements Record(config_nfcv, memoryview(data)).
func parseRecord(data []byte) (*record, error) {
	if err := loadFields(); err != nil {
		return nil, err
	}
	r := &record{data: data}
	pos := 0
	read := func(n int) []byte {
		if pos >= len(data) {
			pos += n
			return nil
		}
		e := min(pos+n, len(data))
		b := data[pos:e]
		pos += n
		if pos > len(data) {
			pos = len(data)
		}
		return b
	}
	cc := read(4)
	if len(cc) < 1 {
		return nil, errIndex
	}
	if cc[0] != 0xE1 {
		return nil, assertErr("Capability container magic number does not match")
	}
	if len(cc) < 3 {
		return nil, errIndex
	}
	for {
		var base []byte
		if pos < len(data) {
			base = read(2)
		}
		if len(base) < 2 {
			return nil, errIndex
		}
		tag := base[0]
		tlvLen := int(base[1])
		if tlvLen == 0xFF {
			var ext []byte
			if pos < len(data) {
				ext = read(2)
			}
			if len(ext) < 2 {
				return nil, errIndex
			}
			tlvLen = int(ext[0])*256 | int(ext[1])
		}
		if tag == 0x03 {
			break
		}
		pos += tlvLen // seek may go past the end; the next read then fails
	}

	// NDEF message decoder (ndeflib, errors='strict')
	first := true
	for {
		if pos >= len(data) {
			if first {
				break // empty message: no records
			}
			return nil, ndefErr("ME flag not set in last record")
		}
		rec, err := decodeNDEFRecord(data, &pos)
		if err != nil {
			return nil, err
		}
		if first && !rec.mb {
			return nil, ndefErr("MB flag not set in first record")
		}
		if !first && rec.mb {
			return nil, ndefErr("MB flag set in middle record")
		}
		first = false
		if rec.isURI {
			u := rec.uri
			r.uri = &u
		}
		if rec.typ == mimeType {
			r.payloadOffset = pos - rec.payloadLen
			r.payloadEnd = pos
			if err := r.setupRegions(); err != nil {
				return nil, err
			}
			return r, nil
		}
		if rec.me {
			if rec.cf {
				return nil, ndefErr("CF flag set in last record")
			}
			break
		}
	}
	return nil, fmt.Errorf("Did not find a record of type '%s'", mimeType)
}

type ndefRecord struct {
	mb, me, cf bool
	typ        string
	payloadLen int
	isURI      bool
	uri        string
}

func ndefErr(msg string) error { return &pyError{"DecodeError", msg} }

var uriPrefixes = []string{
	"", "http://www.", "https://www.", "http://", "https://", "tel:",
	"mailto:", "ftp://anonymous:anonymous@", "ftp://ftp.", "ftps://",
	"sftp://", "smb://", "nfs://", "ftp://", "dav://", "news:",
	"telnet://", "imap:", "rtsp://", "urn:", "pop:", "sip:", "sips:",
	"tftp:", "btspp://", "btl2cap://", "btgoep://", "tcpobex://",
	"irdaobex://", "file://", "urn:epc:id:", "urn:epc:tag:",
	"urn:epc:pat:", "urn:epc:raw:", "urn:epc:", "urn:nfc:",
}

func decodeNDEFRecord(data []byte, pos *int) (*ndefRecord, error) {
	o0 := data[*pos]
	*pos++
	rec := &ndefRecord{mb: o0&0x80 != 0, me: o0&0x40 != 0, cf: o0&0x20 != 0}
	sr := o0&0x10 != 0
	il := o0&0x08 != 0
	tnf := o0 & 7
	if tnf == 7 {
		return nil, ndefErr("ndef.record.Record TNF field value must be between 0 and 6")
	}
	n := 1 + 4
	if sr {
		n = 2
	}
	if il {
		n++
	}
	if len(data)-*pos < n {
		return nil, ndefErr("ndef.record.Record buffer underflow at reading length fields")
	}
	hdr := data[*pos : *pos+n]
	*pos += n
	typeLen := int(hdr[0])
	var payloadLen uint64
	if sr {
		payloadLen = uint64(hdr[1])
	} else {
		payloadLen = uint64(binary.BigEndian.Uint32(hdr[1:5]))
	}
	idLen := 0
	if il {
		idLen = int(hdr[n-1])
	}
	if (tnf == 0 || tnf == 5 || tnf == 6) && typeLen != 0 {
		return nil, ndefErr(fmt.Sprintf("ndef.record.Record TYPE_LENGTH must be 0 for TNF value %d", tnf))
	}
	if tnf == 0 && idLen != 0 {
		return nil, ndefErr("ndef.record.Record ID_LENGTH must be 0 for TNF value 0")
	}
	if tnf == 0 && payloadLen != 0 {
		return nil, ndefErr("ndef.record.Record PAYLOAD_LENGTH must be 0 for TNF value 0")
	}
	if tnf >= 1 && tnf <= 4 && typeLen == 0 {
		return nil, ndefErr(fmt.Sprintf("ndef.record.Record TYPE_LENGTH must be > 0 for TNF value %d", tnf))
	}
	if payloadLen > 0x100000 {
		return nil, ndefErr("ndef.record.Record payload of more than 1048576 octets can not be decoded")
	}
	take := func(k int, what string) ([]byte, error) {
		avail := len(data) - *pos
		if k > avail {
			*pos = len(data)
			return nil, ndefErr("ndef.record.Record buffer underflow at reading " + what + " field")
		}
		b := data[*pos : *pos+k]
		*pos += k
		return b, nil
	}
	typ, errT := take(typeLen, "TYPE")
	_, errI := take(idLen, "ID")
	payload, errP := take(int(payloadLen), "PAYLOAD")
	for _, e := range []error{errT, errI, errP} {
		if e != nil {
			return nil, e
		}
	}
	rec.payloadLen = len(payload)
	for _, c := range typ {
		if c >= 0x80 {
			return nil, &pyError{"UnicodeDecodeError", "'ascii' codec can't decode byte"}
		}
	}
	prefix := []string{"", "urn:nfc:wkt:", "", "", "urn:nfc:ext:", "unknown", "unchanged"}[tnf]
	if tnf == 0 || tnf == 5 || tnf == 6 {
		typ = nil
	}
	rec.typ = prefix + string(typ)
	if rec.typ == "urn:nfc:wkt:U" {
		if len(payload) < 1 {
			return nil, ndefErr("ndef.uri.UriRecord payload length can not be less than 1")
		}
		code := int(payload[0])
		if code >= len(uriPrefixes) {
			return nil, ndefErr(fmt.Sprintf("ndef.uri.UriRecord decoding of URI identifier %d is not defined", code))
		}
		if !utf8.Valid(payload[1:]) {
			return nil, ndefErr("ndef.uri.UriRecord URI field is not valid UTF-8 data")
		}
		s := string(payload[1:])
		for _, c := range s {
			if c <= 31 {
				return nil, ndefErr("ndef.uri.UriRecord URI field contains invalid characters")
			}
		}
		uri, err := iriToURI(uriPrefixes[code] + s)
		if err != nil {
			return nil, err
		}
		rec.isURI = true
		rec.uri = uri
	}
	return rec, nil
}

// pySlice resolves Python slice bounds payload[start:stop] for a sequence of
// length n.
func pySlice(n, start, stop int) (int, int) {
	norm := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	s, e := norm(start), norm(stop)
	if e < s {
		e = s
	}
	return s, e
}

func (r *record) payload() []byte { return r.data[r.payloadOffset:r.payloadEnd] }

func (r *record) newRegion(name string, offset int, size *int, stops []int, fs *fieldSet) (*region, error) {
	plen := r.payloadEnd - r.payloadOffset
	var sz int
	if size == nil {
		found := false
		for _, s := range stops {
			if s > offset {
				sz = s - offset
				found = true
				break
			}
		}
		if !found {
			return nil, errIndex
		}
	} else {
		sz = *size
	}
	s, e := pySlice(plen, offset, offset+sz)
	reg := &region{name: name, offset: offset, start: r.payloadOffset + s, end: r.payloadOffset + e, fields: fs, rec: r}
	if e-s > 512 {
		return nil, assertErr("Specification prohibits memory regions larger than 512 bytes")
	}
	if _, _, err := cborLoad(reg.memory()); err != nil {
		reg.corrupt = true
	}
	if e-s == 0 {
		reg.corrupt = true
	}
	if e-s != sz {
		reg.corrupt = true
	}
	return reg, nil
}

func metaInt(m *orderedMap, key string) (*int, error) {
	v, ok := m.Get(key)
	if !ok || v == nil {
		return nil, nil
	}
	n, ok := v.(int64)
	if !ok || n > 1<<31 || n < -(1<<31) {
		return nil, fmt.Errorf("meta field %s out of range", key)
	}
	i := int(n)
	return &i, nil
}

func (r *record) setupRegions() error {
	payload := r.payload()
	// The meta section is read through a Region (len <= 512 assertion). Only
	// the first 512 bytes are decoded, so a large payload is not parsed whole;
	// a meta section that runs past them is that assertion, not a decode error.
	metaRaw, metaSize, err := cborLoad(payload[:min(maxMetaSize, len(payload))])
	if err != nil {
		var de *cborDecodeError
		if len(payload) > maxMetaSize && errors.As(err, &de) && strings.HasPrefix(de.msg, "premature end") {
			return assertErr("Specification prohibits memory regions larger than 512 bytes")
		}
		return err
	}
	if metaSize > maxMetaSize {
		return assertErr("Specification prohibits memory regions larger than 512 bytes")
	}
	metadata, err := metaFields.decodeMap(metaRaw, nil)
	if err != nil {
		return err
	}
	mainOff, err := metaInt(metadata, "main_region_offset")
	if err != nil {
		return err
	}
	if mainOff == nil {
		mainOff = &metaSize
	}
	mainSize, err := metaInt(metadata, "main_region_size")
	if err != nil {
		return err
	}
	auxOff, err := metaInt(metadata, "aux_region_offset")
	if err != nil {
		return err
	}
	auxSize, err := metaInt(metadata, "aux_region_size")
	if err != nil {
		return err
	}
	if auxOff != nil && auxSize != nil {
		return assertErr("aux_region_size present without aux_region_offset")
	}
	stops := []int{*mainOff}
	if auxOff != nil {
		stops = append(stops, *auxOff)
	}
	stops = append(stops, len(payload))
	sort.Ints(stops)

	if r.meta, err = r.newRegion("meta", 0, nil, stops, metaFields); err != nil {
		return err
	}
	if r.main, err = r.newRegion("main", *mainOff, mainSize, stops, mainFields); err != nil {
		return err
	}
	if auxOff != nil {
		if r.aux, err = r.newRegion("aux", *auxOff, auxSize, stops, auxFields); err != nil {
			return err
		}
	}
	return nil
}

// usedSize implements Region.used_size.
func (r *region) usedSize() int {
	if r.corrupt {
		return 0
	}
	_, n, err := cborLoad(r.memory())
	if err != nil {
		return 0
	}
	return n
}

// read implements Region.read.
func (r *region) read(unknown map[string]string) (*orderedMap, error) {
	if r.corrupt {
		return &orderedMap{}, nil
	}
	v, _, err := cborLoad(r.memory())
	if err != nil {
		return nil, err
	}
	return r.fields.decodeMap(v, unknown)
}

// update implements Region.update.
func (r *region) update(updates *orderedMap, remove []string, clear bool) error {
	if len(updates.keys) == 0 && len(remove) == 0 && !clear {
		return nil
	}
	var orig []byte
	if !clear {
		orig = r.memory()
	}
	enc, err := r.fields.update(orig, updates, remove)
	if err != nil {
		return err
	}
	mem := r.memory()
	if len(enc) > len(mem) {
		return assertErr(fmt.Sprintf("Data of size %d does not fit into region of size %d", len(enc), len(mem)))
	}
	clear2 := make([]byte, len(mem))
	copy(mem, clear2)
	copy(mem, enc)
	return nil
}

// validate implements Record.validate.
func (r *record) validate() (Validation, error) {
	v := Validation{Warnings: []string{}, Errors: []string{}}
	for _, reg := range r.regionList() {
		unknown := map[string]string{}
		data, err := reg.read(unknown)
		if err != nil {
			return v, err
		}
		if len(unknown) > 0 {
			v.Warnings = append(v.Warnings, fmt.Sprintf("Region '%s' contains unknown fields", reg.name))
		}
		for _, f := range reg.fields.ordered {
			if _, ok := data.Get(f.name); ok {
				continue
			}
			if s, ok := f.required.(string); ok && s == "recommended" {
				v.Warnings = append(v.Warnings, fmt.Sprintf("Missing recommended field '%s'", f.name))
			} else if pyTruthy(normInput(f.required)) {
				v.Errors = append(v.Errors, fmt.Sprintf("Missing required field '%s'", f.name))
			}
		}
	}
	return v, nil
}

// ------------------------------------------------------------- IRI -> URI --

// iriToURI implements ndef.UriRecord.uri (urlsplit, IDNA netloc, quote,
// urlunsplit).
func iriToURI(iri string) (string, error) {
	url := strings.TrimLeft(iri, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\t\n\x0b\x0c\r\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f ")
	for _, c := range []string{"\t", "\r", "\n"} {
		url = strings.ReplaceAll(url, c, "")
	}
	var scheme string
	var netloc, query, fragment *string
	if i := strings.Index(url, ":"); i > 0 && isASCIIAlpha(url[0]) {
		ok := true
		for _, c := range url[:i] {
			if !(isASCIIAlpha(byte(c)) && c < 0x80 || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.') {
				ok = false
				break
			}
		}
		if ok {
			scheme, url = strings.ToLower(url[:i]), url[i+1:]
		}
	}
	if strings.HasPrefix(url, "//") {
		delim := len(url)
		for _, c := range "/?#" {
			if j := strings.IndexRune(url[2:], c); j >= 0 && j+2 < delim {
				delim = j + 2
			}
		}
		n := url[2:delim]
		netloc, url = &n, url[delim:]
		if strings.Contains(n, "[") != strings.Contains(n, "]") {
			return "", pyErr("ValueError", "Invalid IPv6 URL")
		}
	}
	if i := strings.Index(url, "#"); i >= 0 {
		f := url[i+1:]
		fragment, url = &f, url[:i]
	}
	if i := strings.Index(url, "?"); i >= 0 {
		q := url[i+1:]
		query, url = &q, url[:i]
	}
	nl, q, fr := deref(netloc), deref(query), deref(fragment)
	path := url
	if nl != "" {
		var err error
		if nl, err = idnaEncode(nl); err != nil {
			return "", err
		}
		path, q, fr = pyQuote(path), pyQuote(q), pyQuote(fr)
	}
	// urlunsplit
	var nlp *string
	if nl != "" {
		nlp = &nl
	} else if scheme != "" && usesNetloc[scheme] && (path == "" || path[0] == '/') {
		empty := ""
		nlp = &empty
	}
	out := path
	if nlp != nil {
		if out != "" && out[0] != '/' {
			out = "/" + out
		}
		out = "//" + *nlp + out
	} else if strings.HasPrefix(out, "//") {
		out = "//" + out
	}
	if scheme != "" {
		out = scheme + ":" + out
	}
	if q != "" {
		out += "?" + q
	}
	if fr != "" {
		out += "#" + fr
	}
	return out, nil
}

var usesNetloc = map[string]bool{}

func init() {
	for _, s := range []string{"", "ftp", "http", "gopher", "nntp", "telnet", "imap", "wais", "file", "mms", "https", "shttp", "snews", "prospero", "rtsp", "rtsps", "rtspu", "rsync", "svn", "svn+ssh", "sftp", "nfs", "git", "git+ssh", "ws", "wss", "itms-services"} {
		usesNetloc[s] = true
	}
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func isASCIIAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// pyQuote implements urllib.parse.quote(s, safe='/').
func pyQuote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isASCIIAlpha(c) || c >= '0' && c <= '9' || strings.IndexByte("_.-~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

var errIDNA = errors.New("encoding with 'idna' codec failed")

// idnaEncode implements str.encode('idna').decode() (ASCII fast path exact;
// non-ASCII labels are lower-cased and punycode encoded without full
// nameprep).
func idnaEncode(s string) (string, error) {
	labels := strings.Split(s, ".")
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		for i, l := range labels {
			if i < len(labels)-1 && l == "" {
				return "", &pyError{"UnicodeError", "label empty or too long"}
			}
			if len(l) >= 64 {
				return "", &pyError{"UnicodeError", "label empty or too long"}
			}
		}
		return s, nil
	}
	out := make([]string, len(labels))
	for i, l := range labels {
		l = strings.ToLower(l)
		isA := true
		for _, c := range l {
			if c >= 0x80 {
				isA = false
				break
			}
		}
		if !isA {
			l = "xn--" + punycode(l)
		}
		if len(l) >= 64 || (l == "" && i < len(labels)-1) {
			return "", &pyError{"UnicodeError", "label empty or too long"}
		}
		out[i] = l
	}
	return strings.Join(out, "."), nil
}

func punycode(s string) string {
	const base, tmin, tmax, skew, damp, initialBias, initialN = 36, 1, 26, 38, 700, 72, 128
	runes := []rune(s)
	var out []byte
	for _, r := range runes {
		if r < 0x80 {
			out = append(out, byte(r))
		}
	}
	b := len(out)
	h := b
	if b > 0 {
		out = append(out, '-')
	}
	digit := func(d int) byte {
		if d < 26 {
			return byte('a' + d)
		}
		return byte('0' + d - 26)
	}
	adapt := func(delta, numPoints int, first bool) int {
		if first {
			delta /= damp
		} else {
			delta /= 2
		}
		delta += delta / numPoints
		k := 0
		for delta > ((base-tmin)*tmax)/2 {
			delta /= base - tmin
			k += base
		}
		return k + (base-tmin+1)*delta/(delta+skew)
	}
	n, delta, bias := initialN, 0, initialBias
	for h < len(runes) {
		m := int(^uint(0) >> 1)
		for _, r := range runes {
			if int(r) >= n && int(r) < m {
				m = int(r)
			}
		}
		delta += (m - n) * (h + 1)
		n = m
		for _, r := range runes {
			if int(r) < n {
				delta++
			}
			if int(r) == n {
				q := delta
				for k := base; ; k += base {
					t := k - bias
					if t < tmin {
						t = tmin
					} else if t > tmax {
						t = tmax
					}
					if q < t {
						break
					}
					out = append(out, digit(t+(q-t)%(base-t)))
					q = (q - t) / (base - t)
				}
				out = append(out, digit(q))
				bias = adapt(delta, h+1, h == b)
				delta = 0
				h++
			}
		}
		delta++
		n++
	}
	return string(out)
}
