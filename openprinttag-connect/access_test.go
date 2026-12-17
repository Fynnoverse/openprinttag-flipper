package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/accessapi"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"

	"github.com/fynnoverse/openprinttag-connect/internal/flipper"
)

// fakeAccess answers like the host: allowed only for the listed actions, and it
// records every question.
type fakeAccess struct {
	mu      sync.Mutex
	allowed map[string]bool
	asked   []accessapi.CheckParams
}

func (f *fakeAccess) Check(_ context.Context, p accessapi.CheckParams) (accessapi.Decision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, p)
	return accessapi.Decision{Allowed: f.allowed[p.Action]}, nil
}

// call sends one request through the routes as the host would, as principal.
func call(t *testing.T, h http.Handler, method, path, body, principal string) *httptest.ResponseRecorder {
	t.Helper()
	r, err := routesapi.Request{Method: method, Path: path, Body: []byte(body), Principal: principal}.HTTP(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// Every route, with the action it asks about. A route missing here fails
// TestEveryRouteIsListed.
//
//nolint:gochecknoglobals // the table of the tests below.
var routeActions = []struct{ method, path, action string }{
	{"GET", "/status", actionView},
	{"GET", "/schema", actionView},
	{"GET", "/links", actionView},
	{"POST", "/encode", actionView},
	{"POST", "/uuids", actionView},
	{"POST", "/ports", actionOperate},
	{"POST", "/ble/devices", actionOperate},
	{"POST", "/connect", actionOperate},
	{"POST", "/ble/pair", actionOperate},
	{"POST", "/ble/pin", actionOperate},
	{"POST", "/disconnect", actionOperate},
	{"POST", "/read", actionOperate},
	{"POST", "/write", actionOperate},
	{"POST", "/cancel", actionOperate},
	{"POST", "/reject", actionOperate},
	{"POST", "/new", actionOperate},
	{"POST", "/import", actionOperate},
	{"POST", "/bridge/check", actionOperate},
	{"POST", "/bridge/attach", actionOperate},
	{"POST", "/bridge/next", actionOperate},
	{"POST", "/bridge/result", actionOperate},
	{"POST", "/bridge/event", actionOperate},
	{"POST", "/bridge/detach", actionOperate},
	{"POST", "/bridge/tag", actionOperate},
	{"POST", "/bridge/pull", actionView},
	{"PUT", "/links/abc", actionOperate},
	{"DELETE", "/links/abc", actionOperate},
}

func TestEveryRouteAsksTheHost(t *testing.T) {
	for _, rt := range routeActions {
		access := &fakeAccess{allowed: map[string]bool{}}
		s := newServer(context.Background())
		s.setAccess(access)
		w := call(t, s.routes(), rt.method, rt.path, "{}", "user:1")
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s without the right: status %d, want 403", rt.method, rt.path, w.Code)
		}
		if len(access.asked) != 1 {
			t.Fatalf("%s %s asked %d questions, want 1", rt.method, rt.path, len(access.asked))
		}
		got := access.asked[0]
		want := accessapi.CheckParams{Subject: "user:1", Action: rt.action, ObjectType: objectKind, ObjectID: "sink"}
		if got != want {
			t.Errorf("%s %s asked %+v, want %+v", rt.method, rt.path, got, want)
		}
	}
}

func TestARequestWithoutCallerIsRefusedUnasked(t *testing.T) {
	for _, rt := range routeActions {
		access := &fakeAccess{allowed: map[string]bool{actionView: true, actionOperate: true}}
		s := newServer(context.Background())
		s.setAccess(access)
		w := call(t, s.routes(), rt.method, rt.path, "{}", "")
		if w.Code != http.StatusForbidden || len(access.asked) != 0 {
			t.Errorf("%s %s without caller: status %d after %d questions, want 403 after none",
				rt.method, rt.path, w.Code, len(access.asked))
		}
	}
}

func TestAViewerReadsButDoesNotOperate(t *testing.T) {
	s := newServer(context.Background())
	s.setAccess(&fakeAccess{allowed: map[string]bool{actionView: true}})
	h := s.routes()
	if w := call(t, h, "GET", "/status", "", "user:1"); w.Code != http.StatusOK {
		t.Errorf("GET /status as viewer: %d, want 200", w.Code)
	}
	if w := call(t, h, "POST", "/disconnect", "{}", "user:1"); w.Code != http.StatusForbidden {
		t.Errorf("POST /disconnect as viewer: %d, want 403", w.Code)
	}
}

func TestNoGetTouchesTheHardware(t *testing.T) {
	s := newServer(context.Background())
	s.setAccess(&fakeAccess{allowed: map[string]bool{actionView: true, actionOperate: true}})
	h := s.routes()
	for _, path := range []string{"/ports", "/ble/devices"} {
		if w := call(t, h, "GET", path, "", "user:1"); w.Code == http.StatusOK {
			t.Errorf("GET %s answered 200; listing ports and searching take POST", path)
		}
	}
}

func TestEveryRouteIsListed(t *testing.T) {
	listed := map[string]bool{}
	for _, rt := range routeActions {
		listed[rt.method+" "+strings.Replace(rt.path, "/links/abc", "/links/{key}", 1)] = true
	}
	for _, line := range strings.Split(routesSource(t), "\n") {
		_, rest, ok := strings.Cut(line, `handle("`)
		if !ok {
			continue
		}
		pattern, _, _ := strings.Cut(rest, `"`)
		if !listed[pattern] {
			t.Errorf("route %s is not in routeActions", pattern)
		}
	}
}

func TestPairingTakesOnlyAScannedFlipper(t *testing.T) {
	s := newServer(context.Background())
	s.rememberFlippers([]flipper.BLEDevice{
		{Address: "80:e1:26:00:00:01", Name: "Flipper Abc", Flipper: true},
		{Address: "11:22:33:44:55:66", Name: "Headphones"},
	})
	if addr, ok := s.scannedFlipper("80:E1:26:00:00:01"); !ok || addr != "80:E1:26:00:00:01" {
		t.Errorf("the scanned Flipper was not taken: %q %v", addr, ok)
	}
	if _, ok := s.scannedFlipper("11:22:33:44:55:66"); ok {
		t.Error("a device the search did not mark as a Flipper was taken")
	}
	if _, ok := s.scannedFlipper("AA:BB:CC:DD:EE:FF"); ok {
		t.Error("an address the search never found was taken")
	}
	s.rememberFlippers(nil)
	if _, ok := s.scannedFlipper("80:E1:26:00:00:01"); ok {
		t.Error("a Flipper of an earlier search was still taken after a new search")
	}
}

func routesSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
