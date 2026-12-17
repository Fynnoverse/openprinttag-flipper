package flipper

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

// Flipper BLE serial service (targets/f7/ble_glue/services/serial_service_uuid.inc).
const (
	bleSerialService = "8fe5b3d5-2e7f-4a98-2a48-7acc60fe0000"
	bleCharTX        = "19ed82ae-ed21-4c9d-4145-228e61fe0000" // Flipper -> host (indicate)
	bleCharRX        = "19ed82ae-ed21-4c9d-4145-228e62fe0000" // host -> Flipper (write)
	bleCharFlow      = "19ed82ae-ed21-4c9d-4145-228e63fe0000" // free RX buffer, uint32 BE
)

var (
	uuidSerial = mustUUID(bleSerialService)
	uuidTX     = mustUUID(bleCharTX)
	uuidRX     = mustUUID(bleCharRX)
	uuidFlow   = mustUUID(bleCharFlow)
)

func mustUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

// ErrNotFlipperBLE reports a Bluetooth device that does not identify itself
// as a Flipper Zero.
var ErrNotFlipperBLE = errors.New("That Bluetooth device is not a Flipper Zero: it neither has a Flipper name nor advertises a Flipper service.")

// A Flipper advertises a 16-bit service UUID 0x308x (0x3080 | colour/state
// bits) whatever its Bluetooth name is, so that is how a renamed one is told.
const (
	bleAdvUUIDFirst = 0x3080
	bleAdvUUIDLast  = 0x308F
)

// hasSerialService reports whether a device's service UUIDs, as BlueZ lists
// them, include the Flipper serial service or the Flipper advertising UUID.
func hasSerialService(uuids []string) bool {
	for _, u := range uuids {
		u = strings.ToLower(strings.TrimSpace(u))
		if u == bleSerialService {
			return true
		}
		var v uint16
		if len(u) == 36 && strings.HasSuffix(u, "-0000-1000-8000-00805f9b34fb") && strings.HasPrefix(u, "0000") {
			if n, _ := fmt.Sscanf(u[4:8], "%04x", &v); n == 1 && v >= bleAdvUUIDFirst && v <= bleAdvUUIDLast {
				return true
			}
		}
	}
	return false
}

// hasFlipperUUID reports whether a scan result advertises a Flipper UUID.
func hasFlipperUUID(r bluetooth.ScanResult) bool {
	if r.HasServiceUUID(uuidSerial) {
		return true
	}
	for v := uint16(bleAdvUUIDFirst); v <= bleAdvUUIDLast; v++ {
		if r.HasServiceUUID(bluetooth.New16BitUUID(v)) {
			return true
		}
	}
	return false
}

// looksLikeFlipper is what a search goes by: a name starting with "Flipper"
// or a Flipper service among the advertised UUIDs.
func looksLikeFlipper(name string, uuids []string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "flipper") || hasSerialService(uuids)
}

// BLEDevice is a device found by ScanBLE.
type BLEDevice struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	RSSI    int    `json:"rssi"`
	Flipper bool   `json:"flipper"`
}

// bleMu serializes adapter use: enabling, scanning and connecting.
var (
	bleMu      sync.Mutex
	bleEnabled bool
	adapter    = bluetooth.DefaultAdapter
)

// enableAdapter enables the default adapter once; bleMu must be held.
func enableAdapter() error {
	if bleEnabled {
		return nil
	}
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("%w (%v)", ErrBLEUnavailable, err)
	}
	bleEnabled = true
	return nil
}

// ScanBLE scans for d (or until ctx ends) and returns named devices and
// Flippers, Flippers first, then by signal strength.
func ScanBLE(ctx context.Context, d time.Duration) ([]BLEDevice, error) {
	if !lockBLE(ctx) {
		return nil, ctxError(ctx)
	}
	defer bleMu.Unlock()
	if err := enableAdapter(); err != nil {
		return nil, err
	}

	var mu sync.Mutex
	found := map[string]BLEDevice{}
	scanErr := make(chan error, 1)
	go func() {
		scanErr <- adapter.Scan(func(_ *bluetooth.Adapter, r bluetooth.ScanResult) {
			name := r.LocalName()
			isFlipper := strings.HasPrefix(strings.ToLower(name), "flipper") || hasFlipperUUID(r)
			addr := r.Address.String()
			mu.Lock()
			defer mu.Unlock()
			prev, seen := found[addr]
			if name == "" && seen {
				name = prev.Name
			}
			isFlipper = isFlipper || prev.Flipper
			found[addr] = BLEDevice{Address: addr, Name: name, RSSI: int(r.RSSI), Flipper: isFlipper}
		})
	}()

	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case err := <-scanErr:
		return nil, scanError(err)
	case <-timer.C:
	case <-ctx.Done():
	}
	// StopScan can lose a race with a scan that is still starting up
	// (Linux); retry until Scan returns.
	for {
		_ = adapter.StopScan()
		select {
		case err := <-scanErr:
			if err != nil {
				return nil, scanError(err)
			}
			goto done
		case <-time.After(200 * time.Millisecond):
		}
	}
done:
	mu.Lock()
	defer mu.Unlock()
	out := make([]BLEDevice, 0, len(found))
	for _, dev := range found {
		if dev.Name == "" && !dev.Flipper {
			continue
		}
		if dev.Name == "" {
			dev.Name = dev.Address
		}
		out = append(out, dev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Flipper != out[j].Flipper {
			return out[i].Flipper
		}
		if out[i].RSSI != out[j].RSSI {
			return out[i].RSSI > out[j].RSSI
		}
		return out[i].Address < out[j].Address
	})
	return out, nil
}

func scanError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("Bluetooth scan failed: %w", err)
}

// lockBLE takes bleMu unless ctx ends first.
func lockBLE(ctx context.Context) bool {
	if bleMu.TryLock() {
		return true
	}
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-t.C:
			if bleMu.TryLock() {
				return true
			}
		}
	}
}

// isAuthError recognizes the errors BlueZ / WinRT give when the link is not
// authenticated (Flipper not paired).
func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, bluetooth.ErrAttInsufficientAuthentication) ||
		errors.Is(err, bluetooth.ErrAttInsufficientAuthorization) ||
		errors.Is(err, bluetooth.ErrAttInsufficientEncryption) ||
		errors.Is(err, bluetooth.ErrAttInsufficientEncKeySize) {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, k := range []string{
		"notpermitted", "not permitted", "notauthorized", "not authorized",
		"authentication", "insufficient", "encryption", "accessdenied", "access denied",
		"att error: 0x05", "with code 3", "att error: 0x08", "att error: 0x0f", "att error: 0x0c",
	} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

type bleTransport struct {
	*pipe
	name   string
	dev    bluetooth.Device
	tx     bluetooth.DeviceCharacteristic
	rx     bluetooth.DeviceCharacteristic
	flow   bluetooth.DeviceCharacteristic
	chunk  int
	freeMu sync.Mutex
	free   int
	freeCh chan struct{}

	writeMu   sync.Mutex
	closeOnce sync.Once
	stopOnce  sync.Once
	stopWatch chan struct{}

	subMu          sync.Mutex
	txSub, flowSub bool
}

// OpenBLE connects to a Flipper over Bluetooth LE. The RPC session opens
// automatically. On Linux the Flipper must be paired (see package doc).
func OpenBLE(ctx context.Context, address string) (Transport, error) {
	mac, err := bluetooth.ParseMAC(strings.ToUpper(address))
	if err != nil {
		return nil, fmt.Errorf("Invalid Bluetooth address %q.", address)
	}
	if !lockBLE(ctx) {
		return nil, ctxError(ctx)
	}
	if err := enableAdapter(); err != nil {
		bleMu.Unlock()
		return nil, err
	}
	if err := checkPaired(mac); err != nil {
		bleMu.Unlock()
		return nil, err
	}

	type result struct {
		t   *bleTransport
		err error
	}
	res := make(chan result, 1)
	abandoned := make(chan struct{})
	go func() {
		// keeps bleMu until the attempt finished, even if the caller gave up
		defer bleMu.Unlock()
		t, err := connectBLE(mac)
		select {
		case <-abandoned:
			if t != nil {
				t.Close()
			}
		case res <- result{t, err}:
		}
	}()
	select {
	case r := <-res:
		if r.err != nil {
			return nil, r.err
		}
		return r.t, nil
	case <-ctx.Done():
		close(abandoned)
		// the connect may have finished in the meantime
		select {
		case r := <-res:
			if r.t != nil {
				r.t.Close()
			}
		default:
		}
		return nil, ctxError(ctx)
	}
}

func connectBLE(mac bluetooth.MAC) (*bleTransport, error) {
	addr := bluetooth.Address{MACAddress: bluetooth.MACAddress{MAC: mac}}
	dev, err := adapter.Connect(addr, bluetooth.ConnectionParams{ConnectionTimeout: bluetooth.NewDuration(20 * time.Second)})
	if err != nil {
		if isAuthError(err) {
			return nil, ErrBLENotPaired
		}
		return nil, fmt.Errorf("%w (%v)", ErrBLENotFound, err)
	}
	t := &bleTransport{
		pipe:      newPipe(),
		name:      "Bluetooth " + mac.String(),
		dev:       dev,
		freeCh:    make(chan struct{}, 1),
		stopWatch: make(chan struct{}),
	}
	fail := func(err error) (*bleTransport, error) {
		t.Close()
		if isAuthError(err) && !errors.Is(err, ErrBLENotPaired) {
			return nil, fmt.Errorf("%w [%v]", ErrBLENotPaired, err)
		}
		return nil, err
	}

	svcs, err := dev.DiscoverServices([]bluetooth.UUID{uuidSerial})
	if err != nil || len(svcs) == 0 {
		if err == nil {
			err = errors.New("service missing")
		}
		return fail(fmt.Errorf("The Flipper serial service was not found over Bluetooth (%v). Is this a Flipper Zero?", err))
	}
	chars, err := svcs[0].DiscoverCharacteristics([]bluetooth.UUID{uuidTX, uuidRX, uuidFlow})
	if err != nil || len(chars) != 3 {
		if err == nil {
			err = errors.New("characteristics missing")
		}
		return fail(fmt.Errorf("The Flipper serial characteristics were not found (%v).", err))
	}
	t.tx, t.rx, t.flow = chars[0], chars[1], chars[2]

	mtu, err := t.rx.GetMTU()
	if err != nil || mtu < 23 {
		mtu = 23
	}
	t.chunk = min(240, int(mtu)-3)
	if t.chunk < 20 {
		t.chunk = 20
	}

	var fb [8]byte
	n, err := t.flow.Read(fb[:])
	if err != nil {
		return fail(fmt.Errorf("%w [flow control read: %v]", ErrBLENotPaired, err))
	}
	if n >= 4 {
		t.setFree(int(binary.BigEndian.Uint32(fb[:4])))
	}
	if err := t.flow.EnableNotifications(func(b []byte) {
		if len(b) >= 4 {
			t.setFree(int(binary.BigEndian.Uint32(b[:4])))
		}
	}); err != nil {
		return fail(fmt.Errorf("%w [flow control subscribe: %v]", ErrBLENotPaired, err))
	}
	t.subMu.Lock()
	t.flowSub = true
	t.subMu.Unlock()
	if err := t.tx.EnableNotifications(func(b []byte) { t.deliver(b) }); err != nil {
		return fail(fmt.Errorf("%w [serial subscribe: %v]", ErrBLENotPaired, err))
	}
	t.subMu.Lock()
	t.txSub = true
	t.subMu.Unlock()
	go t.watch()
	return t, nil
}

func (t *bleTransport) setFree(n int) {
	t.freeMu.Lock()
	t.free = n
	t.freeMu.Unlock()
	select {
	case t.freeCh <- struct{}{}:
	default:
	}
}

// watch polls the link state; BlueZ does not report central disconnects
// through the tinygo connect handler.
func (t *bleTransport) watch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	fails := 0
	for {
		select {
		case <-t.stopWatch:
			return
		case <-tick.C:
			ok, err := t.dev.Connected()
			if err == nil && ok {
				fails = 0
				continue
			}
			fails++
			if err == nil || fails >= 3 {
				t.shutdown(errors.New("Bluetooth link lost"))
				t.release()
				return
			}
		}
	}
}

func (t *bleTransport) Name() string { return t.name }

// Write sends p in chunks of at most min(240, MTU-3) bytes, honouring the
// Flipper's free buffer space.
func (t *bleTransport) Write(p []byte) error {
	if t.closed() {
		return ErrClosed
	}
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	for len(p) > 0 {
		var free int
		deadline := time.NewTimer(10 * time.Second)
		for {
			t.freeMu.Lock()
			free = t.free
			t.freeMu.Unlock()
			if free > 0 {
				break
			}
			select {
			case <-t.freeCh:
			case <-t.done:
				deadline.Stop()
				return ErrClosed
			case <-deadline.C:
				return fmt.Errorf("%w (Bluetooth flow control)", ErrTimeout)
			}
		}
		deadline.Stop()
		n := min(t.chunk, free, len(p))
		if _, err := t.rx.Write(p[:n]); err != nil {
			if isAuthError(err) {
				return fmt.Errorf("%w [%v]", ErrBLENotPaired, err)
			}
			return fmt.Errorf("Bluetooth write failed: %w", err)
		}
		t.freeMu.Lock()
		t.free -= n
		t.freeMu.Unlock()
		p = p[n:]
	}
	return nil
}

// release unsubscribes and disconnects (best effort, once).
func (t *bleTransport) release() {
	t.closeOnce.Do(func() {
		// nil callback unsubscribes and frees the D-Bus signal watchers
		t.subMu.Lock()
		if t.txSub {
			_ = t.tx.EnableNotifications(nil)
		}
		if t.flowSub {
			_ = t.flow.EnableNotifications(nil)
		}
		t.txSub, t.flowSub = false, false
		t.subMu.Unlock()
		_ = t.dev.Disconnect()
	})
}

func (t *bleTransport) Close() error {
	t.stopOnce.Do(func() { close(t.stopWatch) })
	t.shutdown(nil)
	t.release()
	return nil
}
