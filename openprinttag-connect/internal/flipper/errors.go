package flipper

import (
	"errors"
	"fmt"
)

// Errors with messages suitable to show to users. Use errors.Is to test for
// them; the returned errors may wrap them with more detail.
var (
	ErrDisconnected   = errors.New("The connection to the Flipper was lost.")
	ErrClosed         = errors.New("The connection to the Flipper is closed.")
	ErrTimeout        = errors.New("The Flipper did not answer in time.")
	ErrFlipperLocked  = errors.New("The Flipper is locked. Unlock it and retry.")
	ErrAppRunning     = errors.New("Another app is open on the Flipper. Close it (go back to the main screen) and retry.")
	ErrAppNotFound    = errors.New("The OpenPrintTag app was not found on the Flipper. Install it from https://fynnoverse.github.io/openprinttag-flipper/ and retry.")
	ErrAppNotPCMode   = errors.New("The app started but did not enter PC mode. Update the OpenPrintTag app on the Flipper.")
	ErrAppClosed      = errors.New("The OpenPrintTag app closed right after it was started.")
	ErrNoTag          = errors.New("No tag detected (timeout).")
	ErrBusy           = errors.New("The Flipper is busy with another tag operation.")
	ErrCLINoAnswer    = errors.New("The Flipper command line did not answer. Close qFlipper / lab.flipper.net, make sure the Flipper is unlocked and retry.")
	ErrPortBusy       = errors.New("The serial port is in use by another program (qFlipper, lab.flipper.net or another connection). Close it and retry.")
	ErrBLEUnavailable = errors.New("Bluetooth is not available on this computer, or it is switched off.")
	ErrBLENotFound    = errors.New("The Flipper was not found over Bluetooth. Make sure it is close by and Bluetooth is on in the Flipper settings.")
	ErrBLENotPaired   = errors.New(blePairHint)
)

// RPCError is a non-OK CommandStatus returned by the Flipper.
type RPCError struct {
	Status uint64
}

func (e *RPCError) Error() string {
	name, ok := statusNames[e.Status]
	if !ok {
		name = fmt.Sprintf("status %d", e.Status)
	}
	return "The Flipper rejected the command (" + name + ")."
}

// AppError is an ERROR (0xE0) message sent by the OpenPrintTag app; its
// text is meant for the user.
type AppError struct {
	Message string
}

func (e *AppError) Error() string { return e.Message }

func statusOf(err error) (uint64, bool) {
	var re *RPCError
	if errors.As(err, &re) {
		return re.Status, true
	}
	return 0, false
}
