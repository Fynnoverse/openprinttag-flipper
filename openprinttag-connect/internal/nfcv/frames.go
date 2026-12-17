package nfcv

import "fmt"

// ISO 15693 frames without CRC, addressed mode (TAG-LAYER.md, "ISO 15693 frames used").
const (
	flagsAddressed = 0x22 // high data rate + address flag
	flagsInventory = 0x26 // high data rate + inventory flag + 1 slot

	cmdInventory   = 0x01
	cmdReadSingle  = 0x20
	cmdWriteSingle = 0x21
	cmdSystemInfo  = 0x2B
	cmdSecurity    = 0x2C
)

// UIDLen is the length of an ISO 15693 UID.
const UIDLen = 8

// Reverse returns b reversed; the UID is LSB first inside frames and MSB
// first (E0 first) everywhere else.
func Reverse(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[len(b)-1-i] = c
	}
	return out
}

func addressed(cmd byte, uid []byte, params ...byte) []byte {
	f := make([]byte, 0, 2+UIDLen+len(params))
	f = append(f, flagsAddressed, cmd)
	f = append(f, Reverse(uid)...)
	return append(f, params...)
}

// InventoryFrame asks every tag in the field to answer (one slot).
func InventoryFrame() []byte { return []byte{flagsInventory, cmdInventory, 0x00} }

// SystemInfoFrame is GET SYSTEM INFORMATION.
func SystemInfoFrame(uid []byte) []byte { return addressed(cmdSystemInfo, uid) }

// ReadBlockFrame is READ SINGLE BLOCK.
func ReadBlockFrame(uid []byte, block int) []byte {
	return addressed(cmdReadSingle, uid, byte(block))
}

// WriteBlockFrame is WRITE SINGLE BLOCK.
func WriteBlockFrame(uid []byte, block int, data []byte) []byte {
	return addressed(cmdWriteSingle, uid, append([]byte{byte(block)}, data...)...)
}

// SecurityStatusFrame is GET MULTIPLE BLOCK SECURITY STATUS for count
// (1..256) blocks from first.
func SecurityStatusFrame(uid []byte, first, count int) []byte {
	return addressed(cmdSecurity, uid, byte(first), byte(count-1))
}

// splitResponse checks the flags byte of an answer frame: it returns the
// data behind it, or a *TagError when the error flag is set.
func splitResponse(resp []byte) ([]byte, error) {
	if len(resp) == 0 {
		return nil, fmt.Errorf("empty answer: %w", ErrLink)
	}
	if resp[0]&0x01 != 0 {
		te := &TagError{}
		if len(resp) > 1 {
			te.Code = resp[1]
		}
		return nil, te
	}
	return resp[1:], nil
}

// uidFromFrame turns a UID as it travels in a frame (LSB first) into the
// canonical order and checks that it is an ISO 15693 UID (starts with E0).
func uidFromFrame(b []byte) ([]byte, error) {
	if len(b) < UIDLen {
		return nil, errorf(ErrLink, "The tag sent a truncated UID.")
	}
	uid := Reverse(b[:UIDLen])
	if uid[0] != 0xE0 {
		return nil, errorf(nil, "Not an ISO 15693 tag (UID %X).", uid)
	}
	return uid, nil
}

// ParseInventory returns the canonical UID of an inventory answer.
func ParseInventory(resp []byte) ([]byte, error) {
	data, err := splitResponse(resp)
	if err != nil {
		return nil, err
	}
	if len(data) < 1+UIDLen { // dsfid, UID
		return nil, fmt.Errorf("inventory answer too short: %w", ErrLink)
	}
	return uidFromFrame(data[1:])
}

// SystemInfo is what GET SYSTEM INFORMATION reports.
type SystemInfo struct {
	UID        []byte
	BlockCount int // 0 when the tag did not report its memory size
	BlockSize  int
	ICRef      int // -1 when not reported
}

// ParseSystemInfo parses a GET SYSTEM INFORMATION answer.
func ParseSystemInfo(resp []byte) (*SystemInfo, error) {
	data, err := splitResponse(resp)
	if err != nil {
		return nil, err
	}
	if len(data) < 1+UIDLen {
		return nil, fmt.Errorf("system info answer too short: %w", ErrLink)
	}
	info := data[0]
	uid, err := uidFromFrame(data[1:])
	if err != nil {
		return nil, err
	}
	si := &SystemInfo{UID: uid, ICRef: -1}
	rest := data[1+UIDLen:]
	take := func(n int) ([]byte, bool) {
		if len(rest) < n {
			return nil, false
		}
		b := rest[:n]
		rest = rest[n:]
		return b, true
	}
	if info&0x01 != 0 { // DSFID
		if _, ok := take(1); !ok {
			return nil, fmt.Errorf("system info answer too short: %w", ErrLink)
		}
	}
	if info&0x02 != 0 { // AFI
		if _, ok := take(1); !ok {
			return nil, fmt.Errorf("system info answer too short: %w", ErrLink)
		}
	}
	if info&0x04 != 0 { // memory size
		b, ok := take(2)
		if !ok {
			return nil, fmt.Errorf("system info answer too short: %w", ErrLink)
		}
		si.BlockCount = int(b[0]) + 1
		si.BlockSize = int(b[1]&0x1F) + 1
	}
	if info&0x08 != 0 { // IC reference
		b, ok := take(1)
		if !ok {
			return nil, fmt.Errorf("system info answer too short: %w", ErrLink)
		}
		si.ICRef = int(b[0])
	}
	return si, nil
}

// ParseSecurityStatus returns, for count blocks, whether each is locked.
func ParseSecurityStatus(resp []byte, count int) ([]bool, error) {
	data, err := splitResponse(resp)
	if err != nil {
		return nil, err
	}
	if len(data) < count {
		return nil, fmt.Errorf("security status answer too short: %w", ErrLink)
	}
	locked := make([]bool, count)
	for i := range locked {
		locked[i] = data[i]&0x01 != 0
	}
	return locked, nil
}
