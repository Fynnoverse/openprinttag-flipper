package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// The bridge lets a Flipper that is attached to another computer work with this
// module. The PC app (openprinttag-pc) opens the connection to Connect, never the
// other way round, so the PC may sit behind any router. It attaches, and from then
// on it asks for work with a long poll:
//
//	POST /bridge/attach   the PC announces its Flipper; the module answers a session
//	POST /bridge/next     long poll: the next command (read, write, cancel, reject)
//	POST /bridge/result   the answer to a read or a write
//	POST /bridge/event    what the Flipper said on its own (status text, a pick on it)
//	POST /bridge/detach   the PC lets go
//
// The attached Flipper is the module's device like a USB or Bluetooth one, so
// the page reads and writes the same way. Everything the PC sends is checked
// as strictly as what a local Flipper sends.
const (
	bridgePoll       = 8 * time.Second  // the host restarts a module whose requests hang
	bridgeSilence    = 30 * time.Second // no call for this long and the PC is gone
	bridgeQueue      = 8
	maxBridgeBody    = maxImportData + 4<<10
	maxBridgeName    = 64
	maxBridgeText    = 200
	bridgeNamePrefix = "bridge:"
)

// bridgeCommand is what the module asks the PC's Flipper to do.
type bridgeCommand struct {
	ID    int    `json:"id"`
	Op    string `json:"op"` // read, write, cancel, reject
	Image string `json:"image,omitempty"`
	UID   string `json:"uid,omitempty"`
	Text  string `json:"text,omitempty"`
}

// bridgeResult is the PC's answer to a read or a write.
type bridgeResult struct {
	ID         int    `json:"id"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	Memory     string `json:"memory,omitempty"`
	UID        string `json:"uid,omitempty"`
	BlockCount int    `json:"block_count,omitempty"`
	BlockSize  int    `json:"block_size,omitempty"`
	Written    int    `json:"written,omitempty"`
	Message    string `json:"message,omitempty"`
}

// remoteDevice is a Flipper attached through the bridge.
type remoteDevice struct {
	session string
	name    string
	version int

	status  func(string)
	request func(kind string)
	gone    func()

	mu       sync.Mutex
	nextID   int
	pending  map[int]chan bridgeResult
	lastSeen time.Time

	cmds   chan bridgeCommand
	closed chan struct{}
	once   sync.Once
}

func newRemoteDevice(name string, version int, status func(string), request func(string), gone func()) (*remoteDevice, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	d := &remoteDevice{
		session:  hex.EncodeToString(raw),
		name:     name,
		version:  version,
		status:   status,
		request:  request,
		gone:     gone,
		pending:  map[int]chan bridgeResult{},
		lastSeen: time.Now(),
		cmds:     make(chan bridgeCommand, bridgeQueue),
		closed:   make(chan struct{}),
	}
	go d.watch()
	return d, nil
}

// cleanText keeps what a person may read: printable, one line, at most n runes.
func cleanText(s string, n int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		if count++; count > n {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func (d *remoteDevice) Name() string    { return d.name }
func (d *remoteDevice) AppVersion() int { return d.version }

func (d *remoteDevice) touch() {
	d.mu.Lock()
	d.lastSeen = time.Now()
	d.mu.Unlock()
}

// watch drops the device when the PC stops calling.
func (d *remoteDevice) watch() {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-d.closed:
			return
		case <-tick.C:
			d.mu.Lock()
			silent := time.Since(d.lastSeen) > bridgeSilence
			d.mu.Unlock()
			if silent {
				d.Close()
				d.gone()
				return
			}
		}
	}
}

// do sends cmd and waits for the PC's answer.
func (d *remoteDevice) do(ctx context.Context, cmd bridgeCommand) (bridgeResult, error) {
	ch := make(chan bridgeResult, 1)
	d.mu.Lock()
	d.nextID++
	cmd.ID = d.nextID
	d.pending[cmd.ID] = ch
	d.mu.Unlock()
	forget := func() {
		d.mu.Lock()
		delete(d.pending, cmd.ID)
		d.mu.Unlock()
	}
	select {
	case d.cmds <- cmd:
	case <-ctx.Done():
		forget()
		return bridgeResult{}, ctx.Err()
	case <-d.closed:
		forget()
		return bridgeResult{}, errors.New("the computer with the Flipper left the bridge")
	}
	select {
	case r := <-ch:
		if !r.OK {
			if r.Error == "" {
				r.Error = "the Flipper did not do it"
			}
			return r, errors.New(r.Error)
		}
		return r, nil
	case <-ctx.Done():
		forget()
		d.send(bridgeCommand{Op: "cancel"})
		return bridgeResult{}, ctx.Err()
	case <-d.closed:
		forget()
		return bridgeResult{}, errors.New("the computer with the Flipper left the bridge")
	}
}

// send queues a command nobody waits for; a full queue drops it.
func (d *remoteDevice) send(cmd bridgeCommand) {
	d.mu.Lock()
	d.nextID++
	cmd.ID = d.nextID
	d.mu.Unlock()
	select {
	case d.cmds <- cmd:
	default:
	}
}

// next waits up to bridgePoll for a command; ok is false when there is none.
func (d *remoteDevice) next(ctx context.Context) (cmd bridgeCommand, ok bool, gone bool) {
	d.touch()
	timer := time.NewTimer(bridgePoll)
	defer timer.Stop()
	select {
	case cmd = <-d.cmds:
		return cmd, true, false
	case <-timer.C:
		return cmd, false, false
	case <-ctx.Done():
		return cmd, false, false
	case <-d.closed:
		return cmd, false, true
	}
}

// deliver hands the PC's answer to the job that waits for it.
func (d *remoteDevice) deliver(r bridgeResult) {
	d.touch()
	d.mu.Lock()
	ch := d.pending[r.ID]
	delete(d.pending, r.ID)
	d.mu.Unlock()
	if ch != nil {
		ch <- r
	}
}

func (d *remoteDevice) ReadTag(ctx context.Context) (*tagState, error) {
	r, err := d.do(ctx, bridgeCommand{Op: "read"})
	if err != nil {
		return nil, err
	}
	t, err := tagFromBridge(r)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// tagFromBridge builds the tag a PC sent and checks it like one from a local Flipper.
func tagFromBridge(r bridgeResult) (*tagState, error) {
	if len(r.Memory) > maxImportData {
		return nil, errors.New("The Flipper sent a tag that is larger than a tag can be, or with a layout that does not fit its size.")
	}
	img, err := base64.StdEncoding.DecodeString(r.Memory)
	if err != nil {
		return nil, errors.New("the tag the PC sent is not base64")
	}
	uid, err := hex.DecodeString(strings.ReplaceAll(r.UID, " ", ""))
	if err != nil {
		return nil, errors.New("the tag's UID the PC sent is not hex")
	}
	bc, bs := r.BlockCount, r.BlockSize
	if bc == 0 {
		bc, bs = 80, 4
	}
	st := &tagState{Source: "tag", Image: img, UID: uid, BlockCount: bc, BlockSize: bs}
	if checkImport(st) != nil {
		return nil, errors.New("The Flipper sent a tag that is larger than a tag can be, or with a layout that does not fit its size.")
	}
	return st, nil
}

func (d *remoteDevice) WriteTag(ctx context.Context, image, uid []byte) ([]byte, int, string, error) {
	r, err := d.do(ctx, bridgeCommand{
		Op:    "write",
		Image: base64.StdEncoding.EncodeToString(image),
		UID:   hex.EncodeToString(uid),
	})
	if err != nil {
		return nil, 0, "", err
	}
	got, err := hex.DecodeString(strings.ReplaceAll(r.UID, " ", ""))
	if err != nil || len(got) > 16 {
		return nil, 0, "", errors.New("the tag's UID the PC sent is not valid")
	}
	return got, r.Written, cleanText(r.Message, maxBridgeText), nil
}

func (d *remoteDevice) Cancel() { d.send(bridgeCommand{Op: "cancel"}) }
func (d *remoteDevice) Reject(text string) {
	d.send(bridgeCommand{Op: "reject", Text: cleanText(text, 60)})
}

func (d *remoteDevice) Close() {
	d.once.Do(func() { close(d.closed) })
}

// ---------------------------------------------------------------- server --

// attachBridge makes the PC's Flipper the module's device, in place of any other.
func (s *server) attachBridge(name string, version int) (*remoteDevice, error) {
	var mine *remoteDevice
	dev, err := newRemoteDevice(cleanText(name, maxBridgeName), version, func(text string) {
		s.mu.Lock()
		s.status = text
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
		if mine != nil && s.dev == device(mine) {
			s.dev = nil
			s.status = "disconnected"
		}
	})
	if err != nil {
		return nil, err
	}
	mine = dev
	dev.name = bridgeNamePrefix + dev.name

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		dev.Close()
		return nil, errors.New("the module is stopping")
	}
	prev := s.dev
	s.dev = dev
	s.target = ""
	s.status = "connected"
	s.mu.Unlock()
	if prev != nil {
		prev.Close()
	}
	return dev, nil
}

// bridgeDevice is the attached device when session names it.
func (s *server) bridgeDevice(session string) (*remoteDevice, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.dev.(*remoteDevice)
	if !ok || session == "" || subtle.ConstantTimeCompare([]byte(session), []byte(d.session)) != 1 {
		return nil, false
	}
	return d, true
}

// bridgeBody is every field a bridge call may carry; uid and the layout come
// from the embedded result.
type bridgeBody struct {
	Key        string `json:"key"` // the bridge key
	Session    string `json:"session"`
	Name       string `json:"name"`
	AppVersion int    `json:"app_version"`
	Status     string `json:"status"`
	Request    string `json:"request"` // read or write, picked on the Flipper
	Data       string `json:"data"`
	Source     string `json:"source"` // of a pushed tag: "tag" for one read or written on the PC
	bridgeResult
}

// keyPause is how long a wrong key waits for its answer.
//
//nolint:gochecknoglobals // a test shortens it.
var keyPause = 500 * time.Millisecond

// minBridgeKey is the shortest bridge key the module accepts.
const minBridgeKey = 16

// readBridge reads the body of a bridge call and checks the bridge key it
// carries. The key is a second secret besides the caller's API token: with none
// configured the bridge is off, and a wrong key costs the caller a pause.
func (s *server) readBridge(w http.ResponseWriter, r *http.Request) (bridgeBody, *fault.Fault) {
	var b bridgeBody
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBridgeBody))
	if err := dec.Decode(&b); err != nil {
		return b, BadRequest.New("the body is not valid JSON").With(fault.StringParam("reason", err.Error()))
	}
	s.mu.Lock()
	want := s.settings.BridgeKey
	s.mu.Unlock()
	if len(want) < minBridgeKey {
		return b, BridgeKeyRefused.New("the bridge is switched off on this server").
			With(fault.StringParam("reason", "set bridge_key in the module's options"))
	}
	a, c := sha256.Sum256([]byte(b.Key)), sha256.Sum256([]byte(want))
	if subtle.ConstantTimeCompare(a[:], c[:]) != 1 {
		time.Sleep(keyPause)
		return b, BridgeKeyRefused.New("the bridge key is wrong").With(fault.StringParam("reason", "wrong bridge key"))
	}
	return b, nil
}

// needBridge is the attached device the call's session names.
func (s *server) needBridge(session string) (*remoteDevice, *fault.Fault) {
	d, ok := s.bridgeDevice(session)
	if !ok {
		return nil, BridgeGone.New("the bridge session ended")
	}
	return d, nil
}

// bridgeTag is the tag the PC pushed, checked like an import.
func bridgeTag(b bridgeBody) (*tagState, *fault.Fault) {
	if len(b.Data) > maxImportData {
		return nil, BadRequest.New("the tag is too large").
			With(fault.StringParam("reason", fmt.Sprintf("tags up to %d KiB are taken", maxImportData*3/4>>10)))
	}
	img, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil {
		return nil, BadRequest.New("data is not base64").With(fault.StringParam("reason", err.Error()))
	}
	uid, err := hex.DecodeString(strings.ReplaceAll(b.UID, " ", ""))
	if err != nil {
		return nil, BadRequest.New("uid is not hex").With(fault.StringParam("reason", err.Error()))
	}
	bc, bs := b.BlockCount, b.BlockSize
	if bc == 0 {
		bc, bs = max(1, len(img)/4), 4
	}
	t := &tagState{Source: "file", Image: img, UID: uid, BlockCount: bc, BlockSize: bs}
	// A tag the PC really holds counts like one read here; an older PC app sends
	// no source.
	if b.Source == "tag" && len(uid) > 0 {
		t.Source = "tag"
	}
	if f := checkImport(t); f != nil {
		return nil, f
	}
	return t, nil
}
