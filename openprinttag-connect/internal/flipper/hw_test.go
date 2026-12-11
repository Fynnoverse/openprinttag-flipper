package flipper

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// Hardware smoke tests, skipped unless enabled:
//
//	FLIPPER_HW_PORT=COM7 go test -run TestHWSerial -v ./internal/flipper/
//	FLIPPER_HW_BLESCAN=1 go test -run TestHWScanBLE -v ./internal/flipper/
//
// They never read or write tags and stop the app again.

func TestHWSerial(t *testing.T) {
	port := os.Getenv("FLIPPER_HW_PORT")
	if port == "" {
		t.Skip("FLIPPER_HW_PORT not set")
	}
	ports, err := ListSerialPorts()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ports {
		t.Logf("port %+v", p)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tr, err := OpenSerial(ctx, port)
	if errors.Is(err, ErrPortBusy) {
		t.Skipf("port busy: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	r := NewRPC(tr)
	defer func() {
		if err := r.Close(); err != nil {
			t.Logf("close: %v", err)
		}
	}()
	start := time.Now()
	if err := r.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("RPC ping ok in %v", time.Since(start))
	if locked, err := r.DesktopLocked(ctx); err != nil {
		t.Logf("desktop locked query: %v", err)
	} else {
		t.Logf("desktop locked: %v", locked)
	}
	if locked, err := r.AppLocked(ctx); err != nil {
		t.Logf("app lock query: %v", err)
	} else {
		t.Logf("loader locked (app running): %v", locked)
	}

	d := NewDevice(r, func(s string) { t.Logf("status: %s", s) })
	v, err := d.StartApp(ctx, DefaultAppPath)
	if err != nil {
		t.Fatalf("start app: %v", err)
	}
	t.Logf("app started, protocol version %d", v)
	defer func() {
		if err := d.StopApp(ctx); err != nil {
			t.Errorf("stop app: %v", err)
		}
		select {
		case s := <-r.AppStates():
			t.Logf("app state after exit: %d", s)
		case <-time.After(3 * time.Second):
			t.Log("no app state after exit")
		}
	}()
	v2, err := d.Ping(ctx)
	if err != nil {
		t.Fatalf("app ping: %v", err)
	}
	t.Logf("app PONG version %d", v2)
}

func TestHWScanBLE(t *testing.T) {
	if os.Getenv("FLIPPER_HW_BLESCAN") == "" {
		t.Skip("FLIPPER_HW_BLESCAN not set")
	}
	devs, err := ScanBLE(context.Background(), 6*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devs {
		t.Logf("%+v", d)
	}
	t.Logf("%d devices", len(devs))
}
