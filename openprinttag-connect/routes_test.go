package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fynnoverse/openprinttag-connect/internal/flipper"
)

// operator is a server whose every caller may view and operate.
func operator(t *testing.T) (*server, http.Handler) {
	t.Helper()
	s := newServer(context.Background())
	s.setAccess(&fakeAccess{allowed: map[string]bool{actionView: true, actionOperate: true}})
	return s, s.routes()
}

func importBody(name string, data []byte) string {
	b, _ := json.Marshal(map[string]string{"name": name, "data": base64.StdEncoding.EncodeToString(data)})
	return string(b)
}

func TestImportIsLimitedToATagsSize(t *testing.T) {
	s, h := operator(t)
	if w := call(t, h, "POST", "/import", importBody("tag.bin", make([]byte, maxImportSize)), "user:1"); w.Code != http.StatusOK {
		t.Fatalf("a %d byte image: %d %s", maxImportSize, w.Code, w.Body)
	}
	if s.currentTag() == nil || len(s.currentTag().Image) != maxImportSize {
		t.Fatal("the image was not taken")
	}
	if w := call(t, h, "POST", "/import", importBody("big.bin", make([]byte, maxImportSize+1)), "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("a %d byte image: %d, want 400", maxImportSize+1, w.Code)
	}
	if len(s.currentTag().Image) != maxImportSize {
		t.Error("a refused import replaced the tag")
	}
	huge := `{"name":"x.bin","data":"` + strings.Repeat("A", maxImportData+4) + `"}`
	if w := call(t, h, "POST", "/import", huge, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("data longer than %d: %d, want 400", maxImportData, w.Code)
	}
	// A small .nfc dump whose header claims a huge layout.
	nfc := "Filetype: Flipper NFC device\nUID: E0 04 01 08 00 00 00 01\nBlock Count: 100000000\nBlock Size: 04\nData Content: 00 00 00 00\n"
	if w := call(t, h, "POST", "/import", importBody("x.nfc", []byte(nfc)), "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf(".nfc with 100000000 blocks: %d, want 400", w.Code)
	}
	nfc = strings.Replace(nfc, "100000000", "1", 1)
	if w := call(t, h, "POST", "/import", importBody("x.nfc", []byte(nfc)), "user:1"); w.Code != http.StatusOK {
		t.Errorf(".nfc with 1 block: %d %s", w.Code, w.Body)
	}
}

func TestLinkKeys(t *testing.T) {
	for key, ok := range map[string]bool{
		"0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d": true,
		"uid-e004010800000001":                 true,
		"uid-ab":                               true,
		"uid-" + strings.Repeat("a", 32):       true,
		"uid-" + strings.Repeat("a", 33):       false,
		"uid-a":                                false,
		"uid-":                                 false,
		"uid-xyz0":                             false,
		"0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d":     false,
		"0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5":  false,
		"0a1b2c3d-4e5f-6a7b-8c9d0-e1f2a3b4c5d": false,
		"0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5g": false,
		"0A1B2C3D-4E5F-6A7B-8C9D-0E1F2A3B4C5D": false,
		"abc":                                  false,
		"../links":                             false,
	} {
		if validLinkKey(key) != ok {
			t.Errorf("validLinkKey(%q) = %v, want %v", key, !ok, ok)
		}
	}

	s, h := operator(t)
	if w := call(t, h, "PUT", "/links/uid-E004010800000001", `{"spool_id":3}`, "user:1"); w.Code != http.StatusOK {
		t.Errorf("PUT a UID key in upper case: %d %s", w.Code, w.Body)
	}
	// The tag's fields stay with the link when a later call leaves them out.
	call(t, h, "PUT", "/links/uid-ab", `{"spool_id":3,"tag":{"main":{"material_name":"x"},"aux":{}}}`, "user:1")
	call(t, h, "PUT", "/links/uid-ab", `{"spool_id":3}`, "user:1")
	if got := s.links.Links["uid-ab"].Tag; got == nil || got.Main["material_name"] != "x" {
		t.Fatalf("saved tag = %+v", got)
	}
	// A later save without a UID keeps the saved one.
	call(t, h, "PUT", "/links/uid-ab", `{"spool_id":3,"tag":{"main":{"material_name":"x"},"uid":"E004010800000001"}}`, "user:1")
	call(t, h, "PUT", "/links/uid-ab", `{"spool_id":3,"tag":{"main":{"material_name":"x"}}}`, "user:1")
	if got := s.links.Links["uid-ab"].Tag.UID; got != "E004010800000001" {
		t.Fatalf("saved UID = %q", got)
	}
	// New data for a spool's tag carries its UID.
	if w := call(t, h, "POST", "/new", `{"uid":"E004010800000001"}`, "user:1"); w.Code != http.StatusOK {
		t.Fatalf("new with uid: %d %s", w.Code, w.Body)
	}
	if got := s.currentTag(); got.Source != "spool" || len(got.UID) != 8 {
		t.Fatalf("tag = %+v", got)
	}
	if w := call(t, h, "POST", "/new", `{"uid":"zz"}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Fatalf("new with a bad uid: %d", w.Code)
	}
	big := `{"spool_id":3,"tag":{"main":{"material_name":"` + strings.Repeat("x", maxSavedTag) + `"}}}`
	if w := call(t, h, "PUT", "/links/uid-ab", big, "user:1"); w.Code != http.StatusBadRequest {
		t.Fatalf("too large tag: %d", w.Code)
	}
	for color, want := range map[string]int{
		`"#3d3e3d"`:                  http.StatusOK,
		`"#3D3E3DFF"`:                http.StatusOK,
		`"url(https://example.com)"`: http.StatusBadRequest,
		`"#3d3e3d url(//x)"`:         http.StatusBadRequest,
		`"#3d3e3d\n"`:                http.StatusBadRequest,
		`"#3d3"`:                     http.StatusBadRequest,
		`["#3d3e3d"]`:                http.StatusBadRequest,
		`null`:                       http.StatusBadRequest,
	} {
		body := `{"spool_id":3,"tag":{"main":{"primary_color":` + color + `}}}`
		if w := call(t, h, "PUT", "/links/uid-cd", body, "user:1"); w.Code != want {
			t.Errorf("PUT primary_color %s: %d, want %d", color, w.Code, want)
		}
	}
	if w := call(t, h, "PUT", "/links/not-a-key", `{"spool_id":3}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("PUT an invalid key: %d, want 400", w.Code)
	}
	if w := call(t, h, "PUT", "/links/uid-ab", `{"spool_id":0}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("PUT spool_id 0: %d, want 400", w.Code)
	}
}

func TestLinksAreCapped(t *testing.T) {
	s, h := operator(t)
	for i := range maxLinks {
		s.links.Links[fmt.Sprintf("uid-%08x", i)] = link{SpoolID: 1, Updated: time.Now()}
	}
	if w := call(t, h, "PUT", "/links/uid-ffffffff", `{"spool_id":2}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("link %d: %d, want 400", maxLinks+1, w.Code)
	}
	if w := call(t, h, "PUT", "/links/uid-00000001", `{"spool_id":2}`, "user:1"); w.Code != http.StatusOK {
		t.Errorf("changing an existing link at the cap: %d %s", w.Code, w.Body)
	}
	if got := s.links.Links["uid-00000001"].SpoolID; got != 2 {
		t.Errorf("spool of the changed link: %d, want 2", got)
	}
}

func TestConnectBLETakesOnlyAFoundOrKnownFlipper(t *testing.T) {
	s, h := operator(t)
	w := call(t, h, "POST", "/connect", `{"type":"ble","address":"AA:BB:CC:DD:EE:FF"}`, "user:1")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "NOT_FLIPPER") {
		t.Errorf("connect to an unknown address: %d %s, want 400 NOT_FLIPPER", w.Code, w.Body)
	}
	if s.job.Running || s.job.Seq != 0 {
		t.Error("a connect job was started for an unknown address")
	}

	s.rememberFlippers([]flipper.BLEDevice{{Address: "11:22:33:44:55:66", Name: "Headphones"}})
	if w := call(t, h, "POST", "/connect", `{"type":"ble","address":"11:22:33:44:55:66"}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("connect to a found device that is no Flipper: %d, want 400", w.Code)
	}

	// The Flipper connected before is known, in either case.
	s.links.Last = "ble:80:E1:26:00:00:01"
	if !s.knownBLE("80:e1:26:00:00:01") {
		t.Error("the Flipper connected before is not known")
	}
	if s.knownBLE("80:E1:26:00:00:02") {
		t.Error("another address is known")
	}
	s.links.Last = "usb:/dev/ttyACM0"
	if s.knownBLE("80:E1:26:00:00:01") {
		t.Error("an address is known after the last connection went to USB")
	}
}

func TestAppPath(t *testing.T) {
	for p, ok := range map[string]bool{
		defaultAppPath:                  true,
		"/ext/apps/Tools/my_app.fap":    true,
		"/ext/apps/x.fap":               true,
		"/ext/apps/../../int/x.fap":     false,
		"/ext/apps/NFC/../x.fap":        false,
		"/ext/apps/./x.fap":             false,
		"/ext/apps//x.fap":              false,
		"/ext/apps/NFC/openprinttag":    false,
		"/ext/apps/NFC/x.fap\n":         false,
		"/ext/apps\\NFC\\x.fap":         false,
		"/int/apps/x.fap":               false,
		"ext/apps/x.fap":                false,
		"":                              false,
		"/ext/apps/" + "\x00" + "x.fap": false,
	} {
		if validAppPath(p) != ok {
			t.Errorf("validAppPath(%q) = %v, want %v", p, !ok, ok)
		}
	}

	s := newServer(context.Background())
	s.configure(Settings{AppPath: "/ext/apps/../../int/evil.fap"}, "")
	if s.settings.AppPath != defaultAppPath {
		t.Errorf("app_path %q was taken", s.settings.AppPath)
	}
	s.configure(Settings{AppPath: "/ext/apps/Tools/opt.fap"}, "")
	if s.settings.AppPath != "/ext/apps/Tools/opt.fap" {
		t.Errorf("a valid app_path became %q", s.settings.AppPath)
	}
}
