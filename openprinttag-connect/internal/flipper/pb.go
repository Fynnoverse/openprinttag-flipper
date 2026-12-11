package flipper

import (
	"errors"
	"fmt"
)

// PB_Main field numbers (flipperzero-protobuf/flipper.proto).
const (
	fCommandID              = 1
	fCommandStatus          = 2
	fHasNext                = 3
	fEmpty                  = 4
	fPingRequest            = 5
	fPingResponse           = 6
	fAppStartRequest        = 16
	fAppLockStatusRequest   = 17
	fAppLockStatusResponse  = 18
	fAppExitRequest         = 47
	fAppStateResponse       = 58
	fAppGetErrorRequest     = 63
	fAppGetErrorResponse    = 64
	fAppDataExchange        = 65
	fDesktopIsLockedRequest = 66
)

// PB_Main.CommandStatus values used here.
const (
	StatusOK                   = 0
	StatusError                = 1
	StatusErrorDecode          = 2
	StatusErrorNotImplemented  = 3
	StatusErrorBusy            = 4
	StatusErrorInvalidParams   = 15
	StatusErrorAppCantStart    = 16
	StatusErrorAppSystemLocked = 17
	StatusErrorAppNotRunning   = 21
	StatusErrorAppCmdError     = 22
)

var statusNames = map[uint64]string{
	0:  "OK",
	1:  "ERROR",
	2:  "ERROR_DECODE",
	3:  "ERROR_NOT_IMPLEMENTED",
	4:  "ERROR_BUSY",
	14: "ERROR_CONTINUOUS_COMMAND_INTERRUPTED",
	15: "ERROR_INVALID_PARAMETERS",
	16: "ERROR_APP_CANT_START",
	17: "ERROR_APP_SYSTEM_LOCKED",
	21: "ERROR_APP_NOT_RUNNING",
	22: "ERROR_APP_CMD_ERROR",
}

// AppState values of PB_App.AppStateResponse.
const (
	AppClosed  = 0
	AppStarted = 1
)

// maxFrame bounds a single RPC message; anything larger means the stream is
// out of sync.
const maxFrame = 64 * 1024

var (
	errTruncated   = errors.New("truncated varint")
	errVarintLong  = errors.New("varint too long")
	errBadWireType = errors.New("unsupported protobuf wire type")
)

func appendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// readVarint decodes a varint at buf[pos:]. It returns errTruncated when more
// bytes are needed.
func readVarint(buf []byte, pos int) (uint64, int, error) {
	var v uint64
	for shift := uint(0); ; shift += 7 {
		if shift > 63 {
			return 0, pos, errVarintLong
		}
		if pos >= len(buf) {
			return 0, pos, errTruncated
		}
		b := buf[pos]
		pos++
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v, pos, nil
		}
	}
}

func pbVarint(b []byte, num int, v uint64) []byte {
	b = appendVarint(b, uint64(num)<<3)
	return appendVarint(b, v)
}

func pbBytes(b []byte, num int, data []byte) []byte {
	b = appendVarint(b, uint64(num)<<3|2)
	b = appendVarint(b, uint64(len(data)))
	return append(b, data...)
}

// pbField is one decoded protobuf field. Varint fields use V, LEN/fixed
// fields use B.
type pbField struct {
	Num  int
	Wire int
	V    uint64
	B    []byte
}

type pbFields []pbField

func pbParse(buf []byte) (pbFields, error) {
	var out pbFields
	pos := 0
	for pos < len(buf) {
		key, p, err := readVarint(buf, pos)
		if err != nil {
			return nil, err
		}
		pos = p
		f := pbField{Num: int(key >> 3), Wire: int(key & 7)}
		switch f.Wire {
		case 0:
			f.V, pos, err = readVarint(buf, pos)
			if err != nil {
				return nil, err
			}
		case 2:
			var n uint64
			n, pos, err = readVarint(buf, pos)
			if err != nil {
				return nil, err
			}
			if n > uint64(len(buf)-pos) {
				return nil, fmt.Errorf("field %d: length %d exceeds message", f.Num, n)
			}
			f.B = buf[pos : pos+int(n)]
			pos += int(n)
		case 1, 5:
			n := 8
			if f.Wire == 5 {
				n = 4
			}
			if pos+n > len(buf) {
				return nil, fmt.Errorf("field %d: truncated fixed value", f.Num)
			}
			f.B = buf[pos : pos+n]
			pos += n
		default:
			return nil, fmt.Errorf("%w %d", errBadWireType, f.Wire)
		}
		out = append(out, f)
	}
	return out, nil
}

func (fs pbFields) has(num int) bool {
	for _, f := range fs {
		if f.Num == num {
			return true
		}
	}
	return false
}

// uint returns the first varint value of field num (0 if absent).
func (fs pbFields) uint(num int) uint64 {
	for _, f := range fs {
		if f.Num == num && f.Wire == 0 {
			return f.V
		}
	}
	return 0
}

// bytes returns the first LEN value of field num (nil if absent).
func (fs pbFields) bytes(num int) []byte {
	for _, f := range fs {
		if f.Num == num && f.Wire == 2 {
			return f.B
		}
	}
	return nil
}

// mainMessage builds a length-delimited PB_Main with one content field.
func mainMessage(commandID uint32, contentField int, content []byte) []byte {
	msg := pbVarint(nil, fCommandID, uint64(commandID))
	msg = pbBytes(msg, contentField, content)
	return append(appendVarint(nil, uint64(len(msg))), msg...)
}

// frameDecoder splits a byte stream into varint-length-delimited messages.
type frameDecoder struct {
	buf []byte
}

// feed appends data and returns all complete messages. On a corrupt length
// prefix the buffer is discarded and an error is returned with the messages
// decoded so far.
func (d *frameDecoder) feed(data []byte) ([][]byte, error) {
	d.buf = append(d.buf, data...)
	var msgs [][]byte
	for {
		n, pos, err := readVarint(d.buf, 0)
		if errors.Is(err, errTruncated) {
			return msgs, nil
		}
		if err == nil && n > maxFrame {
			err = fmt.Errorf("frame length %d too large", n)
		}
		if err != nil {
			d.buf = nil
			return msgs, err
		}
		if uint64(len(d.buf)-pos) < n {
			return msgs, nil
		}
		end := pos + int(n)
		msg := make([]byte, n)
		copy(msg, d.buf[pos:end])
		msgs = append(msgs, msg)
		d.buf = d.buf[end:]
		if len(d.buf) == 0 {
			d.buf = nil
		}
	}
}
