package nfcv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"
)

// Transceiver moves one ISO 15693 frame (flags, command, parameters, no CRC)
// to the tag and returns the tag's answer frame (no CRC). The error is
// ErrNoResponse or ErrLink (wrapped) for transport problems; a tag that
// answers with its error flag set is not an error here.
type Transceiver interface {
	Transceive(ctx context.Context, frame []byte, timeout time.Duration) ([]byte, error)
}

// Limits and timing, see TAG-LAYER.md.
const (
	tries         = 3
	maxMemory     = 4096
	pollInterval  = 100 * time.Millisecond
	inventoryWait = 50 * time.Millisecond
	readWait      = 100 * time.Millisecond
	writeWait     = 100 * time.Millisecond
)

// TagData is the result of ReadTag.
type TagData struct {
	UID        []byte // 8 bytes, E0 first
	BlockCount int
	BlockSize  int
	Memory     []byte
	ICRef      int // IC reference from the system info, -1 if not reported (informational)
}

// WriteResult is the result of WriteTag.
type WriteResult struct {
	UID     []byte
	Written int // blocks that changed
	Message string
}

// Layer reads and writes OpenPrintTag memory images over a Transceiver.
type Layer struct {
	T Transceiver
	// PollInterval overrides the pause between inventory attempts (default 100 ms).
	PollInterval time.Duration
}

func (l *Layer) poll() time.Duration {
	if l.PollInterval > 0 {
		return l.PollInterval
	}
	return pollInterval
}

// exchange sends frame, retrying transport errors up to 3 times in all; a
// tag error is returned at once.
func (l *Layer) exchange(ctx context.Context, frame []byte, wait time.Duration) ([]byte, error) {
	var err error
	for i := 0; i < tries; i++ {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		var resp []byte
		resp, err = l.T.Transceive(ctx, frame, wait)
		if err == nil {
			var data []byte
			data, err = splitResponse(resp)
			if err == nil || !IsTransport(err) {
				return data, err
			}
		}
		if !IsTransport(err) {
			return nil, err
		}
	}
	return nil, err
}

// waitTag polls inventory until a tag answers or timeout passes.
func (l *Layer) waitTag(ctx context.Context, timeout time.Duration) ([]byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		resp, err := l.T.Transceive(ctx, InventoryFrame(), inventoryWait)
		if err == nil {
			uid, perr := ParseInventory(resp)
			if perr == nil {
				return uid, nil
			}
			var te *TagError
			if !IsTransport(perr) && !errors.As(perr, &te) {
				return nil, perr // not an ISO 15693 tag
			}
		} else if !IsTransport(err) {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !time.Now().Before(deadline) {
			return nil, ErrNoTag
		}
		select {
		case <-time.After(l.poll()):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (l *Layer) systemInfo(ctx context.Context, uid []byte) (*SystemInfo, error) {
	var si *SystemInfo
	var err error
	for i := 0; i < tries; i++ {
		var resp []byte
		resp, err = l.T.Transceive(ctx, SystemInfoFrame(uid), readWait)
		if err == nil {
			si, err = ParseSystemInfo(resp)
			if err == nil {
				break
			}
		}
		if !IsTransport(err) {
			return nil, errorf(err, "The tag did not report its size (%v).", err)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, errorf(err, "The tag did not report its size. Hold the tag still.")
	}
	if si.BlockCount == 0 || si.BlockSize == 0 {
		return nil, errorf(nil, "The tag did not report its size.")
	}
	if si.BlockSize > 32 || si.BlockCount > 256 || si.BlockSize*si.BlockCount > maxMemory {
		return nil, errorf(nil, "Unsupported tag layout (%d blocks of %d bytes).", si.BlockCount, si.BlockSize)
	}
	if !bytes.Equal(si.UID, uid) {
		return nil, errorf(nil, "The tag changed while it was read. Hold the tag still.")
	}
	return si, nil
}

func tagErrText(err error) string {
	var te *TagError
	if errors.As(err, &te) {
		return fmt.Sprintf(" (tag error 0x%02X)", te.Code)
	}
	return ". Hold the tag still."
}

func (l *Layer) readBlock(ctx context.Context, uid []byte, n int) ([]byte, error) {
	data, err := l.exchange(ctx, ReadBlockFrame(uid, n), readWait)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errorf(err, "Read block %d failed%s", n, tagErrText(err))
	}
	return data, nil
}

func (l *Layer) readMemory(ctx context.Context, uid []byte, si *SystemInfo) ([]byte, error) {
	mem := make([]byte, 0, si.BlockCount*si.BlockSize)
	for n := 0; n < si.BlockCount; n++ {
		b, err := l.readBlock(ctx, uid, n)
		if err != nil {
			return nil, err
		}
		if len(b) != si.BlockSize {
			return nil, errorf(ErrLink, "Read block %d failed. Hold the tag still.", n)
		}
		mem = append(mem, b...)
	}
	return mem, nil
}

// ReadTag waits up to timeout for a tag and reads its whole memory.
func (l *Layer) ReadTag(ctx context.Context, timeout time.Duration) (*TagData, error) {
	uid, err := l.waitTag(ctx, timeout)
	if err != nil {
		return nil, err
	}
	si, err := l.systemInfo(ctx, uid)
	if err != nil {
		return nil, err
	}
	mem, err := l.readMemory(ctx, uid, si)
	if err != nil {
		return nil, err
	}
	return &TagData{UID: uid, BlockCount: si.BlockCount, BlockSize: si.BlockSize, Memory: mem, ICRef: si.ICRef}, nil
}

// WriteTag waits up to timeout for a tag and writes image to it. A non-nil
// uidCheck (up to 8 bytes, zero padded) refuses any other tag. Only the
// blocks that differ are written, each one is read back.
func (l *Layer) WriteTag(ctx context.Context, image, uidCheck []byte, timeout time.Duration) (*WriteResult, error) {
	if len(uidCheck) > UIDLen {
		return nil, errorf(nil, "The tag UID is too long (%d bytes, at most 8).", len(uidCheck))
	}
	uid, err := l.waitTag(ctx, timeout)
	if err != nil {
		return nil, err
	}
	if uidCheck != nil {
		want := make([]byte, UIDLen)
		copy(want, uidCheck)
		if !bytes.Equal(want, uid) {
			return nil, errorf(nil, "Different tag (UID mismatch)")
		}
	}
	si, err := l.systemInfo(ctx, uid)
	if err != nil {
		return nil, err
	}
	cur, err := l.readMemory(ctx, uid, si)
	if err != nil {
		return nil, err
	}
	bs, bc := si.BlockSize, si.BlockCount

	target := bytes.Clone(cur)
	n := min(len(image), bc*bs)
	n -= n % bs
	copy(target, image[:n])
	if bs == 4 && bc == 80 { // ICODE SLIX2: never touch the counter block
		copy(target[79*4:], cur[79*4:])
	}

	locked := make([]bool, bc)
	if data, err := l.exchange(ctx, SecurityStatusFrame(uid, 0, bc), readWait); err == nil {
		if len(data) >= bc {
			for i := range locked {
				locked[i] = data[i]&0x01 != 0
			}
		}
	} else if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	written := 0
	for i := 0; i < bc; i++ {
		want, have := target[i*bs:(i+1)*bs], cur[i*bs:(i+1)*bs]
		if bytes.Equal(want, have) {
			continue
		}
		if locked[i] {
			return nil, errorf(nil, "Block %d is locked.\nNothing more written.", i)
		}
		if _, err := l.exchange(ctx, WriteBlockFrame(uid, i, want), writeWait); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errorf(err, "Write block %d failed%s", i, tagErrText(err))
		}
		back, err := l.exchange(ctx, ReadBlockFrame(uid, i), readWait)
		if err != nil || !bytes.Equal(back, want) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errorf(err, "Verify of block %d failed", i)
		}
		written++
	}

	msg := "Tag already up to date."
	if written > 0 {
		msg = fmt.Sprintf("%d block(s) written and verified.", written)
	}
	return &WriteResult{UID: uid, Written: written, Message: msg}, nil
}
