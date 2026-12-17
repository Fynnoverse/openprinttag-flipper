package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv"
	"github.com/fynnoverse/openprinttag-connect/internal/nfcv/nfcvtest"
)

// Other readers are off unless the operator lists a port, and then only that port opens.

func TestReadersAreOffByDefault(t *testing.T) {
	s, h := operator(t)
	if w := call(t, h, "POST", "/connect", `{"type":"reader","port":"COM7"}`, "user:1"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "READER_NOT_ALLOWED") {
		t.Errorf("connect: %d %s", w.Code, w.Body)
	}
	if err := s.connect("reader:COM7"); err == nil {
		t.Error("autoconnect to a reader opened with the feature off")
	}
	w := call(t, h, "GET", "/status", "", "user:1")
	var st map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &st)
	if st["readers"] != false {
		t.Errorf("status readers = %v", st["readers"])
	}
}

func TestReaderPortsAreChecked(t *testing.T) {
	s, h := operator(t)
	s.configure(Settings{ReaderPorts: "COM7, /dev/ttyUSB0"}, "")
	if got := s.readerPorts(); len(got) != 2 {
		t.Fatalf("allow list %q", got)
	}
	// The port check is the system's; here it allows COM7 only, as listed.
	defer func(c func([]string, string) (string, error), a func([]string) ([]nfcv.PortInfo, error)) {
		checkReaderPort, allowedReaderPorts = c, a
	}(checkReaderPort, allowedReaderPorts)
	checkReaderPort = func(allow []string, name string) (string, error) {
		if strings.EqualFold(name, "COM7") {
			return "COM7", nil
		}
		return "", nfcv.ErrReaderNotAllowed
	}
	allowedReaderPorts = func([]string) ([]nfcv.PortInfo, error) {
		return []nfcv.PortInfo{{Port: "COM7", Description: "CP2102"}}, nil
	}

	if w := call(t, h, "POST", "/connect", `{"type":"reader","port":"COM3"}`, "user:1"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "READER_NOT_ALLOWED") {
		t.Errorf("a port that is not allowed: %d %s", w.Code, w.Body)
	}
	w := call(t, h, "POST", "/ports", "", "user:1")
	var ports struct {
		Readers []nfcv.PortInfo `json:"readers"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &ports)
	if len(ports.Readers) != 1 || ports.Readers[0].Port != "COM7" {
		t.Errorf("/ports readers: %s", w.Body)
	}
	if w := call(t, h, "GET", "/status", "", "user:1"); !strings.Contains(w.Body.String(), `"readers":true`) {
		t.Errorf("status: %s", w.Body)
	}
}

func TestReaderConnectReadWrite(t *testing.T) {
	v, err := nfcvtest.LoadVectors("../docs/multi-reader/test-vectors/vectors.json")
	if os.IsNotExist(err) {
		t.Skip("test vectors not found")
	}
	if err != nil {
		t.Fatal(err)
	}
	spec := v.Tags["small"]
	tag := nfcvtest.NewTag(&spec, nfcvtest.Faults{})

	s, _ := operator(t)
	s.configure(Settings{ReaderPorts: "COM7"}, "")
	var opened []string
	var far net.Conn // the reader's end of the link
	defer func(o func(context.Context, []string, string) (*nfcv.SerialTransceiver, *nfcv.ReaderInfo, string, error)) {
		openReaderPort = o
	}(openReaderPort)
	openReaderPort = func(_ context.Context, allow []string, port string) (*nfcv.SerialTransceiver, *nfcv.ReaderInfo, string, error) {
		opened = append(opened, port)
		host, dev := net.Pipe()
		far = dev
		go nfcvtest.ServeReader(dev, "ESP32 test", tag)
		tr := nfcv.NewSerialTransceiver(host)
		return tr, &nfcv.ReaderInfo{Name: "ESP32 test"}, "COM7", nil
	}

	if err := s.connect("reader:COM7"); err != nil {
		t.Fatal(err)
	}
	defer s.shutdown()
	if len(opened) != 1 {
		t.Fatalf("opened %v", opened)
	}
	st := s.stateView()
	if st["connected"] != true || st["transport"] != "Reader COM7 (ESP32 test)" || st["target"] != "reader:COM7" {
		t.Errorf("state %v", st)
	}

	dev, f := s.needDevice()
	if f != nil {
		t.Fatal(f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tg, err := dev.ReadTag(ctx)
	if err != nil || tg.BlockCount != 8 {
		t.Fatalf("read %+v, %v", tg, err)
	}
	img := bytes.Clone(tg.Image)
	img[4] = 0xEE
	if _, written, _, err := dev.WriteTag(ctx, img, tg.UID); err != nil || written != 1 {
		t.Fatalf("write %d, %v", written, err)
	}

	// the link drops: the device is gone, like a Flipper that is unplugged
	far.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, f := s.needDevice(); f != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("a lost link did not clear the device")
}
