//go:build linux

package flipper

import (
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
	"tinygo.org/x/bluetooth"
)

// blePairHint is the user message for an unpaired Flipper. The Flipper pairs
// with passkey entry, so pairing is never triggered from this program.
const blePairHint = "The Flipper is not paired with this computer. Pair it once in a shell: run `bluetoothctl`, then `scan on`, `pair <address>` (type the PIN shown on the Flipper), `trust <address>`, `disconnect <address>` and `quit`."

// checkPaired reads the BlueZ Device1.Paired property. The Flipper serial
// characteristics need a bonded link and BlueZ cannot pair without an agent,
// so an unpaired Flipper is reported up front instead of failing later with
// a permission error.
func checkPaired(mac bluetooth.MAC) error {
	bus, err := dbus.SystemBus()
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrBLEUnavailable, err)
	}
	path := dbus.ObjectPath("/org/bluez/hci0/dev_" + strings.ReplaceAll(mac.String(), ":", "_"))
	v, err := bus.Object("org.bluez", path).GetProperty("org.bluez.Device1.Paired")
	if err != nil {
		if e, ok := err.(dbus.Error); ok && (e.Name == "org.freedesktop.DBus.Error.UnknownObject" ||
			e.Name == "org.freedesktop.DBus.Error.UnknownMethod" || e.Name == "org.freedesktop.DBus.Error.InvalidArgs") {
			return fmt.Errorf("%w The device %s is not known to BlueZ yet.", ErrBLENotPaired, mac.String())
		}
		return nil // let the connect attempt report the problem
	}
	if paired, ok := v.Value().(bool); ok && !paired {
		return ErrBLENotPaired
	}
	return nil
}
