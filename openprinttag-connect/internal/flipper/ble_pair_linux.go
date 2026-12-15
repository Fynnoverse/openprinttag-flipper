//go:build linux

package flipper

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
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
// The agent answers only for the one device being paired and refuses every
// other device.
type pairAgent struct {
	ctx context.Context
	dev dbus.ObjectPath
	ask func(ctx context.Context) (uint32, error)

	mu    sync.Mutex
	asked bool // RequestPasskey or RequestPinCode was answered for dev
}

func (a *pairAgent) markAsked() {
	a.mu.Lock()
	a.asked = true
	a.mu.Unlock()
}

// wasAsked reports whether the person was asked for, and typed, a PIN for the
// device. A pairing that completes without it never proved that the person
// saw the code on the Flipper.
func (a *pairAgent) wasAsked() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.asked
}

var errCanceled = dbus.NewError("org.bluez.Error.Canceled", []any{"cancelled"})
var errRejected = dbus.NewError("org.bluez.Error.Rejected", []any{"rejected"})

// trace writes a pairing step to stderr, which Connect keeps as the module's log.
func trace(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "openprinttag pair: "+format+"\n", args...)
}

// ours reports whether BlueZ asks about the device being paired.
func (a *pairAgent) ours(dev dbus.ObjectPath, what string) bool {
	if dev == a.dev {
		return true
	}
	trace("BlueZ asks about %s for %s, which is not the Flipper being paired; rejected", what, dev)
	return false
}

func (a *pairAgent) Release() *dbus.Error { trace("agent released by BlueZ"); return nil }
func (a *pairAgent) Cancel() *dbus.Error {
	trace("BlueZ cancelled the request to the agent")
	return nil
}
func (a *pairAgent) RequestPasskey(dev dbus.ObjectPath) (uint32, *dbus.Error) {
	if !a.ours(dev, "a passkey") {
		return 0, errRejected
	}
	trace("BlueZ asks for the passkey of %s", dev)
	pin, err := a.ask(a.ctx)
	if err != nil {
		return 0, errCanceled
	}
	a.markAsked()
	return pin, nil
}
func (a *pairAgent) RequestPinCode(dev dbus.ObjectPath) (string, *dbus.Error) {
	if !a.ours(dev, "a PIN code") {
		return "", errRejected
	}
	trace("BlueZ asks for a PIN code of %s", dev)
	pin, err := a.ask(a.ctx)
	if err != nil {
		return "", errCanceled
	}
	a.markAsked()
	return fmt.Sprintf("%06d", pin), nil
}
func (a *pairAgent) DisplayPasskey(dev dbus.ObjectPath, _ uint32, n uint16) *dbus.Error {
	if !a.ours(dev, "displaying a passkey") {
		return errRejected
	}
	trace("BlueZ wants a passkey displayed (%d digits typed)", n)
	return nil
}
func (a *pairAgent) DisplayPinCode(dev dbus.ObjectPath, _ string) *dbus.Error {
	if !a.ours(dev, "displaying a PIN") {
		return errRejected
	}
	trace("BlueZ wants a PIN displayed")
	return nil
}

// RequestConfirmation is numeric comparison, which nobody can confirm on the
// web page; the Flipper pairs by passkey entry, so it is refused.
func (a *pairAgent) RequestConfirmation(dev dbus.ObjectPath, _ uint32) *dbus.Error {
	trace("BlueZ asks to confirm a passkey for %s; rejected (the Flipper pairs by passkey)", dev)
	return errRejected
}

// RequestAuthorization is a pairing without a passkey; refused.
func (a *pairAgent) RequestAuthorization(dev dbus.ObjectPath) *dbus.Error {
	trace("BlueZ asks to authorize a pairing without passkey for %s; rejected", dev)
	return errRejected
}
func (a *pairAgent) AuthorizeService(dev dbus.ObjectPath, uuid string) *dbus.Error {
	trace("BlueZ asks to authorize service %s for %s; rejected", uuid, dev)
	return errRejected
}

func devicePath(mac bluetooth.MAC) dbus.ObjectPath {
	return dbus.ObjectPath(string(adapterPath) + "/dev_" + strings.ReplaceAll(mac.String(), ":", "_"))
}

// PairBLE pairs the Flipper at address and trusts it. ask is called when the
// Flipper shows its PIN and must return the PIN the person typed.
//
// It pairs only a device that names itself a Flipper or offers the Flipper
// serial service, and it sets Trusted only after the paired device offered the
// Flipper serial service. When the device it has just paired does not, it
// removes that one bond again; it never removes a device that was paired
// before. A bond the Flipper has forgotten is removed by the operator
// (bluetoothctl remove).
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

	path := devicePath(mac)
	agent := &pairAgent{ctx: ctx, dev: path, ask: ask}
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
	if !known(bus, path) {
		// Discover until BlueZ knows the device.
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
	}

	dev := bus.Object("org.bluez", path)
	if !looksLikeFlipper(deviceName(dev), deviceUUIDs(dev)) {
		return ErrNotFlipperBLE
	}

	// created is true only when this call made the bond; AlreadyExists means
	// it was there before.
	created := false
	if paired, _ := boolProperty(dev, "org.bluez.Device1.Paired"); paired {
		trace("%s is paired already", mac.String())
	} else {
		trace("found %s, calling Pair", mac.String())
		if err := dev.CallWithContext(ctx, "org.bluez.Device1.Pair", 0).Err; err != nil {
			if perr := pairError(ctx, err); perr != nil {
				return perr
			}
		} else {
			created = true
			// BlueZ completes a pairing it started itself without calling the
			// agent when the other device asks for no passkey (Just Works).
			// Such a device never showed a PIN to the person, so anything
			// nearby that names itself "Flipper" would get a bond. Remove the
			// bond made just now; never trust it.
			if !agent.wasAsked() {
				_ = dev.Call("org.bluez.Device1.Disconnect", 0).Err
				if rerr := adapterObj.Call("org.bluez.Adapter1.RemoveDevice", 0, path).Err; rerr != nil {
					trace("could not remove the bond with %s: %v", mac.String(), rerr)
				} else {
					trace("%s paired without asking for a PIN; bond removed", mac.String())
				}
				return errors.New("Pairing refused: the device paired without asking for the PIN shown on the Flipper. The pairing made just now was removed and the device was not trusted.")
			}
		}
		trace("paired %s", mac.String())
	}

	// Trust the device only once it offered the Flipper serial service.
	if err := confirmSerialService(ctx, dev); err != nil {
		_ = dev.Call("org.bluez.Device1.Disconnect", 0).Err
		// Unlike the blanket RemoveDevice of earlier versions, this removes
		// only the bond this call created, so no device that was paired
		// before is touched.
		if created {
			rerr := adapterObj.Call("org.bluez.Adapter1.RemoveDevice", 0, path).Err
			if rerr == nil {
				trace("removed the bond with %s made just now", mac.String())
				return fmt.Errorf("%w The pairing made just now was removed again.", err)
			}
			trace("could not remove the bond with %s: %v", mac.String(), rerr)
		}
		return fmt.Errorf("%w Remove it with bluetoothctl remove <address> if it is not needed.", err)
	}
	_ = dev.Call("org.freedesktop.DBus.Properties.Set", 0, "org.bluez.Device1", "Trusted", dbus.MakeVariant(true)).Err
	trace("trusted %s", mac.String())
	// Leave the link down so the next connect starts clean.
	_ = dev.Call("org.bluez.Device1.Disconnect", 0).Err
	time.Sleep(time.Second)
	return nil
}

// pairError turns the error of Device1.Pair into the message for the page, and
// nil for a device that is bonded already.
func pairError(ctx context.Context, err error) error {
	trace("Pair failed: %v (%T)", err, err)
	var de dbus.Error
	if !errors.As(err, &de) {
		if ctx.Err() != nil {
			return ctxError(ctx)
		}
		return fmt.Errorf("Pairing failed: %v", err)
	}
	switch de.Name {
	case "org.bluez.Error.AlreadyExists":
		return nil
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
}

// confirmSerialService connects the paired device, waits until BlueZ resolved
// its services and checks that the Flipper serial service is among them.
func confirmSerialService(ctx context.Context, dev dbus.BusObject) error {
	if err := dev.CallWithContext(ctx, "org.bluez.Device1.Connect", 0).Err; err != nil {
		if ctx.Err() != nil {
			return ctxError(ctx)
		}
		return fmt.Errorf("Paired, but the device could not be connected to check that it is a Flipper (%v). It was not trusted.", err)
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		if resolved, _ := boolProperty(dev, "org.bluez.Device1.ServicesResolved"); resolved {
			if hasSerialService(deviceUUIDs(dev)) {
				return nil
			}
			return fmt.Errorf("%w It was not trusted.", ErrNotFlipperBLE)
		}
		select {
		case <-ctx.Done():
			return ctxError(ctx)
		case <-time.After(300 * time.Millisecond):
		}
	}
	return errors.New("Paired, but the device did not list its services in time, so it was not trusted. Try again.")
}

func known(bus *dbus.Conn, path dbus.ObjectPath) bool {
	_, err := bus.Object("org.bluez", path).GetProperty("org.bluez.Device1.Address")
	return err == nil
}

// deviceName is the device's name, or its alias when it advertised none.
func deviceName(dev dbus.BusObject) string {
	for _, prop := range []string{"org.bluez.Device1.Name", "org.bluez.Device1.Alias"} {
		if v, err := dev.GetProperty(prop); err == nil {
			if s, ok := v.Value().(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

// deviceUUIDs are the service UUIDs BlueZ knows for the device.
func deviceUUIDs(dev dbus.BusObject) []string {
	v, err := dev.GetProperty("org.bluez.Device1.UUIDs")
	if err != nil {
		return nil
	}
	uuids, _ := v.Value().([]string)
	return uuids
}

func boolProperty(dev dbus.BusObject, name string) (bool, error) {
	v, err := dev.GetProperty(name)
	if err != nil {
		return false, err
	}
	b, _ := v.Value().(bool)
	return b, nil
}
