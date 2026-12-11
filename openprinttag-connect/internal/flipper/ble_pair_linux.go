//go:build linux

package flipper

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"tinygo.org/x/bluetooth"
)

// CanPair reports whether PairBLE can pair from this program. BlueZ lets a
// program register itself as the pairing agent, so the PIN the Flipper shows
// can be typed into the web page.
const CanPair = true

const (
	agentPath   = dbus.ObjectPath("/com/openprinttag/agent")
	adapterPath = dbus.ObjectPath("/org/bluez/hci0")
)

// pairAgent answers BlueZ's org.bluez.Agent1 calls during one pairing. The
// Flipper only displays a passkey, so BlueZ asks for it with RequestPasskey.
type pairAgent struct {
	ctx context.Context
	ask func(ctx context.Context) (uint32, error)
}

var errCanceled = dbus.NewError("org.bluez.Error.Canceled", []any{"cancelled"})
var errRejected = dbus.NewError("org.bluez.Error.Rejected", []any{"rejected"})

// trace writes a pairing step to stderr, which Connect keeps as the module's log.
func trace(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "openprinttag pair: "+format+"\n", args...)
}

func (a *pairAgent) Release() *dbus.Error { trace("agent released by BlueZ"); return nil }
func (a *pairAgent) Cancel() *dbus.Error  { trace("BlueZ cancelled the request to the agent"); return nil }
func (a *pairAgent) RequestPasskey(dev dbus.ObjectPath) (uint32, *dbus.Error) {
	trace("BlueZ asks for the passkey of %s", dev)
	pin, err := a.ask(a.ctx)
	if err != nil {
		return 0, errCanceled
	}
	return pin, nil
}
func (a *pairAgent) RequestPinCode(dev dbus.ObjectPath) (string, *dbus.Error) {
	trace("BlueZ asks for a PIN code of %s", dev)
	pin, err := a.ask(a.ctx)
	if err != nil {
		return "", errCanceled
	}
	return fmt.Sprintf("%06d", pin), nil
}
func (a *pairAgent) DisplayPasskey(_ dbus.ObjectPath, k uint32, n uint16) *dbus.Error {
	trace("BlueZ wants passkey %06d displayed (%d typed)", k, n)
	return nil
}
func (a *pairAgent) DisplayPinCode(_ dbus.ObjectPath, c string) *dbus.Error {
	trace("BlueZ wants PIN %s displayed", c)
	return nil
}
func (a *pairAgent) RequestConfirmation(_ dbus.ObjectPath, k uint32) *dbus.Error {
	trace("BlueZ asks to confirm passkey %06d; accepted", k)
	return nil
}
func (a *pairAgent) RequestAuthorization(dbus.ObjectPath) *dbus.Error {
	trace("BlueZ asks to authorize pairing; accepted")
	return nil
}
func (a *pairAgent) AuthorizeService(_ dbus.ObjectPath, uuid string) *dbus.Error {
	trace("BlueZ asks to authorize service %s; rejected", uuid)
	return errRejected
}

func devicePath(mac bluetooth.MAC) dbus.ObjectPath {
	return dbus.ObjectPath(string(adapterPath) + "/dev_" + strings.ReplaceAll(mac.String(), ":", "_"))
}

// PairBLE pairs and trusts the Flipper at address. ask is called when the
// Flipper shows its PIN and must return the PIN the person typed. A Flipper
// that BlueZ already knows is removed first, so a stale bond (the Flipper
// forgot this computer) is repaired as well.
func PairBLE(ctx context.Context, address string, ask func(ctx context.Context) (uint32, error)) error {
	mac, err := bluetooth.ParseMAC(strings.ToUpper(address))
	if err != nil {
		return fmt.Errorf("Invalid Bluetooth address %q.", address)
	}
	if !lockBLE(ctx) {
		return ctxError(ctx)
	}
	defer bleMu.Unlock()
	if err := enableAdapter(); err != nil {
		return err
	}

	// A private connection: the agent lives exactly as long as this pairing.
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrBLEUnavailable, err)
	}
	defer bus.Close()

	agent := &pairAgent{ctx: ctx, ask: ask}
	if err := bus.Export(agent, agentPath, "org.bluez.Agent1"); err != nil {
		return fmt.Errorf("Bluetooth pairing agent: %v", err)
	}
	mgr := bus.Object("org.bluez", "/org/bluez")
	if err := mgr.CallWithContext(ctx, "org.bluez.AgentManager1.RegisterAgent", 0, agentPath, "KeyboardOnly").Err; err != nil {
		return fmt.Errorf("BlueZ refused the pairing agent (does the Connect user have access to Bluetooth? group 'bluetooth'): %v", err)
	}
	trace("agent registered as %s on %s", agentPath, bus.Names()[0])
	defer mgr.Call("org.bluez.AgentManager1.UnregisterAgent", 0, agentPath)

	adapterObj := bus.Object("org.bluez", adapterPath)
	path := devicePath(mac)
	if known(bus, path) {
		_ = adapterObj.CallWithContext(ctx, "org.bluez.Adapter1.RemoveDevice", 0, path).Err
		time.Sleep(500 * time.Millisecond)
	}

	// Discover until BlueZ knows the device again.
	if err := adapterObj.CallWithContext(ctx, "org.bluez.Adapter1.StartDiscovery", 0).Err; err != nil &&
		!strings.Contains(err.Error(), "InProgress") {
		return fmt.Errorf("Bluetooth discovery failed: %v", err)
	}
	found := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		if known(bus, path) {
			found = true
			break
		}
		select {
		case <-ctx.Done():
			adapterObj.Call("org.bluez.Adapter1.StopDiscovery", 0)
			return ctxError(ctx)
		case <-time.After(300 * time.Millisecond):
		}
	}
	adapterObj.Call("org.bluez.Adapter1.StopDiscovery", 0)
	if !found {
		return fmt.Errorf("%w It must not be connected to a phone while pairing.", ErrBLENotFound)
	}

	dev := bus.Object("org.bluez", path)
	trace("found %s, calling Pair", mac.String())
	if err := dev.CallWithContext(ctx, "org.bluez.Device1.Pair", 0).Err; err != nil {
		trace("Pair failed: %v (%T)", err, err)
		var de dbus.Error
		if errors.As(err, &de) {
			switch de.Name {
			case "org.bluez.Error.AlreadyExists":
				// fine: already bonded
			case "org.bluez.Error.AuthenticationFailed", "org.bluez.Error.AuthenticationRejected":
				return errors.New("Pairing failed: wrong PIN, or the PIN was no longer shown on the Flipper. Try again.")
			case "org.bluez.Error.AuthenticationCanceled", "org.bluez.Error.AuthenticationTimeout":
				if ctx.Err() != nil {
					return ctxError(ctx)
				}
				return fmt.Errorf("Pairing was cancelled or timed out (%s). Keep the Flipper close to the server and try again.", de.Name)
			default:
				return fmt.Errorf("Pairing failed: %v", err)
			}
		} else {
			if ctx.Err() != nil {
				return ctxError(ctx)
			}
			return fmt.Errorf("Pairing failed: %v", err)
		}
	}
	trace("paired %s", mac.String())
	_ = dev.Call("org.freedesktop.DBus.Properties.Set", 0, "org.bluez.Device1", "Trusted", dbus.MakeVariant(true)).Err
	// Leave the link down so the next connect starts clean.
	_ = dev.Call("org.bluez.Device1.Disconnect", 0).Err
	time.Sleep(time.Second)
	return nil
}

func known(bus *dbus.Conn, path dbus.ObjectPath) bool {
	_, err := bus.Object("org.bluez", path).GetProperty("org.bluez.Device1.Address")
	return err == nil
}
