package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/fynnoverse/openprinttag-connect/internal/flipper"
)

// device is a Flipper with the OpenPrintTag app running in PC mode.
type device interface {
	Name() string
	AppVersion() int
	ReadTag(ctx context.Context) (*tagState, error)
	WriteTag(ctx context.Context, image, uid []byte) (gotUID []byte, written int, message string, err error)
	Cancel()
	// Reject tells the Flipper that a request made on it cannot be done now.
	Reject(text string)
	Close()
}

type flipperDevice struct {
	name    string
	version int
	tr      flipper.Transport
	rpc     *flipper.RPC
	dev     *flipper.Device
	once    sync.Once
}

func listPorts() ([]flipper.PortInfo, error) { return flipper.ListSerialPorts() }

func scanBLE(ctx context.Context, d time.Duration) ([]flipper.BLEDevice, error) {
	return flipper.ScanBLE(ctx, d)
}

// rememberFlippers keeps the addresses a search identified as a Flipper; only
// those may be paired.
func (s *server) rememberFlippers(devices []flipper.BLEDevice) {
	found := map[string]bool{}
	for _, d := range devices {
		if d.Flipper {
			found[strings.ToUpper(strings.TrimSpace(d.Address))] = true
		}
	}
	s.mu.Lock()
	s.flippers = found
	s.mu.Unlock()
}

// scannedFlipper answers the address as the search reported it, and whether
// the last search identified it as a Flipper.
func (s *server) scannedFlipper(address string) (string, bool) {
	addr := strings.ToUpper(strings.TrimSpace(address))
	s.mu.Lock()
	defer s.mu.Unlock()
	return addr, s.flippers[addr]
}

// setAccess hands the routes the host's answer to who may do what.
func (s *server) setAccess(access accessChecker) {
	s.mu.Lock()
	s.access = access
	s.mu.Unlock()
}

// openDevice connects over kind ("usb" or "ble"), starts the app and calls
// gone once when the link drops.
func openDevice(ctx context.Context, kind, addr, appPath string, status func(string), request func(kind string), gone func()) (device, error) {
	var (
		tr  flipper.Transport
		err error
	)
	if kind == "usb" {
		tr, err = flipper.OpenSerial(ctx, addr)
	} else {
		tr, err = flipper.OpenBLE(ctx, addr)
	}
	if err != nil {
		return nil, err
	}
	rpc := flipper.NewRPC(tr)
	dev := flipper.NewDevice(rpc, status)
	dev.OnRequest = request
	version, err := dev.StartApp(ctx, appPath)
	if errors.Is(err, flipper.ErrAppRunning) {
		// Usually our own app, left open when Connect stopped without closing it.
		// Ask the running app to exit and try once more; another app refuses and
		// the person closes it on the Flipper.
		status("closing the app that is still open on the Flipper")
		_ = rpc.AppExit(ctx)
		select {
		case <-time.After(1500 * time.Millisecond):
		case <-ctx.Done():
		}
		version, err = dev.StartApp(ctx, appPath)
	}
	if err != nil {
		_ = rpc.Close()
		return nil, err
	}
	fd := &flipperDevice{name: tr.Name(), version: version, tr: tr, rpc: rpc, dev: dev}
	go func() {
		<-rpc.Done()
		gone()
	}()
	return fd, nil
}

func (f *flipperDevice) Name() string    { return f.name }
func (f *flipperDevice) AppVersion() int { return f.version }

func (f *flipperDevice) ReadTag(ctx context.Context) (*tagState, error) {
	t, err := f.dev.ReadTag(ctx)
	if err != nil {
		return nil, err
	}
	bc, bs := t.BlockCount, t.BlockSize
	if bc == 0 {
		bc, bs = 80, 4
	}
	st := &tagState{Source: "tag", Image: t.Memory, UID: t.UID, BlockCount: bc, BlockSize: bs}
	// The Flipper is not trusted to send more than a tag can hold.
	if f := checkImport(st); f != nil {
		return nil, errors.New("The Flipper sent a tag that is larger than a tag can be, or with a layout that does not fit its size.")
	}
	return st, nil
}

func (f *flipperDevice) WriteTag(ctx context.Context, image, uid []byte) ([]byte, int, string, error) {
	r, err := f.dev.WriteTag(ctx, image, uid)
	if err != nil {
		return nil, 0, "", err
	}
	return r.UID, r.Written, r.Message, nil
}

func (f *flipperDevice) Cancel() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	f.dev.Cancel(ctx)
}

func (f *flipperDevice) Reject(text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	f.dev.Reject(ctx, text)
}

func (f *flipperDevice) Close() {
	f.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = f.dev.StopApp(ctx)
		_ = f.rpc.Close()
	})
}
