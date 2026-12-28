package flipper

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OpenPrintTag remote protocol (payload of RPC DataExchange messages), see
// openprinttag/opt_app.h.
//
//	PC -> Flipper:
//	  0x01 READ
//	  0x02 WRITE  flags(1: bit0 = check UID) uid(8) image(n)
//	  0x03 CANCEL
//	  0x04 PING
//	  0x05 REJECT text  (the PC refuses a request made on the Flipper)
//	Flipper -> PC:
//	  0x81 READ_OK   uid(8) block_count(2, LE) block_size(1) memory(n)
//	  0x82 WRITE_OK  uid(8) written_blocks(2, LE) message(text)
//	  0x84 PONG      protocol_version(1)
//	  0x85 REQUEST_READ   "Read tag" picked on the Flipper itself
//	  0x86 REQUEST_WRITE  "Write tag" picked and the warning confirmed on the Flipper
//	  0x90 STATUS    text
//	  0xE0 ERROR     text
const (
	cmdRead   = 0x01
	cmdWrite  = 0x02
	cmdCancel = 0x03
	cmdPing   = 0x04
	cmdReject = 0x05

	rspReadOK  = 0x81
	rspWriteOK = 0x82
	rspPong    = 0x84
	reqRead    = 0x85
	reqWrite   = 0x86
	rspStatus  = 0x90
	rspError   = 0xE0
)

// DefaultAppPath is where the OpenPrintTag app is installed on the SD card.
const DefaultAppPath = "/ext/apps/NFC/openprinttag.fap"

// Timeouts used when the caller's context has no deadline.
const (
	DefaultStartTimeout = 5 * time.Second  // per step of StartApp
	DefaultTagTimeout   = 30 * time.Second // ReadTag / WriteTag
)

// TagData is the result of ReadTag.
type TagData struct {
	UID        []byte // 8 bytes
	BlockCount int
	BlockSize  int
	Memory     []byte
}

// WriteResult is the result of WriteTag.
type WriteResult struct {
	UID     []byte // 8 bytes, the tag that was written
	Written int    // number of blocks written
	Message string // text from the app
}

// Device is the openprinttag.fap app running in PC mode.
type Device struct {
	rpc *RPC
	// OnStatus, if set, receives the STATUS (0x90) texts of the app, e.g.
	// "Place the tag on the Flipper". It is called from the goroutine running
	// ReadTag / WriteTag / StartApp.
	OnStatus func(text string)
	// OnRequest, if set, is called with "read" or "write" when the user picked
	// it on the Flipper itself (a write was confirmed there). It runs on the
	// goroutine reading the Flipper's messages and must not block.
	OnRequest func(kind string)
	sem       chan struct{}
	inbox     chan []byte // the app's answers, without the requests
}

// NewDevice wraps an RPC session. onStatus may be nil.
func NewDevice(rpc *RPC, onStatus func(string)) *Device {
	d := &Device{rpc: rpc, OnStatus: onStatus, sem: make(chan struct{}, 1), inbox: make(chan []byte, 64)}
	go d.pump()
	return d
}

// pump is the only reader of the Flipper's messages: requests made on the
// Flipper go to OnRequest, everything else to the operation that waits.
func (d *Device) pump() {
	for {
		select {
		case msg := <-d.rpc.Exchange():
			if len(msg) > 0 && (msg[0] == reqRead || msg[0] == reqWrite) {
				if d.OnRequest != nil {
					kind := "read"
					if msg[0] == reqWrite {
						kind = "write"
					}
					d.OnRequest(kind)
				}
				continue
			}
			select {
			case d.inbox <- msg:
			default: // nobody reads; the oldest answer is stale anyway
				select {
				case <-d.inbox:
				default:
				}
				select {
				case d.inbox <- msg:
				default:
				}
			}
		case <-d.rpc.Done():
			return
		}
	}
}

// Reject tells the Flipper that its request is refused; text is shown there.
func (d *Device) Reject(ctx context.Context, text string) {
	if len(text) > 60 {
		text = strings.ToValidUTF8(text[:60], "")
	}
	cctx, cancel := withDefaultTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = d.rpc.DataExchange(cctx, append([]byte{cmdReject}, text...))
}

func (d *Device) drainInbox() {
	for {
		select {
		case <-d.inbox:
		default:
			return
		}
	}
}

// RPC returns the underlying session.
func (d *Device) RPC() *RPC { return d.rpc }

// Busy reports whether a tag operation (or StartApp) is in progress.
func (d *Device) Busy() bool { return len(d.sem) > 0 }

func (d *Device) acquire(ctx context.Context) error {
	select {
	case d.sem <- struct{}{}:
		return nil
	default:
	}
	select {
	case d.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ErrBusy
	}
}

func (d *Device) release() { <-d.sem }

// StartApp starts the app in PC mode (argument "RPC"), waits until it runs
// and pings it. It returns the remote protocol version. An empty path means
// DefaultAppPath.
func (d *Device) StartApp(ctx context.Context, path string) (int, error) {
	if path == "" {
		path = DefaultAppPath
	}
	if err := d.acquire(ctx); err != nil {
		return 0, err
	}
	defer d.release()

	d.rpc.drain()
	d.drainInbox()
	if err := d.rpc.AppStart(ctx, path, "RPC"); err != nil {
		return 0, d.startError(ctx, path, err)
	}

	sctx, cancel := withDefaultTimeout(ctx, DefaultStartTimeout)
	defer cancel()
	select {
	case st := <-d.rpc.AppStates():
		if st != AppStarted {
			return 0, ErrAppClosed
		}
	case <-d.rpc.Done():
		return 0, d.rpc.Err()
	case <-sctx.Done():
		if ctx.Err() != nil {
			return 0, ctxError(ctx)
		}
		return 0, ErrAppNotPCMode
	}

	return d.ping(ctx)
}

func (d *Device) startError(ctx context.Context, path string, err error) error {
	st, ok := statusOf(err)
	if !ok {
		return err
	}
	switch st {
	case StatusErrorAppSystemLocked:
		return ErrAppRunning
	case StatusErrorInvalidParams:
		return fmt.Errorf("%w (%s)", ErrAppNotFound, path)
	}
	qctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if locked, lerr := d.rpc.DesktopLocked(qctx); lerr == nil && locked {
		return ErrFlipperLocked
	}
	if st == StatusErrorAppCantStart {
		return fmt.Errorf("The OpenPrintTag app could not be started (%s). It may not match the Flipper firmware, install it again from https://fynnoverse.github.io/openprinttag-flipper/.", path)
	}
	return fmt.Errorf("The OpenPrintTag app could not be started: %w", err)
}

// Ping sends the app-level PING and returns the protocol version from PONG.
func (d *Device) Ping(ctx context.Context) (int, error) {
	if err := d.acquire(ctx); err != nil {
		return 0, err
	}
	defer d.release()
	return d.ping(ctx)
}

func (d *Device) ping(ctx context.Context) (int, error) {
	pctx, cancel := withDefaultTimeout(ctx, DefaultStartTimeout)
	defer cancel()
	if err := d.rpc.DataExchange(pctx, []byte{cmdPing}); err != nil {
		return 0, err
	}
	rsp, err := d.wait(pctx, rspPong)
	if err != nil {
		return 0, err
	}
	if len(rsp) > 1 {
		return int(rsp[1]), nil
	}
	return 0, nil
}

// StopApp asks the app to exit. Errors are ignored when the app is not
// running anymore.
func (d *Device) StopApp(ctx context.Context) error {
	err := d.rpc.AppExit(ctx)
	if st, ok := statusOf(err); ok && st == StatusErrorAppNotRunning {
		return nil
	}
	return err
}

// Cancel aborts a pending READ or WRITE on the Flipper. Errors are ignored.
func (d *Device) Cancel(ctx context.Context) {
	cctx, cancel := withDefaultTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = d.rpc.DataExchange(cctx, []byte{cmdCancel})
}

// wait reads app messages until one of the wanted type arrives. STATUS
// texts go to OnStatus, ERROR becomes *AppError.
func (d *Device) wait(ctx context.Context, wanted ...byte) ([]byte, error) {
	for {
		select {
		case msg := <-d.inbox:
			if len(msg) == 0 {
				continue
			}
			switch msg[0] {
			case rspStatus:
				if d.OnStatus != nil {
					d.OnStatus(strings.ToValidUTF8(string(msg[1:]), "�"))
				}
				continue
			case rspError:
				return nil, &AppError{Message: strings.ToValidUTF8(string(msg[1:]), "�")}
			}
			for _, w := range wanted {
				if msg[0] == w {
					return msg, nil
				}
			}
		case <-d.rpc.Done():
			return nil, d.rpc.Err()
		case <-ctx.Done():
			return nil, ctxError(ctx)
		}
	}
}

func ctxError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrTimeout
	}
	return ctx.Err()
}

// tagOp sends a command and waits for the answer; on timeout or caller
// cancellation the pending operation is cancelled on the Flipper.
func (d *Device) tagOp(ctx context.Context, payload []byte, wanted byte) ([]byte, error) {
	if err := d.acquire(ctx); err != nil {
		return nil, err
	}
	defer d.release()
	tctx, cancel := withDefaultTimeout(ctx, DefaultTagTimeout)
	defer cancel()
	if err := d.rpc.DataExchange(tctx, payload); err != nil {
		return nil, err
	}
	msg, err := d.wait(tctx, wanted)
	if err != nil && tctx.Err() != nil && d.rpc.Err() == nil {
		d.Cancel(context.WithoutCancel(ctx))
		if errors.Is(tctx.Err(), context.DeadlineExceeded) {
			return nil, ErrNoTag
		}
	}
	return msg, err
}

// ReadTag waits for a tag on the Flipper and reads its memory.
func (d *Device) ReadTag(ctx context.Context) (*TagData, error) {
	msg, err := d.tagOp(ctx, []byte{cmdRead}, rspReadOK)
	if err != nil {
		return nil, err
	}
	p := msg[1:]
	if len(p) < 11 {
		return nil, fmt.Errorf("The Flipper sent a malformed read result (%d bytes).", len(p))
	}
	return &TagData{
		UID:        append([]byte(nil), p[0:8]...),
		BlockCount: int(p[8]) | int(p[9])<<8,
		BlockSize:  int(p[10]),
		Memory:     append([]byte(nil), p[11:]...),
	}, nil
}

// WriteTag waits for a tag and writes image to it. If uid is non-nil, the
// app refuses tags with a different UID (uid up to 8 bytes, zero padded).
func (d *Device) WriteTag(ctx context.Context, image []byte, uid []byte) (*WriteResult, error) {
	if len(uid) > 8 {
		return nil, fmt.Errorf("The tag UID is too long (%d bytes, at most 8).", len(uid))
	}
	payload := make([]byte, 0, 10+len(image))
	flags := byte(0)
	if uid != nil {
		flags = 1
	}
	payload = append(payload, cmdWrite, flags)
	var u [8]byte
	copy(u[:], uid)
	payload = append(payload, u[:]...)
	payload = append(payload, image...)

	msg, err := d.tagOp(ctx, payload, rspWriteOK)
	if err != nil {
		return nil, err
	}
	p := msg[1:]
	if len(p) < 10 {
		return nil, fmt.Errorf("The Flipper sent a malformed write result (%d bytes).", len(p))
	}
	return &WriteResult{
		UID:     append([]byte(nil), p[0:8]...),
		Written: int(p[8]) | int(p[9])<<8,
		Message: strings.ToValidUTF8(string(p[10:]), "�"),
	}, nil
}
