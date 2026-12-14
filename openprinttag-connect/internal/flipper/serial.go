package flipper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// USB IDs of the Flipper Zero CDC serial port.
const (
	flipperVID = "0483"
	flipperPID = "5740"
	serialBaud = 230400
)

// PortInfo describes a serial port.
type PortInfo struct {
	Port        string `json:"port"`
	Description string `json:"description"`
	Flipper     bool   `json:"flipper"`
}

// ErrNotFlipperPort reports a serial port that is not a Flipper Zero at the
// moment it is to be opened.
var ErrNotFlipperPort = errors.New("Only a serial port that reports itself as a Flipper Zero (USB 0483:5740) is opened.")

// detailedPorts lists the serial ports with their USB ids; tests replace it.
//
//nolint:gochecknoglobals // replaced only by tests.
var detailedPorts = func() ([]*enumerator.PortDetails, error) { return enumerator.GetDetailedPortsList() }

// isFlipperUSB reports whether a port carries the Flipper Zero's USB ids.
func isFlipperUSB(p *enumerator.PortDetails) bool {
	return p.IsUSB && strings.EqualFold(p.VID, flipperVID) && strings.EqualFold(p.PID, flipperPID)
}

// ListSerialPorts lists serial ports, Flippers first. A port counts as a
// Flipper only by its USB ids (VID 0483, PID 5740).
func ListSerialPorts() ([]PortInfo, error) {
	ports, err := detailedPorts()
	if err != nil {
		return nil, fmt.Errorf("Could not list serial ports: %w", err)
	}
	out := make([]PortInfo, 0, len(ports))
	for _, p := range ports {
		desc := strings.TrimSpace(strings.TrimSpace(p.Manufacturer) + " " + strings.TrimSpace(p.Product))
		if desc == "" && p.IsUSB {
			desc = fmt.Sprintf("USB device %s:%s", strings.ToUpper(p.VID), strings.ToUpper(p.PID))
		}
		isFlipper := isFlipperUSB(p)
		if isFlipper && !strings.Contains(strings.ToLower(desc), "flipper") {
			desc = strings.TrimSpace("Flipper Zero " + desc)
		}
		out = append(out, PortInfo{Port: p.Name, Description: desc, Flipper: isFlipper})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Flipper != out[j].Flipper {
			return out[i].Flipper
		}
		return out[i].Port < out[j].Port
	})
	return out, nil
}

type serialTransport struct {
	*pipe
	port    serial.Port
	name    string
	writeMu sync.Mutex
	closing chan struct{}
	once    sync.Once
	readerW sync.WaitGroup
}

// FlipperPort answers the name of the serial port called name when it reports
// itself as a Flipper Zero right now, and ErrNotFlipperPort otherwise. The
// name is the one the system lists, never the one the caller sent.
func FlipperPort(name string) (string, error) {
	ports, err := detailedPorts()
	if err != nil {
		return "", fmt.Errorf("Could not list serial ports: %w", err)
	}
	for _, p := range ports {
		if portNameMatches(p.Name, name) {
			if isFlipperUSB(p) {
				return p.Name, nil
			}
			return "", fmt.Errorf("%w (%s)", ErrNotFlipperPort, p.Name)
		}
	}
	return "", fmt.Errorf("%w (%s is not listed)", ErrNotFlipperPort, name)
}

// portNameMatches compares port names the way the system does: Windows COM
// names ignore case, every other name is compared exactly.
func portNameMatches(listed, asked string) bool {
	if strings.HasPrefix(strings.ToUpper(listed), "COM") {
		return strings.EqualFold(listed, asked)
	}
	return listed == asked
}

// OpenSerial opens a Flipper on a USB serial port and switches its CLI into
// RPC mode. It opens only a port that reports itself as a Flipper Zero.
func OpenSerial(ctx context.Context, portName string) (Transport, error) {
	portName, err := FlipperPort(portName)
	if err != nil {
		return nil, err
	}
	port, err := serial.Open(portName, &serial.Mode{BaudRate: serialBaud})
	if err != nil {
		var pe *serial.PortError
		if errors.As(err, &pe) {
			switch pe.Code() {
			case serial.PortBusy:
				return nil, fmt.Errorf("%w (%s)", ErrPortBusy, portName)
			case serial.PortNotFound:
				return nil, fmt.Errorf("The serial port %s was not found. Is the Flipper plugged in?", portName)
			case serial.PermissionDenied:
				return nil, fmt.Errorf("No permission to open the serial port %s (on Linux add the user to the \"dialout\" group).", portName)
			}
		}
		return nil, fmt.Errorf("Could not open the serial port %s: %w", portName, err)
	}
	rest, err := rpcHandshake(ctx, port)
	if err != nil {
		port.Close()
		return nil, err
	}
	t := &serialTransport{pipe: newPipe(), port: port, name: "USB " + portName, closing: make(chan struct{})}
	t.deliver(rest)
	t.readerW.Add(1)
	go t.readLoop()
	return t, nil
}

var rpcEcho = []byte("start_rpc_session\r\n")

// rpcHandshake sends start_rpc_session and consumes the CLI output up to the
// echoed command; whatever follows is already protobuf.
func rpcHandshake(ctx context.Context, port serial.Port) ([]byte, error) {
	if err := port.SetReadTimeout(100 * time.Millisecond); err != nil {
		return nil, err
	}
	_ = port.ResetInputBuffer()
	if _, err := port.Write([]byte("\r")); err != nil {
		return nil, fmt.Errorf("Could not write to the serial port: %w", err)
	}
	buf := make([]byte, 4096)
	// let the prompt arrive, then discard it
	settle := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(settle) {
		if ctx.Err() != nil {
			return nil, ctxError(ctx)
		}
		if _, err := port.Read(buf); err != nil {
			return nil, fmt.Errorf("Could not read from the serial port: %w", err)
		}
	}
	if _, err := port.Write([]byte("start_rpc_session\r")); err != nil {
		return nil, fmt.Errorf("Could not write to the serial port: %w", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return nil, ctxError(ctx)
		}
		n, err := port.Read(buf)
		if err != nil {
			return nil, fmt.Errorf("Could not read from the serial port: %w", err)
		}
		got = append(got, buf[:n]...)
		if i := bytes.Index(got, rpcEcho); i >= 0 {
			return got[i+len(rpcEcho):], nil
		}
	}
	return nil, ErrCLINoAnswer
}

func (t *serialTransport) readLoop() {
	defer t.readerW.Done()
	buf := make([]byte, 4096)
	for {
		n, err := t.port.Read(buf)
		select {
		case <-t.closing:
			return
		default:
		}
		if err != nil {
			t.shutdown(err)
			t.port.Close()
			return
		}
		if n > 0 {
			t.deliver(buf[:n])
		}
	}
}

func (t *serialTransport) Name() string { return t.name }

func (t *serialTransport) Write(p []byte) error {
	if t.closed() {
		return ErrClosed
	}
	t.writeMu.Lock()
	defer t.writeMu.Unlock()
	for len(p) > 0 {
		n, err := t.port.Write(p)
		if err != nil {
			t.shutdown(err)
			return err
		}
		p = p[n:]
	}
	return nil
}

func (t *serialTransport) Close() error {
	var err error
	t.once.Do(func() {
		close(t.closing)
		t.shutdown(nil)
		err = t.port.Close()
		t.readerW.Wait()
	})
	return err
}
