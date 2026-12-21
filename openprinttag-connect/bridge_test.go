package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func init() { keyPause = 0 }

const testKey = "bridge-key-0123456789"

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON: %v: %s", err, w.Body)
	}
	return m
}

func attach(t *testing.T, h http.Handler) string {
	t.Helper()
	w := call(t, h, "POST", "/bridge/attach", `{"key":"bridge-key-0123456789","name":"Flipper\nPC","app_version":2}`, "user:1")
	if w.Code != http.StatusOK {
		t.Fatalf("attach: %d %s", w.Code, w.Body)
	}
	return decode(t, w)["session"].(string)
}

func waitJob(t *testing.T, s *server) job {
	t.Helper()
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		j := s.job
		s.mu.Unlock()
		if !j.Running {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the job did not end")
	return job{}
}

func TestABridgedFlipperReadsAndWrites(t *testing.T) {
	s, h := bridged(t)
	session := attach(t, h)
	if st := decode(t, call(t, h, "GET", "/status", "", "user:1")); st["connected"] != true || !strings.HasPrefix(st["transport"].(string), "bridge:") {
		t.Fatalf("status after attach: %v", st)
	}
	if b := decode(t, call(t, h, "GET", "/status", "", "user:1"))["bridge"].(map[string]any); b["enabled"] != true || b["attached"] != true {
		t.Errorf("bridge state after attach: %v", b)
	}

	if w := call(t, h, "POST", "/read", "{}", "user:1"); w.Code != http.StatusOK {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	w := call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1")
	cmd := decode(t, w)["command"].(map[string]any)
	if cmd["op"] != "read" {
		t.Fatalf("command %v, want read", cmd)
	}
	img := make([]byte, 80*4)
	res, _ := json.Marshal(map[string]any{
		"key": testKey, "session": session, "id": cmd["id"], "ok": true,
		"memory": base64.StdEncoding.EncodeToString(img), "uid": "E004010800000001", "block_count": 80, "block_size": 4,
	})
	if w := call(t, h, "POST", "/bridge/result", string(res), "user:1"); w.Code != http.StatusOK {
		t.Fatalf("result: %d %s", w.Code, w.Body)
	}
	if j := waitJob(t, s); j.Error != "" {
		t.Fatalf("read job: %s", j.Error)
	}
	if tag := s.currentTag(); tag == nil || len(tag.Image) != len(img) || hex.EncodeToString(tag.UID) != "e004010800000001" {
		t.Fatalf("tag after read: %+v", tag)
	}

	if w := call(t, h, "POST", "/write", `{"main":{"material_class":"FFF"}}`, "user:1"); w.Code != http.StatusOK {
		t.Fatalf("write: %d %s", w.Code, w.Body)
	}
	cmd = decode(t, call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"))["command"].(map[string]any)
	if cmd["op"] != "write" || cmd["image"] == "" {
		t.Fatalf("command %v, want write with an image", cmd)
	}
	res, _ = json.Marshal(map[string]any{"key": testKey, "session": session, "id": cmd["id"], "ok": true, "uid": "E004010800000001", "written": 3})
	call(t, h, "POST", "/bridge/result", string(res), "user:1")
	if j := waitJob(t, s); j.Error != "" || j.Message != "3 blocks written" {
		t.Fatalf("write job: %+v", j)
	}
}

func TestABridgeFailureReachesThePage(t *testing.T) {
	s, h := bridged(t)
	session := attach(t, h)
	call(t, h, "POST", "/read", "{}", "user:1")
	cmd := decode(t, call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"))["command"].(map[string]any)
	res, _ := json.Marshal(map[string]any{"key": testKey, "session": session, "id": cmd["id"], "ok": false, "error": "no tag\x00 found"})
	call(t, h, "POST", "/bridge/result", string(res), "user:1")
	if j := waitJob(t, s); j.Error != "no tag  found" {
		t.Fatalf("job error %q", j.Error)
	}
}

func TestABridgedTagIsCheckedLikeALocalOne(t *testing.T) {
	s, h := bridged(t)
	session := attach(t, h)
	call(t, h, "POST", "/read", "{}", "user:1")
	cmd := decode(t, call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"))["command"].(map[string]any)
	res, _ := json.Marshal(map[string]any{
		"key": testKey, "session": session, "id": cmd["id"], "ok": true,
		"memory": base64.StdEncoding.EncodeToString(make([]byte, maxImportSize+1)), "uid": "01", "block_count": 80, "block_size": 4,
	})
	call(t, h, "POST", "/bridge/result", string(res), "user:1")
	if j := waitJob(t, s); j.Error == "" {
		t.Fatal("a tag larger than a tag can be was taken")
	}
	if s.currentTag() != nil {
		t.Fatal("the refused tag was kept")
	}
}

func TestASessionNobodyHoldsIsGone(t *testing.T) {
	_, h := bridged(t)
	first := attach(t, h)
	for _, session := range []string{"", "nope"} {
		if w := call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"); w.Code != http.StatusGone {
			t.Errorf("session %q: %d, want 410", session, w.Code)
		}
	}
	attach(t, h) // another computer takes over
	if w := call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+first+`"}`, "user:1"); w.Code != http.StatusGone {
		t.Errorf("the replaced session: %d, want 410", w.Code)
	}
}

func TestDetachAndDisconnectEndTheBridge(t *testing.T) {
	s, h := bridged(t)
	session := attach(t, h)
	if w := call(t, h, "POST", "/bridge/detach", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"); w.Code != http.StatusOK {
		t.Fatalf("detach: %d %s", w.Code, w.Body)
	}
	if st := decode(t, call(t, h, "GET", "/status", "", "user:1")); st["connected"] != false {
		t.Errorf("still connected after detach: %v", st)
	}
	if b := decode(t, call(t, h, "GET", "/status", "", "user:1"))["bridge"].(map[string]any); b["enabled"] != true || b["attached"] != false {
		t.Errorf("bridge state after detach: %v", b)
	}
	session = attach(t, h)
	call(t, h, "POST", "/disconnect", "{}", "user:1")
	if w := call(t, h, "POST", "/bridge/next", `{"key":"bridge-key-0123456789","session":"`+session+`"}`, "user:1"); w.Code != http.StatusGone {
		t.Errorf("after disconnect on the page: %d, want 410", w.Code)
	}
	_ = s
}

func TestEventsFromTheBridgedFlipper(t *testing.T) {
	s, h := bridged(t)
	session := attach(t, h)
	call(t, h, "POST", "/bridge/event", `{"key":"bridge-key-0123456789","session":"`+session+`","status":"hold a tag","request":"read"}`, "user:1")
	st := decode(t, call(t, h, "GET", "/status", "", "user:1"))
	if st["status"] != "hold a tag" {
		t.Errorf("status %v", st["status"])
	}
	if req, _ := st["flipper_request"].(map[string]any); req["kind"] != "read" {
		t.Errorf("flipper_request %v", st["flipper_request"])
	}
	_ = s
}

func TestTagsTravelBothWays(t *testing.T) {
	s, h := bridged(t)
	if w := call(t, h, "POST", "/bridge/pull", `{"key":"bridge-key-0123456789"}`, "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("no tag yet: %d, want 400", w.Code)
	}
	img := make([]byte, 80*4)
	body, _ := json.Marshal(map[string]any{"key": testKey, "data": base64.StdEncoding.EncodeToString(img), "uid": "E0 04 01", "block_count": 80, "block_size": 4})
	if w := call(t, h, "POST", "/bridge/tag", string(body), "user:1"); w.Code != http.StatusOK {
		t.Fatalf("push: %d %s", w.Code, w.Body)
	}
	if tag := s.currentTag(); tag == nil || len(tag.Image) != len(img) || tag.Source != "file" {
		t.Fatalf("tag after push: %+v", tag)
	}
	// The page reloads its editor when this counter changes, also for a tag with the same UID.
	first := decode(t, call(t, h, "GET", "/status", "", "user:1"))["tag_push"]
	if w := call(t, h, "POST", "/bridge/tag", string(body), "user:1"); w.Code != http.StatusOK {
		t.Fatalf("second push: %d %s", w.Code, w.Body)
	}
	if second := decode(t, call(t, h, "GET", "/status", "", "user:1"))["tag_push"]; second == first {
		t.Errorf("tag_push did not change after a second push: %v", second)
	}
	got := decode(t, call(t, h, "POST", "/bridge/pull", `{"key":"bridge-key-0123456789"}`, "user:1"))
	if got["uid"] != "e00401" || got["block_count"] != float64(80) {
		t.Errorf("pull: %v", got)
	}
	big, _ := json.Marshal(map[string]any{"key": testKey, "data": base64.StdEncoding.EncodeToString(make([]byte, maxImportSize+1))})
	if w := call(t, h, "POST", "/bridge/tag", string(big), "user:1"); w.Code != http.StatusBadRequest {
		t.Errorf("an oversized tag: %d, want 400", w.Code)
	}
}

// bridged is an operator's server with the bridge key set.
func bridged(t *testing.T) (*server, http.Handler) {
	t.Helper()
	s, h := operator(t)
	s.settings.BridgeKey = testKey
	return s, h
}

func TestTheBridgeNeedsItsKeyBesidesTheCaller(t *testing.T) {
	s, h := operator(t)
	routes := []struct{ method, path string }{
		{"POST", "/bridge/check"}, {"POST", "/bridge/attach"}, {"POST", "/bridge/next"}, {"POST", "/bridge/result"},
		{"POST", "/bridge/event"}, {"POST", "/bridge/detach"}, {"POST", "/bridge/tag"}, {"POST", "/bridge/pull"},
	}
	// No key configured: the bridge is off, whatever the caller sends.
	for _, rt := range routes {
		if w := call(t, h, rt.method, rt.path, `{"key":"`+testKey+`"}`, "user:1"); w.Code != http.StatusForbidden {
			t.Errorf("%s without a configured key: %d, want 403", rt.path, w.Code)
		}
	}
	// A key shorter than the minimum counts as none.
	s.settings.BridgeKey = "short"
	if w := call(t, h, "POST", "/bridge/attach", `{"key":"short"}`, "user:1"); w.Code != http.StatusForbidden {
		t.Errorf("a short key: %d, want 403", w.Code)
	}
	s.settings.BridgeKey = testKey
	for _, body := range []string{`{}`, `{"key":""}`, `{"key":"bridge-key-0123456780"}`, `{"key":"` + testKey + ` "}`} {
		for _, rt := range routes {
			if w := call(t, h, rt.method, rt.path, body, "user:1"); w.Code != http.StatusForbidden {
				t.Errorf("%s with %s: %d, want 403", rt.path, body, w.Code)
			}
		}
	}
	if s.dev != nil {
		t.Error("a refused attach left a device")
	}
	if w := call(t, h, "POST", "/bridge/attach", `{"key":"`+testKey+`","name":"x"}`, "user:1"); w.Code != http.StatusOK {
		t.Errorf("the right key: %d %s", w.Code, w.Body)
	}
}

func TestPushedTagSource(t *testing.T) {
	data := base64.StdEncoding.EncodeToString(make([]byte, 320))
	for _, c := range []struct{ source, uid, want string }{
		{"tag", "e004010800000001", "tag"},
		{"tag", "", "file"},
		{"", "e004010800000001", "file"},
	} {
		got, f := bridgeTag(bridgeBody{Data: data, Source: c.source, bridgeResult: bridgeResult{UID: c.uid}})
		if f != nil || got.Source != c.want {
			t.Errorf("bridgeTag(%q, %q) = %+v %v, want %s", c.source, c.uid, got, f, c.want)
		}
	}
}
