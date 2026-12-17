package nfcv

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// Opening a serial port for a home-built reader (READER-PROTOCOL.md). This is
// deliberately narrow: nothing opens unless the operator listed the port,
// the system lists it right now, it is not a Flipper, and the device on it
// answers the INFO handshake of the protocol.

// ReaderBaud is the speed of the serial reader protocol.
const ReaderBaud = 115200

// USB IDs of the Flipper Zero, which is never opened as a reader here.
const (
	flipperVID = "0483"
	flipperPID = "5740"
)

// ErrReaderNotAllowed is returned for a port that may not be opened as a reader.
var ErrReaderNotAllowed = errors.New("This serial port may not be used as a reader.")

// PortInfo describes an allowed reader port that the system lists right now.
type PortInfo struct {
	Port        string `json:"port"`
	Description string `json:"description"`
}

// detailedPorts lists the serial ports with their USB ids; tests replace it.
//
//nolint:gochecknoglobals // replaced only by tests.
var detailedPorts = func() ([]*enumerator.PortDetails, error) { return enumerator.GetDetailedPortsList() }

// ParseAllowList splits the operator's list (comma, semicolon or white space
// separated). Entries that are empty, longer than 64 characters or contain
// control characters are dropped.
func ParseAllowList(s string) []string {
	var out []string
	for _, e := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		if e == "" || len(e) > 64 || strings.IndexFunc(e, unicode.IsControl) >= 0 {
			continue
		}
		out = append(out, e)
	}
	return out
}

// portNameMatches compares port names the way the system does: Windows COM
// names ignore case, every other name is compared exactly.
func portNameMatches(listed, asked string) bool {
	if strings.HasPrefix(strings.ToUpper(listed), "COM") {
		return strings.EqualFold(listed, asked)
	}
	return listed == asked
}

func isFlipper(p *enumerator.PortDetails) bool {
	return p.IsUSB && strings.EqualFold(p.VID, flipperVID) && strings.EqualFold(p.PID, flipperPID)
}

func allowed(allow []string, name string) bool {
	for _, a := range allow {
		if portNameMatches(name, a) {
			return true
		}
	}
	return false
}

func describe(p *enumerator.PortDetails) string {
	desc := strings.TrimSpace(strings.TrimSpace(p.Manufacturer) + " " + strings.TrimSpace(p.Product))
	if desc == "" && p.IsUSB {
		desc = fmt.Sprintf("USB device %s:%s", strings.ToUpper(p.VID), strings.ToUpper(p.PID))
	}
	return desc
}

// AllowedPorts lists the ports of the allow list that the system lists right
// now and that are not a Flipper.
func AllowedPorts(allow []string) ([]PortInfo, error) {
	if len(allow) == 0 {
		return nil, nil
	}
	ports, err := detailedPorts()
	if err != nil {
		return nil, fmt.Errorf("Could not list serial ports: %w", err)
	}
	var out []PortInfo
	for _, p := range ports {
		if allowed(allow, p.Name) && !isFlipper(p) {
			out = append(out, PortInfo{Port: p.Name, Description: describe(p)})
		}
	}
	return out, nil
}

// ReaderPort answers the name of the serial port called name, as the system
// lists it, when it may be opened as a reader: it is on the allow list, the
// system lists it right now and it is not a Flipper. The name is the one the
// system lists, never the one the caller sent.
func ReaderPort(allow []string, name string) (string, error) {
	if len(allow) == 0 {
		return "", fmt.Errorf("%w (no reader ports are allowed)", ErrReaderNotAllowed)
	}
	ports, err := detailedPorts()
	if err != nil {
		return "", fmt.Errorf("Could not list serial ports: %w", err)
	}
	for _, p := range ports {
		if !portNameMatches(p.Name, name) {
			continue
		}
		switch {
		case isFlipper(p):
			return "", fmt.Errorf("%w (%s is a Flipper Zero)", ErrReaderNotAllowed, p.Name)
		case !allowed(allow, p.Name):
			return "", fmt.Errorf("%w (%s is not on the list of allowed reader ports)", ErrReaderNotAllowed, p.Name)
		}
		return p.Name, nil
	}
	return "", fmt.Errorf("%w (%s is not listed)", ErrReaderNotAllowed, name)
}

// openPort opens the serial port; tests replace it.
//
//nolint:gochecknoglobals // replaced only by tests.
var openPort = func(name string) (serial.Port, error) {
	return serial.Open(name, &serial.Mode{BaudRate: ReaderBaud, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit})
}

// OpenReader opens a reader on a serial port that ReaderPort accepts and runs
// the INFO handshake. A device that does not answer with a valid INFO_RSP of a
// known protocol version within a second is closed again. It returns the
// transceiver, what the reader reported about itself and the port's name.
func OpenReader(ctx context.Context, allow []string, name string) (*SerialTransceiver, *ReaderInfo, string, error) {
	port, err := ReaderPort(allow, name)
	if err != nil {
		return nil, nil, "", err
	}
	p, err := openPort(port)
	if err != nil {
		var pe *serial.PortError
		if errors.As(err, &pe) {
			switch pe.Code() {
			case serial.PortBusy:
				return nil, nil, "", fmt.Errorf("The serial port %s is in use by another program.", port)
			case serial.PortNotFound:
				return nil, nil, "", fmt.Errorf("The serial port %s was not found. Is the reader plugged in?", port)
			case serial.PermissionDenied:
				return nil, nil, "", fmt.Errorf("No permission to open the serial port %s (on Linux add the user to the \"dialout\" group).", port)
			}
		}
		return nil, nil, "", fmt.Errorf("Could not open the serial port %s: %w", port, err)
	}
	_ = p.SetReadTimeout(100 * time.Millisecond)
	tr := NewSerialTransceiver(&timeoutPort{p})
	info, err := tr.Info(ctx)
	if err != nil {
		_ = tr.Close()
		return nil, nil, "", fmt.Errorf("The device on %s did not answer like an OpenPrintTag reader: %w", port, err)
	}
	info.Name = cleanName(info.Name)
	return tr, info, port, nil
}

// timeoutPort turns the serial port's read timeouts (Read returns 0, nil)
// into retries, so SerialTransceiver's reader loop sees only data or errors.
type timeoutPort struct{ serial.Port }

func (t *timeoutPort) Read(b []byte) (int, error) {
	for {
		n, err := t.Port.Read(b)
		if n > 0 || err != nil {
			return n, err
		}
	}
}

// cleanName keeps a reader's name printable and short; it comes from the device.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return strings.TrimSpace(s)
}
