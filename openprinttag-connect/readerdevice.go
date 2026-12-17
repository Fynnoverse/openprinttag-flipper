package main

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv"
)

// readerDevice is any NFC-V reader other than a Flipper running the
// OpenPrintTag app: the tag layer (internal/nfcv) does what the app does on
// the Flipper. It is groundwork for docs/multi-reader/CONCEPT.md and is not
// reachable from the routes yet: openDevice only opens Flippers, on purpose,
// and a connection kind for other readers comes with an option that is off by
// default.
type readerDevice struct {
	name  string
	layer *nfcv.Layer
	close io.Closer // may be nil

	mu     sync.Mutex
	cancel context.CancelFunc // of the read or write in progress
	once   sync.Once
}

func newReaderDevice(name string, t nfcv.Transceiver, close io.Closer) *readerDevice {
	return &readerDevice{name: name, layer: &nfcv.Layer{T: t}, close: close}
}

func (r *readerDevice) Name() string    { return r.name }
func (r *readerDevice) AppVersion() int { return 0 } // no Flipper app, no app version

// begin makes the context of one read or write that Cancel can stop.
func (r *readerDevice) begin(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.cancel = cancel
	r.mu.Unlock()
	return ctx, func() {
		cancel()
		r.mu.Lock()
		r.cancel = nil
		r.mu.Unlock()
	}
}

func (r *readerDevice) ReadTag(ctx context.Context) (*tagState, error) {
	ctx, done := r.begin(ctx)
	defer done()
	t, err := r.layer.ReadTag(ctx, tagTimeout)
	if err != nil {
		return nil, err
	}
	st := &tagState{Source: "tag", Image: t.Memory, UID: t.UID, BlockCount: t.BlockCount, BlockSize: t.BlockSize}
	// A reader is not trusted to send more than a tag can hold.
	if f := checkImport(st); f != nil {
		return nil, errors.New("The reader sent a tag that is larger than a tag can be, or with a layout that does not fit its size.")
	}
	return st, nil
}

func (r *readerDevice) WriteTag(ctx context.Context, image, uid []byte) ([]byte, int, string, error) {
	ctx, done := r.begin(ctx)
	defer done()
	res, err := r.layer.WriteTag(ctx, image, uid, tagTimeout)
	if err != nil {
		return nil, 0, "", err
	}
	return res.UID, res.Written, res.Message, nil
}

func (r *readerDevice) Cancel() {
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Reject: a reader has no screen and no way to ask for a read or write on it.
func (r *readerDevice) Reject(string) {}

func (r *readerDevice) Close() {
	r.once.Do(func() {
		r.Cancel()
		if r.close != nil {
			_ = r.close.Close()
		}
	})
}

// readerPorts is a copy of the allowed reader ports (empty: other readers are off).
func (s *server) readerPorts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.readers...)
}

// checkReaderPort and allowedReaderPorts are the allow-list checks; tests replace them.
//
//nolint:gochecknoglobals // replaced only by tests.
var (
	checkReaderPort    = nfcv.ReaderPort
	allowedReaderPorts = nfcv.AllowedPorts
)

// openReaderPort opens a reader on a serial port; tests replace it.
//
//nolint:gochecknoglobals // replaced only by tests.
var openReaderPort = func(ctx context.Context, allow []string, port string) (*nfcv.SerialTransceiver, *nfcv.ReaderInfo, string, error) {
	return nfcv.OpenReader(ctx, allow, port)
}

// openAny opens the device of a connection target: a Flipper (usb, ble) or
// another reader (reader). The reader branch re-checks the allow list, so
// autoconnect and the routes can not get around it.
func (s *server) openAny(ctx context.Context, kind, addr, appPath string, status func(string), request func(kind string), gone func()) (device, error) {
	if kind != "reader" {
		return openDevice(ctx, kind, addr, appPath, status, request, gone)
	}
	status("opening the reader")
	tr, info, port, err := openReaderPort(ctx, s.readerPorts(), addr)
	if err != nil {
		return nil, err
	}
	name := "Reader " + port
	if info.Name != "" {
		name += " (" + info.Name + ")"
	}
	dev := newReaderDevice(name, tr, tr)
	go func() {
		<-tr.Done()
		gone()
	}()
	return dev, nil
}
