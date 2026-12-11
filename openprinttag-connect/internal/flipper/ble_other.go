//go:build !linux

package flipper

import (
	"context"
	"errors"

	"tinygo.org/x/bluetooth"
)

// blePairHint is the user message for an unpaired Flipper. The Flipper pairs
// with passkey entry, so pairing is never triggered from this program.
const blePairHint = "The Flipper is not paired with this computer. Pair it once in Settings > Bluetooth & devices > Add device (type the PIN shown on the Flipper), then retry."

// checkPaired is a no-op outside BlueZ: the OS must already have bonded the
// Flipper; access errors are mapped to ErrBLENotPaired.
func checkPaired(bluetooth.MAC) error { return nil }

// CanPair reports whether PairBLE can pair from this program. Outside BlueZ
// the operating system pairs the Flipper.
const CanPair = false

// PairBLE is not available outside Linux; pair in the operating system.
func PairBLE(context.Context, string, func(context.Context) (uint32, error)) error {
	return errors.New(blePairHint)
}
