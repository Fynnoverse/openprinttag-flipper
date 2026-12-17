package nfcv

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// The serial reader protocol of docs/multi-reader/READER-PROTOCOL.md (draft
// v0): framing with CRC-16, INFO and TRANSCEIVE.
const (
	sof        = 0xA5
	maxPayload = 1024

	// Frame types, host to reader.
	TypeInfo       = 0x01
	TypeTransceive = 0x02
	// Frame types, reader to host.
	TypeInfoRsp       = 0x81
	TypeTransceiveRsp = 0x82
	TypeError         = 0xE0

	// TRANSCEIVE_RSP status.
	StatusOK          = 0
	StatusNoResponse  = 1
	StatusLinkError   = 2
	StatusBusy        = 3
	StatusUnsupported = 4

	// ProtoVersion is the protocol version this implementation speaks.
	ProtoVersion = 0
)

// CRC16 is CRC-16/CCITT-FALSE (poly 0x1021, init 0xFFFF).
func CRC16(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, c := range b {
		crc ^= uint16(c) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// Frame is one decoded message of the serial protocol.
type Frame struct {
	Type    byte
	Payload []byte
}

// EncodeFrame builds the wire bytes: A5, len (u16 LE), type, payload, CRC (u16 LE).
func EncodeFrame(typ byte, payload []byte) []byte {
	body := make([]byte, 0, 3+len(payload))
	body = binary.LittleEndian.AppendUint16(body, uint16(1+len(payload)))
	body = append(body, typ)
	body = append(body, payload...)
	out := append([]byte{sof}, body...)
	return binary.LittleEndian.AppendUint16(out, CRC16(body))
}

// FrameDecoder cuts frames out of a byte stream. A wrong CRC or an
// impossible length drops one byte and looks for the next start byte.
type FrameDecoder struct{ buf []byte }

// Feed adds bytes and returns the frames that are complete now.
func (d *FrameDecoder) Feed(p []byte) []Frame {
	d.buf = append(d.buf, p...)
	var out []Frame
	for {
		i := 0
		for i < len(d.buf) && d.buf[i] != sof {
			i++
		}
		d.buf = d.buf[i:]
		if len(d.buf) < 3 {
			return out
		}
		n := int(binary.LittleEndian.Uint16(d.buf[1:3]))
		if n < 1 || n > 1+maxPayload {
			d.buf = d.buf[1:]
			continue
		}
		total := 1 + 2 + n + 2
		if len(d.buf) < total {
			return out
		}
		body := d.buf[1 : 3+n]
		if binary.LittleEndian.Uint16(d.buf[3+n:total]) != CRC16(body) {
			d.buf = d.buf[1:]
			continue
		}
		out = append(out, Frame{Type: body[2], Payload: append([]byte(nil), body[3:]...)})
		d.buf = d.buf[total:]
	}
}

// ReaderInfo is the answer to INFO.
type ReaderInfo struct {
	Proto        int
	Capabilities uint16
	Name         string
}

// ParseInfo parses the payload of an INFO_RSP.
func ParseInfo(payload []byte) (*ReaderInfo, error) {
	if len(payload) < 3 {
		return nil, errorf(nil, "The reader sent a malformed INFO answer.")
	}
	return &ReaderInfo{
		Proto:        int(payload[0]),
		Capabilities: binary.LittleEndian.Uint16(payload[1:3]),
		Name:         strings.ToValidUTF8(string(payload[3:]), "�"),
	}, nil
}

// SerialTransceiver speaks the serial reader protocol over a byte stream
// (a serial port) and is a Transceiver.
type SerialTransceiver struct {
	rwc    io.ReadWriteCloser
	frames chan Frame
	done   chan struct{}
	once   sync.Once
	mu     sync.Mutex // one request at a time
	errMu  sync.Mutex
	err    error
}

// NewSerialTransceiver starts reading from rwc; Close closes it.
func NewSerialTransceiver(rwc io.ReadWriteCloser) *SerialTransceiver {
	s := &SerialTransceiver{rwc: rwc, frames: make(chan Frame, 16), done: make(chan struct{})}
	go s.read()
	return s
}

func (s *SerialTransceiver) read() {
	var dec FrameDecoder
	buf := make([]byte, 512)
	for {
		n, err := s.rwc.Read(buf)
		for _, f := range dec.Feed(buf[:n]) {
			select {
			case s.frames <- f:
			default: // nobody waits; keep the newest
				select {
				case <-s.frames:
				default:
				}
				s.frames <- f
			}
		}
		if err != nil {
			s.shutdown(err)
			return
		}
	}
}

func (s *SerialTransceiver) shutdown(err error) {
	s.once.Do(func() {
		s.errMu.Lock()
		s.err = err
		s.errMu.Unlock()
		close(s.done)
	})
}

// Done is closed when the link is gone (closed or lost).
func (s *SerialTransceiver) Done() <-chan struct{} { return s.done }

// Close closes the port.
func (s *SerialTransceiver) Close() error {
	s.shutdown(nil)
	return s.rwc.Close()
}

func (s *SerialTransceiver) gone() error {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if s.err != nil && !errors.Is(s.err, io.EOF) {
		return errorf(s.err, "The reader connection was lost: %v", s.err)
	}
	return errorf(nil, "The reader connection was closed.")
}

// request sends one frame and waits for the answer of type want (or ERROR).
func (s *SerialTransceiver) request(ctx context.Context, typ byte, payload []byte, want byte, wait time.Duration) (Frame, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for { // stale answers of an earlier, abandoned request
		select {
		case <-s.frames:
			continue
		default:
		}
		break
	}
	if _, err := s.rwc.Write(EncodeFrame(typ, payload)); err != nil {
		s.shutdown(err)
		return Frame{}, s.gone()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for {
		select {
		case f := <-s.frames:
			switch f.Type {
			case want:
				return f, nil
			case TypeError:
				text := ""
				if len(f.Payload) > 1 {
					text = strings.ToValidUTF8(string(f.Payload[1:]), "�")
				}
				return Frame{}, errorf(nil, "The reader refused the request: %s", text)
			}
		case <-timer.C:
			return Frame{}, fmt.Errorf("the reader did not answer: %w", ErrLink)
		case <-s.done:
			return Frame{}, s.gone()
		case <-ctx.Done():
			return Frame{}, ctx.Err()
		}
	}
}

// Info asks the reader who it is. A reader that does not answer with a valid
// INFO_RSP of a protocol version this code knows is not used.
func (s *SerialTransceiver) Info(ctx context.Context) (*ReaderInfo, error) {
	f, err := s.request(ctx, TypeInfo, nil, TypeInfoRsp, time.Second)
	if err != nil {
		return nil, err
	}
	info, err := ParseInfo(f.Payload)
	if err != nil {
		return nil, err
	}
	if info.Proto != ProtoVersion {
		return nil, errorf(nil, "The reader speaks protocol version %d; this program knows version %d.", info.Proto, ProtoVersion)
	}
	return info, nil
}

// Transceive implements Transceiver.
func (s *SerialTransceiver) Transceive(ctx context.Context, frame []byte, timeout time.Duration) ([]byte, error) {
	if len(frame) == 0 || len(frame)+2 > maxPayload {
		return nil, errorf(nil, "The frame has an unsupported length.")
	}
	ms := timeout.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	if ms > 0xFFFF {
		ms = 0xFFFF
	}
	payload := binary.LittleEndian.AppendUint16(nil, uint16(ms))
	payload = append(payload, frame...)
	f, err := s.request(ctx, TypeTransceive, payload, TypeTransceiveRsp, timeout+time.Second)
	if err != nil {
		return nil, err
	}
	if len(f.Payload) < 1 {
		return nil, fmt.Errorf("the reader sent an empty TRANSCEIVE answer: %w", ErrLink)
	}
	switch f.Payload[0] {
	case StatusOK:
		return f.Payload[1:], nil
	case StatusNoResponse:
		return nil, ErrNoResponse
	case StatusLinkError, StatusBusy:
		return nil, ErrLink
	default:
		return nil, errorf(nil, "The reader does not support this request (status %d).", f.Payload[0])
	}
}
