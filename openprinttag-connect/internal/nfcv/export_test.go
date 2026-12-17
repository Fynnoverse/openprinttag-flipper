package nfcv

import (
	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// SetDetailedPorts replaces the system's port list for a test.
func SetDetailedPorts(f func() ([]*enumerator.PortDetails, error)) (restore func()) {
	old := detailedPorts
	detailedPorts = f
	return func() { detailedPorts = old }
}

// SetOpenPort replaces opening a serial port for a test.
func SetOpenPort(f func(name string) (serial.Port, error)) (restore func()) {
	old := openPort
	openPort = f
	return func() { openPort = old }
}
