// Package nfcvtest is a simulated ISO 15693 tag and serial reader, and the
// loader of the shared test vectors (docs/multi-reader/test-vectors). It
// parses raw frame bytes itself and does not use the frame builders of
// package nfcv, so the vectors test those builders and not the other way round.
package nfcvtest

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv"
)

// ------------------------------------------------------------------ vectors --

// Data is a data value of the vectors: {hex}, {repeat, times}, {seq: n} or {segments: [...]}.
type Data struct {
	Hex      string `json:"hex"`
	Repeat   string `json:"repeat"`
	Times    int    `json:"times"`
	Seq      *int   `json:"seq"`
	Segments []Data `json:"segments"`
}

// Bytes expands the value.
func (d Data) Bytes() []byte {
	switch {
	case d.Segments != nil:
		var out []byte
		for _, s := range d.Segments {
			out = append(out, s.Bytes()...)
		}
		return out
	case d.Seq != nil:
		out := make([]byte, *d.Seq)
		for i := range out {
			out[i] = byte(i)
		}
		return out
	case d.Repeat != "":
		return bytes.Repeat(Hex(d.Repeat), d.Times)
	default:
		return Hex(d.Hex)
	}
}

// Hex decodes hex text; spaces are ignored. It panics on bad input (the vectors are code).
func Hex(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(fmt.Sprintf("bad hex %q: %v", s, err))
	}
	return b
}

// TagSpec is an entry of "tags".
type TagSpec struct {
	UID        string `json:"uid"`
	BlockSize  int    `json:"block_size"`
	BlockCount int    `json:"block_count"`
	ICRef      int    `json:"ic_ref"`
	Memory     Data   `json:"memory"`
}

// Faults of a simulated tag.
type Faults struct {
	Locked []int `json:"locked"`

	WriteTagError *struct {
		Block int  `json:"block"`
		Code  byte `json:"code"`
	} `json:"write_tag_error"`
	ReadTagError *struct {
		Block int  `json:"block"`
		Code  byte `json:"code"`
	} `json:"read_tag_error"`
	WriteTransportErrors *struct {
		Block int `json:"block"`
		Times int `json:"times"`
	} `json:"write_transport_errors"`
	ReadTransportErrors *struct {
		Block int `json:"block"`
		Times int `json:"times"`
	} `json:"read_transport_errors"`
	CorruptWrite *int `json:"corrupt_write"`
}

// Attempts is "write_attempts": a list, or {range: [a, b]}.
type Attempts struct {
	List []int
}

func (a *Attempts) UnmarshalJSON(b []byte) error {
	var list []int
	if err := json.Unmarshal(b, &list); err == nil {
		a.List = list
		return nil
	}
	var r struct {
		Range [2]int `json:"range"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	a.List = nil
	for i := r.Range[0]; i <= r.Range[1]; i++ {
		a.List = append(a.List, i)
	}
	return nil
}

// ReadCase is an entry of "read".
type ReadCase struct {
	Name   string  `json:"name"`
	Tag    *string `json:"tag"`
	Faults Faults  `json:"faults"`
	Expect struct {
		UID        string `json:"uid"`
		BlockCount int    `json:"block_count"`
		BlockSize  int    `json:"block_size"`
		Memory     *Data  `json:"memory"`
		Error      string `json:"error"`
	} `json:"expect"`
}

// WriteCase is an entry of "write".
type WriteCase struct {
	Name     string  `json:"name"`
	Tag      string  `json:"tag"`
	Faults   Faults  `json:"faults"`
	Image    Data    `json:"image"`
	UIDCheck *string `json:"uid_check"`
	Expect   struct {
		OK            bool      `json:"ok"`
		Written       *int      `json:"written"`
		Message       string    `json:"message"`
		Error         string    `json:"error"`
		ErrorAlso     string    `json:"error_also"`
		WriteAttempts *Attempts `json:"write_attempts"`
		Final         *Data     `json:"final"`
	} `json:"expect"`
}

// FrameVectors is "frames".
type FrameVectors struct {
	UID                string `json:"uid"`
	Inventory          string `json:"inventory"`
	ReadBlock5         string `json:"read_block_5"`
	WriteBlock3        string `json:"write_block_3"`
	SystemInfo         string `json:"system_info"`
	SecurityStatus0to8 string `json:"security_status_0_8"`
	Responses          []struct {
		Name   string `json:"name"`
		Bytes  string `json:"bytes"`
		Expect struct {
			UID        string `json:"uid"`
			BlockCount int    `json:"block_count"`
			BlockSize  int    `json:"block_size"`
			ICRef      *int   `json:"ic_ref"`
			TagError   *int   `json:"tag_error"`
			Locked     []int  `json:"locked"`
		} `json:"expect"`
	} `json:"responses"`
}

// SerialFrame is an entry of "serial.frames".
type SerialFrame struct {
	Name    string `json:"name"`
	Frame   string `json:"frame"`
	Type    byte   `json:"type"`
	Payload string `json:"payload"`
}

// Vectors is the content of vectors.json.
type Vectors struct {
	Tags   map[string]TagSpec `json:"tags"`
	Frames FrameVectors       `json:"frames"`
	Read   []ReadCase         `json:"read"`
	Write  []WriteCase        `json:"write"`
	Serial struct {
		CRCCheck string        `json:"crc_check"`
		Frames   []SerialFrame `json:"frames"`
	} `json:"serial"`
}

// VectorsPath is where vectors.json lives, relative to a package directory of
// openprinttag-connect/internal/nfcv (and nfcv/nfcvtest: add one more "../").
const VectorsPath = "../../../docs/multi-reader/test-vectors/vectors.json"

// LoadVectors reads vectors.json from path. The error wraps os.ErrNotExist
// when the file is not there (the module built on its own, without the docs).
func LoadVectors(path string) (*Vectors, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v Vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &v, nil
}

// ---------------------------------------------------------------------- tag --

// Tag is a simulated ISO 15693 tag; it implements nfcv.Transceiver at frame level.
type Tag struct {
	mu         sync.Mutex
	Present    bool
	UID        []byte // canonical
	BlockSize  int
	BlockCount int
	ICRef      int
	Mem        []byte
	Locked     map[int]bool
	faults     Faults
	readErrs   int // transport errors left for the read fault
	writeErrs  int
	Attempts   []int // every write single block command received, in order
}

// NewTag builds the tag of a vector (nil spec = no tag in the field).
func NewTag(spec *TagSpec, f Faults) *Tag {
	t := &Tag{faults: f, Locked: map[int]bool{}}
	if spec == nil {
		return t
	}
	t.Present = true
	t.UID = Hex(spec.UID)
	t.BlockSize, t.BlockCount, t.ICRef = spec.BlockSize, spec.BlockCount, spec.ICRef
	t.Mem = spec.Memory.Bytes()
	for _, b := range f.Locked {
		t.Locked[b] = true
	}
	if f.ReadTransportErrors != nil {
		t.readErrs = f.ReadTransportErrors.Times
	}
	if f.WriteTransportErrors != nil {
		t.writeErrs = f.WriteTransportErrors.Times
	}
	return t
}

func rev(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[len(b)-1-i] = c
	}
	return out
}

// Transceive implements nfcv.Transceiver.
func (t *Tag) Transceive(_ context.Context, frame []byte, _ time.Duration) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.Present || len(frame) < 2 {
		return nil, nfcv.ErrNoResponse
	}
	flags, cmd := frame[0], frame[1]
	if cmd == 0x01 { // inventory, not addressed
		if flags == 0x26 && len(frame) == 3 {
			return append([]byte{0x00, 0x00}, rev(t.UID)...), nil
		}
		return nil, nfcv.ErrNoResponse
	}
	if flags != 0x22 || len(frame) < 10 || !bytes.Equal(frame[2:10], rev(t.UID)) {
		return nil, nfcv.ErrNoResponse
	}
	args := frame[10:]
	tagErr := func(code byte) ([]byte, error) { return []byte{0x01, code}, nil }
	switch cmd {
	case 0x2B: // system info
		bs, bc := t.BlockSize-1, t.BlockCount-1
		return append(append([]byte{0x00, 0x0F}, rev(t.UID)...), 0x00, 0x00, byte(bc), byte(bs), byte(t.ICRef)), nil
	case 0x20: // read single block
		if len(args) != 1 || int(args[0]) >= t.BlockCount {
			return tagErr(0x10)
		}
		blk := int(args[0])
		if f := t.faults.ReadTransportErrors; f != nil && f.Block == blk && t.readErrs > 0 {
			t.readErrs--
			return nil, nfcv.ErrLink
		}
		if f := t.faults.ReadTagError; f != nil && f.Block == blk {
			return tagErr(f.Code)
		}
		return append([]byte{0x00}, t.Mem[blk*t.BlockSize:(blk+1)*t.BlockSize]...), nil
	case 0x21: // write single block
		if len(args) != 1+t.BlockSize || int(args[0]) >= t.BlockCount {
			return tagErr(0x10)
		}
		blk := int(args[0])
		t.Attempts = append(t.Attempts, blk)
		if f := t.faults.WriteTransportErrors; f != nil && f.Block == blk && t.writeErrs > 0 {
			t.writeErrs--
			return nil, nfcv.ErrNoResponse
		}
		if f := t.faults.WriteTagError; f != nil && f.Block == blk {
			return tagErr(f.Code)
		}
		if t.Locked[blk] {
			return tagErr(0x12)
		}
		data := bytes.Clone(args[1:])
		if t.faults.CorruptWrite != nil && *t.faults.CorruptWrite == blk {
			data[0] ^= 0xFF
		}
		copy(t.Mem[blk*t.BlockSize:], data)
		return []byte{0x00}, nil
	case 0x2C: // security status
		if len(args) != 2 {
			return tagErr(0x10)
		}
		first, count := int(args[0]), int(args[1])+1
		out := []byte{0x00}
		for i := first; i < first+count; i++ {
			if t.Locked[i] {
				out = append(out, 0x01)
			} else {
				out = append(out, 0x00)
			}
		}
		return out, nil
	}
	return tagErr(0x01) // command not supported
}

// ------------------------------------------------------------------- reader --

// ServeReader plays a serial reader (READER-PROTOCOL.md) on rw: INFO is
// answered with name, TRANSCEIVE is passed to tr. It returns when rw fails or closes.
func ServeReader(rw io.ReadWriter, name string, tr interface {
	Transceive(ctx context.Context, frame []byte, timeout time.Duration) ([]byte, error)
}) {
	var dec nfcv.FrameDecoder
	buf := make([]byte, 512)
	for {
		n, err := rw.Read(buf)
		for _, f := range dec.Feed(buf[:n]) {
			var out []byte
			switch f.Type {
			case nfcv.TypeInfo:
				out = nfcv.EncodeFrame(nfcv.TypeInfoRsp, append([]byte{nfcv.ProtoVersion, 0, 0}, name...))
			case nfcv.TypeTransceive:
				if len(f.Payload) < 3 {
					out = nfcv.EncodeFrame(nfcv.TypeError, append([]byte{1}, "short TRANSCEIVE"...))
					break
				}
				ms := binary.LittleEndian.Uint16(f.Payload[:2])
				resp, terr := tr.Transceive(context.Background(), f.Payload[2:], time.Duration(ms)*time.Millisecond)
				switch {
				case terr == nil:
					out = nfcv.EncodeFrame(nfcv.TypeTransceiveRsp, append([]byte{nfcv.StatusOK}, resp...))
				case errors.Is(terr, nfcv.ErrNoResponse):
					out = nfcv.EncodeFrame(nfcv.TypeTransceiveRsp, []byte{nfcv.StatusNoResponse})
				default:
					out = nfcv.EncodeFrame(nfcv.TypeTransceiveRsp, []byte{nfcv.StatusLinkError})
				}
			}
			if out != nil {
				if _, werr := rw.Write(out); werr != nil {
					return
				}
			}
		}
		if err != nil {
			return
		}
	}
}
