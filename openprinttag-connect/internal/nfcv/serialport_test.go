package nfcv_test

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv"
	"github.com/fynnoverse/openprinttag-connect/internal/nfcv/nfcvtest"
)

func listing(ports ...*enumerator.PortDetails) func() {
	restore := nfcv.SetDetailedPorts(func() ([]*enumerator.PortDetails, error) { return ports, nil })
	return restore
}

var (
	readerPort  = &enumerator.PortDetails{Name: "COM7", IsUSB: true, VID: "10C4", PID: "EA60", Product: "CP2102"}
	flipperPort = &enumerator.PortDetails{Name: "COM3", IsUSB: true, VID: "0483", PID: "5740"}
	otherPort   = &enumerator.PortDetails{Name: "COM9", IsUSB: true, VID: "1A86", PID: "7523"}
)

func TestParseAllowList(t *testing.T) {
	got := nfcv.ParseAllowList("COM7, /dev/ttyUSB0;\t/dev/ttyACM1  \x01bad  " + string(make([]byte, 0)))
	want := []string{"COM7", "/dev/ttyUSB0", "/dev/ttyACM1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	long := make([]byte, 65)
	for i := range long {
		long[i] = 'a'
	}
	if got := nfcv.ParseAllowList(string(long)); len(got) != 0 {
		t.Errorf("an entry of 65 characters was kept: %q", got)
	}
	if got := nfcv.ParseAllowList(""); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestReaderPortRules(t *testing.T) {
	defer listing(readerPort, flipperPort, otherPort)()
	allow := []string{"com7", "COM3"} // Windows names compare without case
	if p, err := nfcv.ReaderPort(allow, "Com7"); err != nil || p != "COM7" {
		t.Errorf("an allowed port: %q, %v", p, err)
	}
	for name, c := range map[string]struct {
		allow []string
		port  string
	}{
		"off by default":   {nil, "COM7"},
		"not on the list":  {allow, "COM9"},
		"not listed":       {append([]string{"COM8"}, allow...), "COM8"},
		"a Flipper":        {allow, "COM3"},
		"a prefix of one":  {allow, "COM"},
		"a longer name":    {allow, "COM70"},
		"another spelling": {allow, "\\\\.\\COM7"},
	} {
		if p, err := nfcv.ReaderPort(c.allow, c.port); !errors.Is(err, nfcv.ErrReaderNotAllowed) {
			t.Errorf("%s: got %q, %v", name, p, err)
		}
	}
	// other systems compare exactly
	restore := listing(&enumerator.PortDetails{Name: "/dev/ttyUSB0"})
	defer restore()
	if _, err := nfcv.ReaderPort([]string{"/dev/ttyusb0"}, "/dev/ttyUSB0"); !errors.Is(err, nfcv.ErrReaderNotAllowed) {
		t.Errorf("case differs: %v", err)
	}
	if p, err := nfcv.ReaderPort([]string{"/dev/ttyUSB0"}, "/dev/ttyUSB0"); err != nil || p != "/dev/ttyUSB0" {
		t.Errorf("%q, %v", p, err)
	}
}

func TestAllowedPorts(t *testing.T) {
	defer listing(readerPort, flipperPort, otherPort)()
	got, err := nfcv.AllowedPorts([]string{"COM7", "COM3", "COM8"})
	if err != nil || len(got) != 1 || got[0].Port != "COM7" || got[0].Description == "" {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, _ := nfcv.AllowedPorts(nil); len(got) != 0 {
		t.Errorf("with no list: %+v", got)
	}
}

// fakePort is a serial.Port on one end of a pipe.
type fakePort struct {
	serial.Port
	c      net.Conn
	closed bool
}

func (f *fakePort) Read(b []byte) (int, error)         { return f.c.Read(b) }
func (f *fakePort) Write(b []byte) (int, error)        { return f.c.Write(b) }
func (f *fakePort) SetReadTimeout(time.Duration) error { return nil }
func (f *fakePort) Close() error                       { f.closed = true; return f.c.Close() }

func TestOpenReader(t *testing.T) {
	v := vectors(t)
	spec := v.Tags["small"]
	defer listing(readerPort)()

	host, dev := net.Pipe()
	fp := &fakePort{c: host}
	tag := nfcvtest.NewTag(&spec, nfcvtest.Faults{})
	go nfcvtest.ServeReader(dev, "ESP32 test\x07reader", tag)
	defer nfcv.SetOpenPort(func(string) (serial.Port, error) { return fp, nil })()

	tr, info, port, err := nfcv.OpenReader(context.Background(), []string{"COM7"}, "com7")
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if port != "COM7" || info.Name != "ESP32 testreader" {
		t.Errorf("port %q, info %+v", port, info)
	}
	layer := &nfcv.Layer{T: tr, PollInterval: time.Millisecond}
	if got, err := layer.ReadTag(context.Background(), time.Second); err != nil || got.BlockCount != 8 {
		t.Errorf("read %+v, %v", got, err)
	}
}

func TestOpenReaderRefusesWhatIsNotAReader(t *testing.T) {
	defer listing(readerPort, flipperPort)()
	opened := 0
	defer nfcv.SetOpenPort(func(string) (serial.Port, error) {
		opened++
		return nil, errors.New("must not be opened")
	})()
	for _, port := range []string{"COM3", "COM9", "COM1"} {
		if _, _, _, err := nfcv.OpenReader(context.Background(), []string{"COM7", "COM3"}, port); err == nil {
			t.Errorf("%s was opened", port)
		}
	}
	if opened != 0 {
		t.Errorf("a refused port was opened %d times", opened)
	}
}

func TestOpenReaderClosesAPortThatDoesNotAnswer(t *testing.T) {
	defer listing(readerPort)()
	host, dev := net.Pipe()
	defer dev.Close()
	fp := &fakePort{c: host}
	go func() { // reads the INFO request and stays silent
		buf := make([]byte, 64)
		for {
			if _, err := dev.Read(buf); err != nil {
				return
			}
		}
	}()
	defer nfcv.SetOpenPort(func(string) (serial.Port, error) { return fp, nil })()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, _, _, err := nfcv.OpenReader(ctx, []string{"COM7"}, "COM7"); err == nil {
		t.Fatal("a silent device was accepted")
	}
	if !fp.closed {
		t.Error("the port was left open")
	}
}
