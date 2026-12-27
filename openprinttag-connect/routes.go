package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/fault"

	"github.com/fynnoverse/openprinttag-connect/internal/flipper"
	"github.com/fynnoverse/openprinttag-connect/internal/opt"
)

// A read or write waits for a tag; the request that starts it answers at once
// and the page follows the job on GET /state. The host restarts a module whose
// requests hang, so nothing below blocks a request on the Flipper for long.
const (
	tagTimeout     = 30 * time.Second
	requestTTL     = 8 * time.Second // the Flipper gives up waiting after 10
	connectTimeout = 25 * time.Second
	pairTimeout    = 90 * time.Second
)

// NFC-V and NTAG tags hold at most about 2 KiB; an imported image is limited to
// twice that, and the file (base64 in the body) to what a .nfc dump of such an
// image takes. Links are limited so links.json stays small.
const (
	maxImportSize = 4 << 10
	maxImportData = 64 << 10
	maxLinks      = 5000
	maxSavedTag   = 16 << 10 // the fields of one tag kept with its link, as JSON
)

// checkImport refuses an imported tag larger than a tag can be, or with a
// layout that does not fit its size.
func checkImport(t *tagState) *fault.Fault {
	tooLarge := func(reason string) *fault.Fault {
		return BadRequest.New("the file is too large for a tag").With(fault.StringParam("reason", reason))
	}
	if len(t.Image) > maxImportSize {
		return tooLarge(fmt.Sprintf("the image has %d bytes; a tag holds at most %d", len(t.Image), maxImportSize))
	}
	if t.BlockSize < 1 || t.BlockSize > 32 || t.BlockCount < 0 || t.BlockCount > maxImportSize/t.BlockSize {
		return tooLarge(fmt.Sprintf("%d blocks of %d bytes is not a tag layout", t.BlockCount, t.BlockSize))
	}
	if len(t.UID) > 16 {
		return BadRequest.New("not a Flipper NFC file").With(fault.StringParam("reason", "the UID is longer than 16 bytes"))
	}
	return nil
}

// validLinkKey reports whether key is what the page links a tag by: the
// lowercase instance UUID (8-4-4-4-12 hex digits) or "uid-" and the tag's UID
// in lowercase hex.
func validLinkKey(key string) bool {
	if uid, ok := strings.CutPrefix(key, "uid-"); ok {
		return len(uid) >= 2 && len(uid) <= 32 && isLowerHex(uid)
	}
	parts := strings.Split(key, "-")
	if len(parts) != 5 {
		return false
	}
	for i, n := range []int{8, 4, 4, 4, 12} {
		if len(parts[i]) != n || !isLowerHex(parts[i]) {
			return false
		}
	}
	return true
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return s != ""
}

// hexColor is the only form a saved tag's colour may have: the page uses it as
// a CSS background, where url(...) would load an address.
var hexColor = regexp.MustCompile("^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$")

type job struct {
	Kind     string    `json:"kind"` // read, write, connect
	Running  bool      `json:"running"`
	Error    string    `json:"error,omitempty"`
	Message  string    `json:"message,omitempty"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`
	Seq      int       `json:"seq"`
}

type tagState struct {
	Source     string // tag, file, new
	Image      []byte // nil for "new"
	UID        []byte
	BlockCount int
	BlockSize  int
}

type linkFile struct {
	Links map[string]link `json:"links"`
	Last  string          `json:"last,omitempty"` // last connection target, usb:… or ble:…
}

type link struct {
	SpoolID int64     `json:"spool_id"`
	Updated time.Time `json:"updated"`
	Tag     *savedTag `json:"tag,omitempty"`
}

// savedTag is what the tag held, so the editor can be filled without it.
type savedTag struct {
	Main map[string]any `json:"main"`
	Aux  map[string]any `json:"aux"`
	UID  string         `json:"uid,omitempty"`
}

type server struct {
	ctx context.Context

	mu       sync.Mutex
	settings Settings
	dataDir  string
	dev      device
	target   string
	status   string
	job      job
	jobStop  context.CancelFunc
	tag      *tagState
	links    linkFile
	closed   bool
	pushSeq  int         // counts the tags OpenPrintTag PC put into the editor; the page reloads on a change
	reqID    int         // last read/write picked on the Flipper itself
	reqKind  string      // "read" or "write"
	reqAt    time.Time   // when it was picked
	pinWant  bool        // a pairing waits for the PIN the Flipper shows
	pinCh    chan uint32 // where POST /ble/pin delivers it
	access   accessChecker
	flippers map[string]bool // Bluetooth addresses the last search identified as a Flipper
}

func newServer(ctx context.Context) *server {
	return &server{ctx: ctx, settings: Settings{AppPath: defaultAppPath}, links: linkFile{Links: map[string]link{}}}
}

func (s *server) configure(set Settings, dataDir string) {
	if !validAppPath(set.AppPath) {
		if set.AppPath != "" {
			fmt.Fprintf(os.Stderr, "openprinttag: app_path %q is not /ext/apps/….fap; using %s\n", set.AppPath, defaultAppPath)
		}
		set.AppPath = defaultAppPath
	}
	s.mu.Lock()
	if set.BridgeKey != "" && len(set.BridgeKey) < minBridgeKey {
		fmt.Fprintf(os.Stderr, "openprinttag: bridge_key is shorter than %d characters; the bridge stays off\n", minBridgeKey)
	}
	s.settings = set
	s.dataDir = dataDir
	s.loadLinksLocked()
	s.mu.Unlock()
	// The operator's autoconnect runs as a job like POST /connect, so it does
	// not race a connect or pair the page starts.
	if target := set.Autoconnect; target != "" {
		if f := s.startJob("connect", func(context.Context) (string, error) {
			if err := s.connect(target); err != nil {
				return "", err
			}
			return "connected", nil
		}); f != nil {
			fmt.Fprintf(os.Stderr, "openprinttag: autoconnect to %s not started: %v\n", target, f)
		}
	}
}

// validAppPath reports whether p is a Flipper app under /ext/apps/: it ends in
// .fap and has no "..", "." or empty segments.
func validAppPath(p string) bool {
	if !strings.HasPrefix(p, "/ext/apps/") || !strings.HasSuffix(p, ".fap") || len(p) > 255 {
		return false
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f || r == '\\' {
			return false
		}
	}
	return true
}

func (s *server) shutdown() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.jobStop != nil {
		s.jobStop()
	}
	dev := s.dev
	s.dev = nil
	s.mu.Unlock()
	if dev != nil {
		dev.Close()
	}
}

// ---------------------------------------------------------------- links --

func (s *server) linksPath() string {
	if s.dataDir == "" {
		return ""
	}
	return filepath.Join(s.dataDir, "links.json")
}

func (s *server) loadLinksLocked() {
	p := s.linksPath()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var lf linkFile
	if json.Unmarshal(data, &lf) == nil {
		if lf.Links == nil {
			lf.Links = map[string]link{}
		}
		s.links = lf
	}
}

func (s *server) saveLinksLocked() error {
	p := s.linksPath()
	if p == "" {
		return nil // no data directory granted: links live until the process ends
	}
	data, _ := json.MarshalIndent(s.links, "", "  ")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// -------------------------------------------------------------- jobs --

// startJob runs fn in the background as the one job of the module.
func (s *server) startJob(kind string, fn func(ctx context.Context) (string, error)) *fault.Fault {
	s.mu.Lock()
	if s.job.Running {
		s.mu.Unlock()
		return Busy.New("a " + s.job.Kind + " is running")
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.jobStop = cancel
	s.job = job{Kind: kind, Running: true, Started: time.Now(), Seq: s.job.Seq + 1}
	seq := s.job.Seq
	s.mu.Unlock()

	go func() {
		defer cancel()
		msg, err := fn(ctx)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.job.Seq != seq {
			return
		}
		s.job.Running = false
		s.job.Finished = time.Now()
		s.job.Message = msg
		if err != nil {
			if errors.Is(err, context.Canceled) {
				s.job.Error = "cancelled"
			} else {
				s.job.Error = err.Error()
			}
		}
		s.jobStop = nil
	}()
	return nil
}

// askPIN is called by the BlueZ agent when the Flipper shows its PIN; it waits
// for POST /ble/pin.
func (s *server) askPIN(ctx context.Context) (uint32, error) {
	ch := make(chan uint32, 1)
	s.mu.Lock()
	s.pinCh, s.pinWant = ch, true
	s.status = "enter the PIN shown on the Flipper"
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.pinCh, s.pinWant = nil, false
		s.status = "pairing"
		s.mu.Unlock()
	}()
	select {
	case pin := <-ch:
		return pin, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (s *server) needDevice() (device, *fault.Fault) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dev == nil {
		return nil, NotConnected.New("connect the Flipper first")
	}
	return s.dev, nil
}

// connect opens target ("usb:<port>" or "ble:<address>") and starts the app.
func (s *server) connect(target string) error {
	kind, addr, ok := strings.Cut(target, ":")
	if !ok || addr == "" || (kind != "usb" && kind != "ble") {
		return fmt.Errorf("connection target %q is neither usb:<port> nor ble:<address>", target)
	}
	s.mu.Lock()
	old := s.dev
	s.dev = nil
	appPath := s.settings.AppPath
	s.status = "connecting"
	s.mu.Unlock()
	if old != nil {
		old.Close()
	}

	ctx, cancel := context.WithTimeout(s.ctx, connectTimeout)
	defer cancel()
	// mine and lost are guarded by s.mu. The link may drop before openDevice
	// returns, and a later connect may have replaced s.dev; gone clears s.dev
	// only while it still holds this device.
	var (
		mine device
		lost bool
	)
	dev, err := openDevice(ctx, kind, addr, appPath, func(status string) {
		s.mu.Lock()
		s.status = status
		s.mu.Unlock()
	}, func(kind string) {
		s.mu.Lock()
		s.reqID++
		s.reqKind = kind
		s.reqAt = time.Now()
		s.mu.Unlock()
	}, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		lost = true
		if mine != nil && s.dev == mine {
			s.dev = nil
			s.status = "disconnected"
		}
	})
	if err != nil {
		s.mu.Lock()
		s.status = "not connected"
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	if s.closed || lost {
		stopping := s.closed
		s.mu.Unlock()
		dev.Close()
		if stopping {
			return errors.New("the module is stopping")
		}
		return errors.New("the Flipper dropped the connection while the app started")
	}
	prev := s.dev
	mine = dev
	s.dev = dev
	s.target = target
	s.status = "connected"
	s.links.Last = target
	_ = s.saveLinksLocked()
	s.mu.Unlock()
	// Another connect finished in between; its device is not left open.
	if prev != nil && prev != dev {
		prev.Close()
	}
	return nil
}

// knownBLE reports whether address is the Bluetooth Flipper this module is or
// was last connected to.
func (s *server) knownBLE(address string) bool {
	want := "ble:" + strings.ToUpper(strings.TrimSpace(address))
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.EqualFold(s.target, want) || strings.EqualFold(s.links.Last, want)
}

// ------------------------------------------------------------- views --

// tagView decodes t; callers do not hold s.mu (a tag is replaced, never
// changed in place).
func tagView(t *tagState) map[string]any {
	if t == nil {
		return nil
	}
	v := map[string]any{"source": t.Source, "block_count": t.BlockCount, "block_size": t.BlockSize}
	if len(t.UID) > 0 {
		v["uid"] = strings.ToUpper(hex.EncodeToString(t.UID))
	}
	if t.Image != nil {
		v["size"] = len(t.Image)
		v["decoded"] = opt.Decode(t.Image)
	} else {
		v["decoded"] = map[string]any{"ok": true, "main": map[string]any{"material_class": "FFF"}, "aux": map[string]any{}, "regions": map[string]any{}}
	}
	return v
}

func (s *server) stateView() map[string]any {
	s.mu.Lock()
	t := s.tag
	st := map[string]any{
		"connected":  s.dev != nil,
		"status":     s.status,
		"job":        s.job,
		"app_path":   s.settings.AppPath,
		"persistent": s.dataDir != "",
		"can_pair":   flipper.CanPair,
		"pin_wanted": s.pinWant,
		"tag_push":   s.pushSeq,
	}
	if s.reqKind != "" && time.Since(s.reqAt) < requestTTL {
		st["flipper_request"] = map[string]any{"id": s.reqID, "kind": s.reqKind}
	}
	// enabled: a bridge key is set, so OpenPrintTag PC may attach; attached: a PC's Flipper
	// is the module's device right now.
	_, attached := s.dev.(*remoteDevice)
	st["bridge"] = map[string]any{"enabled": len(s.settings.BridgeKey) >= minBridgeKey, "attached": attached}
	if s.dev != nil {
		st["transport"] = s.dev.Name()
		st["app_version"] = s.dev.AppVersion()
	}
	if s.target != "" {
		st["target"] = s.target
	} else if s.links.Last != "" {
		st["target"] = s.links.Last
	}
	s.mu.Unlock()
	// Decoding is outside the lock, so a slow decode does not hold up the
	// other requests and the device callbacks.
	st["tag"] = tagView(t)
	return st
}

// ------------------------------------------------------------ routes --

type fields struct {
	Main        map[string]any `json:"main"`
	Aux         map[string]any `json:"aux"`
	SameTagOnly bool           `json:"same_tag_only"`
	Type        string         `json:"type"`
	Port        string         `json:"port"`
	Address     string         `json:"address"`
	Name        string         `json:"name"`
	Data        string         `json:"data"`
	SpoolID     int64          `json:"spool_id"`
	Tag         *savedTag      `json:"tag"`
	UID         string         `json:"uid"`
	PIN         string         `json:"pin"`
	Text        string         `json:"text"`
}

func readBody(r *http.Request) (fields, *fault.Fault) {
	var f fields
	if r.ContentLength == 0 {
		return f, nil
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(&f); err != nil {
		return f, BadRequest.New("the body is not valid JSON").With(fault.StringParam("reason", err.Error()))
	}
	return f, nil
}

// currentTag is the editor's tag. It is replaced, never changed in place, so
// the caller may use it after the lock is released.
func (s *server) currentTag() *tagState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tag
}

// geometry is the block count and size of t, or those of a new tag.
func geometry(t *tagState) (int, int) {
	if t != nil && t.BlockCount > 0 {
		return t.BlockCount, t.BlockSize
	}
	return 80, 4
}

// encodeTag builds the image the editor's fields describe on top of t (its
// layout and unknown fields are kept). It runs without s.mu.
func encodeTag(t *tagState, f fields) ([]byte, *fault.Fault) {
	var base []byte
	if t != nil {
		base = t.Image
	}
	bc, bs := geometry(t)
	main := f.Main
	if main == nil {
		main = map[string]any{}
	}
	img, err := opt.Encode(base, main, f.Aux, bc, bs)
	if err != nil {
		return nil, EncodeFailed.New("the fields cannot be encoded").With(fault.StringParam("reason", err.Error()))
	}
	return img, nil
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	// Every route asks the host first whether the caller may take its action
	// (access.go): view_resource to read, operate_resource to use the Flipper
	// or change data.
	handle := func(pattern, action string, fn func(w http.ResponseWriter, r *http.Request) *fault.Fault) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if f := s.may(r, action); f != nil {
				refuse(w, r, f)
				return
			}
			if f := fn(w, r); f != nil {
				refuse(w, r, f)
			}
		})
	}
	state := func(w http.ResponseWriter) *fault.Fault {
		answer(w, http.StatusOK, s.stateView())
		return nil
	}

	handle("GET /status", actionView, func(w http.ResponseWriter, _ *http.Request) *fault.Fault { return state(w) })

	handle("GET /schema", actionView, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		answer(w, http.StatusOK, opt.Schema())
		return nil
	})

	// Listing the serial ports and searching for Bluetooth devices touch the
	// server's hardware, so they are POST and take operate_resource.
	handle("POST /ports", actionOperate, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		ports, err := listPorts()
		if err != nil {
			return DeviceFailed.New("cannot list serial ports").With(fault.StringParam("reason", err.Error()))
		}
		answer(w, http.StatusOK, map[string]any{"ports": ports})
		return nil
	})

	handle("POST /ble/devices", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		devices, err := scanBLE(r.Context(), 5*time.Second)
		if err != nil {
			return DeviceFailed.New("Bluetooth scan failed").With(fault.StringParam("reason", err.Error()))
		}
		s.rememberFlippers(devices)
		answer(w, http.StatusOK, map[string]any{"devices": devices})
		return nil
	})

	handle("POST /connect", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		f, bad := readBody(r)
		if bad != nil {
			return bad
		}
		target := ""
		switch f.Type {
		case "usb":
			target = "usb:" + f.Port
		case "ble":
			target = "ble:" + f.Address
		}
		if target == "" || strings.HasSuffix(target, ":") {
			return BadRequest.New("choose a port or a Bluetooth device").With(fault.StringParam("reason", "type, port or address missing"))
		}
		// Only a port that reports itself as a Flipper right now is opened;
		// OpenSerial checks again when the job runs.
		if f.Type == "usb" {
			port, err := flipper.FlipperPort(f.Port)
			if err != nil {
				return NotFlipper.New("open only a port the list marks as a Flipper").
					With(fault.StringParam("reason", err.Error()))
			}
			target = "usb:" + port
		}
		// A Bluetooth device is opened only when the last search marked it as a
		// Flipper or it is the Flipper connected before; OpenBLE checks the
		// serial service again.
		if f.Type == "ble" {
			addr, ok := s.scannedFlipper(f.Address)
			if !ok && !s.knownBLE(addr) {
				return NotFlipper.New("connect only a Flipper the Bluetooth search found").
					With(fault.StringParam("reason", "search for Bluetooth devices first and choose one marked as a Flipper"))
			}
			target = "ble:" + addr
		}
		if j := s.startJob("connect", func(context.Context) (string, error) {
			if err := s.connect(target); err != nil {
				return "", err
			}
			return "connected", nil
		}); j != nil {
			return j
		}
		return state(w)
	})

	handle("POST /ble/pair", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		f, bad := readBody(r)
		if bad != nil {
			return bad
		}
		if f.Address == "" {
			return BadRequest.New("choose a Bluetooth device").With(fault.StringParam("reason", "address missing"))
		}
		if !flipper.CanPair {
			return DeviceFailed.New("pairing is done by the operating system here").With(fault.StringParam("reason", "pair the Flipper in the system's Bluetooth settings"))
		}
		addr, ok := s.scannedFlipper(f.Address)
		if !ok {
			return NotFlipper.New("pair only a Flipper the Bluetooth search found").
				With(fault.StringParam("reason", "search for Bluetooth devices first and choose one marked as a Flipper"))
		}
		if j := s.startJob("pair", func(ctx context.Context) (string, error) {
			s.mu.Lock()
			old := s.dev
			s.dev = nil
			s.status = "pairing"
			s.mu.Unlock()
			if old != nil {
				old.Close()
			}
			pctx, cancel := context.WithTimeout(ctx, pairTimeout)
			defer cancel()
			err := flipper.PairBLE(pctx, addr, s.askPIN)
			if err != nil {
				s.mu.Lock()
				s.status = "not connected"
				s.mu.Unlock()
				return "", err
			}
			if err := s.connect("ble:" + addr); err != nil {
				return "", fmt.Errorf("paired, but connecting failed: %w", err)
			}
			return "paired and connected", nil
		}); j != nil {
			return j
		}
		return state(w)
	})

	handle("POST /ble/pin", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		f, bad := readBody(r)
		if bad != nil {
			return bad
		}
		pin, err := strconv.ParseUint(strings.TrimSpace(f.PIN), 10, 32)
		if err != nil || pin > 999999 {
			return BadRequest.New("the PIN has six digits").With(fault.StringParam("reason", "pin is not a number of up to six digits"))
		}
		s.mu.Lock()
		ch, want := s.pinCh, s.pinWant
		s.mu.Unlock()
		if !want || ch == nil {
			return BadRequest.New("no pairing waits for a PIN").With(fault.StringParam("reason", "start pairing first"))
		}
		select {
		case ch <- uint32(pin):
		default:
		}
		return state(w)
	})

	handle("POST /disconnect", actionOperate, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		s.mu.Lock()
		dev := s.dev
		s.dev = nil
		s.target = ""
		s.status = "not connected"
		if s.jobStop != nil {
			s.jobStop()
		}
		s.mu.Unlock()
		if dev != nil {
			dev.Close()
		}
		return state(w)
	})

	handle("POST /read", actionOperate, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		dev, f := s.needDevice()
		if f != nil {
			return f
		}
		if j := s.startJob("read", func(ctx context.Context) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, tagTimeout)
			defer cancel()
			t, err := dev.ReadTag(ctx)
			if err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return "", errors.New("no tag was held to the Flipper in time")
				}
				return "", err
			}
			s.mu.Lock()
			s.tag = t
			s.mu.Unlock()
			return "read", nil
		}); j != nil {
			return j
		}
		return state(w)
	})

	handle("POST /write", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		dev, f := s.needDevice()
		if f != nil {
			return f
		}
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		cur := s.currentTag()
		img, enc := encodeTag(cur, body)
		var uid []byte
		if body.SameTagOnly && cur != nil && (cur.Source == "tag" || cur.Source == "spool") {
			uid = cur.UID
		}
		bc, bs := geometry(cur)
		if enc != nil {
			return enc
		}
		if j := s.startJob("write", func(ctx context.Context) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, tagTimeout)
			defer cancel()
			gotUID, written, msg, err := dev.WriteTag(ctx, img, uid)
			if err != nil {
				if ctx.Err() == context.DeadlineExceeded {
					return "", errors.New("no tag was held to the Flipper in time")
				}
				return "", err
			}
			s.mu.Lock()
			s.tag = &tagState{Source: "tag", Image: img, UID: gotUID, BlockCount: bc, BlockSize: bs}
			s.mu.Unlock()
			if msg == "" {
				msg = fmt.Sprintf("%d blocks written", written)
			}
			return msg, nil
		}); j != nil {
			return j
		}
		return state(w)
	})

	// The page cannot do what the Flipper asked (no data, busy): tell the Flipper.
	handle("POST /reject", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		f, bad := readBody(r)
		if bad != nil {
			return bad
		}
		s.mu.Lock()
		dev := s.dev
		s.mu.Unlock()
		if dev != nil {
			dev.Reject(f.Text)
		}
		return state(w)
	})

	handle("POST /cancel", actionOperate, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		s.mu.Lock()
		stop := s.jobStop
		dev := s.dev
		s.mu.Unlock()
		if dev != nil {
			dev.Cancel()
		}
		if stop != nil {
			stop()
		}
		return state(w)
	})

	// With a UID the empty data stands for that tag, as when a spool's saved tag
	// is loaded: a same_tag_only write then goes to it and no other.
	handle("POST /new", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		t := &tagState{Source: "new", BlockCount: 80, BlockSize: 4}
		if body.UID != "" {
			uid, err := hex.DecodeString(body.UID)
			if err != nil || len(uid) > 16 {
				return BadRequest.New("uid is not a tag's UID").
					With(fault.StringParam("reason", "up to 16 bytes as hex digits"))
			}
			t.Source, t.UID = "spool", uid
		}
		s.mu.Lock()
		s.tag = t
		s.mu.Unlock()
		return state(w)
	})

	handle("POST /import", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		if len(body.Data) > maxImportData {
			return BadRequest.New("the file is too large for a tag").
				With(fault.StringParam("reason", fmt.Sprintf("files up to %d KiB are read", maxImportData*3/4>>10)))
		}
		raw, err := base64.StdEncoding.DecodeString(body.Data)
		if err != nil {
			return BadRequest.New("data is not base64").With(fault.StringParam("reason", err.Error()))
		}
		t := &tagState{Source: "file"}
		if strings.HasSuffix(strings.ToLower(body.Name), ".nfc") {
			d, err := opt.ParseFlipperNFC(string(raw))
			if err != nil {
				return BadRequest.New("not a Flipper NFC file").With(fault.StringParam("reason", err.Error()))
			}
			t.Image, t.UID, t.BlockCount, t.BlockSize = d.Memory, d.UID, d.BlockCount, d.BlockSize
		} else {
			t.Image, t.BlockCount, t.BlockSize = raw, max(1, len(raw)/4), 4
		}
		if f := checkImport(t); f != nil {
			return f
		}
		s.mu.Lock()
		s.tag = t
		s.mu.Unlock()
		return state(w)
	})

	handle("POST /encode", actionView, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		img, enc := encodeTag(s.currentTag(), body)
		if enc != nil {
			return enc
		}
		d := opt.Decode(img)
		answer(w, http.StatusOK, map[string]any{
			"image":   base64.StdEncoding.EncodeToString(img),
			"decoded": d,
		})
		return nil
	})

	handle("POST /uuids", actionView, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		s.mu.Lock()
		var uid []byte
		if s.tag != nil {
			uid = s.tag.UID
		}
		s.mu.Unlock()
		answer(w, http.StatusOK, map[string]any{"uuids": opt.DeriveUUIDs(body.Main, uid)})
		return nil
	})

	handle("GET /links", actionView, func(w http.ResponseWriter, _ *http.Request) *fault.Fault {
		s.mu.Lock()
		defer s.mu.Unlock()
		answer(w, http.StatusOK, map[string]any{"links": s.links.Links})
		return nil
	})

	handle("PUT /links/{key}", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		body, bad := readBody(r)
		if bad != nil {
			return bad
		}
		key := strings.ToLower(r.PathValue("key"))
		if key == "" || body.SpoolID <= 0 {
			return BadRequest.New("key and spool_id are needed").With(fault.StringParam("reason", "missing key or spool_id"))
		}
		if !validLinkKey(key) {
			return BadRequest.New("the key is not a tag's instance UUID or UID").
				With(fault.StringParam("reason", "key is neither a UUID nor uid-<hex>"))
		}
		if body.Tag != nil {
			if data, err := json.Marshal(body.Tag); err != nil || len(data) > maxSavedTag {
				return BadRequest.New("the tag data is too large").
					With(fault.StringParam("reason", fmt.Sprintf("at most %d bytes of tag fields", maxSavedTag)))
			}
			if v, ok := body.Tag.Main["primary_color"]; ok {
				if c, isText := v.(string); !isText || !hexColor.MatchString(c) {
					return BadRequest.New("the colour is not valid").
						With(fault.StringParam("reason", "primary_color must be #rrggbb or #rrggbbaa"))
				}
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		old, ok := s.links.Links[key]
		if !ok && len(s.links.Links) >= maxLinks {
			return BadRequest.New("too many tags are linked").
				With(fault.StringParam("reason", fmt.Sprintf("at most %d links; remove some first", maxLinks)))
		}
		l := link{SpoolID: body.SpoolID, Updated: time.Now().UTC(), Tag: body.Tag}
		if old.SpoolID == l.SpoolID && old.Tag != nil {
			if l.Tag == nil {
				l.Tag = old.Tag
			} else if l.Tag.UID == "" {
				l.Tag.UID = old.Tag.UID
			}
		}
		s.links.Links[key] = l
		if err := s.saveLinksLocked(); err != nil {
			return DeviceFailed.New("cannot save the link").With(fault.StringParam("reason", err.Error()))
		}
		answer(w, http.StatusOK, l)
		return nil
	})

	handle("DELETE /links/{key}", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.links.Links, strings.ToLower(r.PathValue("key")))
		_ = s.saveLinksLocked()
		answer(w, http.StatusOK, map[string]any{})
		return nil
	})

	// The bridge: a Flipper on another computer works through these routes
	// (bridge.go). The PC app calls them; the page does not.
	// Says whether the caller and the key are accepted; it changes nothing.
	handle("POST /bridge/check", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		if _, bad := s.readBridge(w, r); bad != nil {
			return bad
		}
		answer(w, http.StatusOK, map[string]any{})
		return nil
	})

	handle("POST /bridge/attach", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		d, err := s.attachBridge(b.Name, b.AppVersion)
		if err != nil {
			return DeviceFailed.New("the bridge could not be attached").With(fault.StringParam("reason", err.Error()))
		}
		answer(w, http.StatusOK, map[string]any{"session": d.session, "poll_seconds": int(bridgePoll / time.Second)})
		return nil
	})

	handle("POST /bridge/next", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		d, f := s.needBridge(b.Session)
		if f != nil {
			return f
		}
		cmd, ok, gone := d.next(r.Context())
		if gone {
			return BridgeGone.New("the bridge session ended")
		}
		if !ok {
			answer(w, http.StatusOK, map[string]any{"command": nil})
			return nil
		}
		answer(w, http.StatusOK, map[string]any{"command": cmd})
		return nil
	})

	handle("POST /bridge/result", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		d, f := s.needBridge(b.Session)
		if f != nil {
			return f
		}
		b.Error = cleanText(b.Error, maxBridgeText)
		d.deliver(b.bridgeResult)
		answer(w, http.StatusOK, map[string]any{})
		return nil
	})

	handle("POST /bridge/event", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		d, f := s.needBridge(b.Session)
		if f != nil {
			return f
		}
		d.touch()
		if b.Status != "" {
			d.status(cleanText(b.Status, maxBridgeText))
		}
		if b.Request == "read" || b.Request == "write" {
			d.request(b.Request)
		}
		answer(w, http.StatusOK, map[string]any{})
		return nil
	})

	handle("POST /bridge/detach", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		d, f := s.needBridge(b.Session)
		if f != nil {
			return f
		}
		d.Close()
		d.gone()
		answer(w, http.StatusOK, map[string]any{})
		return nil
	})

	// The PC sends a tag it holds into the editor, and takes the editor's tag.
	handle("POST /bridge/tag", actionOperate, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		b, bad := s.readBridge(w, r)
		if bad != nil {
			return bad
		}
		t, f := bridgeTag(b)
		if f != nil {
			return f
		}
		s.mu.Lock()
		s.tag = t
		s.pushSeq++
		s.mu.Unlock()
		return state(w)
	})

	handle("POST /bridge/pull", actionView, func(w http.ResponseWriter, r *http.Request) *fault.Fault {
		if _, bad := s.readBridge(w, r); bad != nil {
			return bad
		}
		t := s.currentTag()
		if t == nil || t.Image == nil {
			return BadRequest.New("the editor holds no tag data").With(fault.StringParam("reason", "read or import a tag first"))
		}
		answer(w, http.StatusOK, map[string]any{
			"data":        base64.StdEncoding.EncodeToString(t.Image),
			"uid":         hex.EncodeToString(t.UID),
			"block_count": t.BlockCount,
			"block_size":  t.BlockSize,
		})
		return nil
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		refuse(w, r, RouteNotFound.New("this module serves no route at "+r.URL.Path).
			With(fault.StringParam("path", r.URL.Path)))
	})
	return mux
}
