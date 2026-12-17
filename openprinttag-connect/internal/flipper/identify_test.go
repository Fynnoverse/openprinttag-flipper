package flipper

import (
	"errors"
	"testing"

	"go.bug.st/serial/enumerator"
)

func TestOnlyTheFlipperUSBIdsCount(t *testing.T) {
	old := detailedPorts
	defer func() { detailedPorts = old }()
	detailedPorts = func() ([]*enumerator.PortDetails, error) {
		return []*enumerator.PortDetails{
			{Name: "/dev/ttyACM0", IsUSB: true, VID: "0483", PID: "5740", Product: "Flipper Abc"},
			{Name: "/dev/ttyACM1", IsUSB: true, VID: "2c99", PID: "000d", Product: "Original Prusa MK4"},
			{Name: "/dev/ttyUSB0", IsUSB: true, VID: "1a86", PID: "7523", Product: "flipper lookalike"},
			{Name: "COM7", IsUSB: true, VID: "0483", PID: "5740"},
		}, nil
	}

	for asked, want := range map[string]string{"/dev/ttyACM0": "/dev/ttyACM0", "com7": "COM7"} {
		got, err := FlipperPort(asked)
		if err != nil || got != want {
			t.Errorf("FlipperPort(%q) = %q, %v; want %q", asked, got, err, want)
		}
	}
	for _, asked := range []string{"/dev/ttyACM1", "/dev/ttyUSB0", "/dev/ttyacm0", "/dev/sda", "../../etc/passwd"} {
		if _, err := FlipperPort(asked); !errors.Is(err, ErrNotFlipperPort) {
			t.Errorf("FlipperPort(%q) = %v; want ErrNotFlipperPort", asked, err)
		}
	}

	ports, err := ListSerialPorts()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ports {
		want := p.Port == "/dev/ttyACM0" || p.Port == "COM7"
		if p.Flipper != want {
			t.Errorf("ListSerialPorts marks %s as Flipper=%v; want %v", p.Port, p.Flipper, want)
		}
	}
}

func TestABluetoothDeviceIsAFlipperByNameOrService(t *testing.T) {
	cases := []struct {
		name  string
		uuids []string
		want  bool
	}{
		{"Flipper Abc", nil, true},
		{"flipper", nil, true},
		{"", []string{"0000180a-0000-1000-8000-00805f9b34fb", "8FE5B3D5-2E7F-4A98-2A48-7ACC60FE0000"}, true},
		{"My Renamed Device", []string{"00003082-0000-1000-8000-00805f9b34fb"}, true},
		{"Headphones", []string{"0000110b-0000-1000-8000-00805f9b34fb"}, false},
		{"My Flipper", nil, false},
		{"", nil, false},
	}
	for _, c := range cases {
		if got := looksLikeFlipper(c.name, c.uuids); got != c.want {
			t.Errorf("looksLikeFlipper(%q, %v) = %v; want %v", c.name, c.uuids, got, c.want)
		}
	}
	if hasSerialService([]string{"0000180a-0000-1000-8000-00805f9b34fb"}) {
		t.Error("a device without the Flipper serial service was taken as one")
	}
}
