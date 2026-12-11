package flipper

import (
	"bytes"
	"math/rand"
	"sync"
	"testing"
)

// fakeFlipper is a Transport that emulates the Flipper RPC server and the
// openprinttag.fap byte protocol. Responses are delivered in random chunks
// to exercise the framing.
type fakeFlipper struct {
	*pipe
	t   *testing.T
	mu  sync.Mutex
	dec frameDecoder
	rnd *rand.Rand

	// behaviour
	startStatus uint64 // CommandStatus for app start
	noAppState  bool   // do not send AppStateResponse
	desktopLock bool
	tagUID      []byte
	tagMem      []byte
	blockSize   int
	noTag       bool // READ/WRITE never finds a tag
	appRunning  bool
	sent        [][]byte // data exchange payloads received
	cancelled   int
	exited      int
	splitMerged bool // merge all responses of a request into one chunk
}

func newFake(t *testing.T) *fakeFlipper {
	mem := make([]byte, 32)
	for i := range mem {
		mem[i] = byte(i)
	}
	return &fakeFlipper{
		pipe:      newPipe(),
		t:         t,
		rnd:       rand.New(rand.NewSource(1)),
		tagUID:    []byte{0xE0, 0x04, 0x01, 0x08, 0x66, 0x2F, 0x6F, 0xBC},
		tagMem:    mem,
		blockSize: 4,
	}
}

func (f *fakeFlipper) Name() string { return "fake" }
func (f *fakeFlipper) Close() error { f.shutdown(nil); return nil }

func frame(fields []byte) []byte { return append(appendVarint(nil, uint64(len(fields))), fields...) }

func respEmpty(id uint32, status uint64) []byte {
	m := pbVarint(nil, fCommandID, uint64(id))
	if status != 0 {
		m = pbVarint(m, fCommandStatus, status)
	}
	return frame(pbBytes(m, fEmpty, nil))
}

func appState(state uint64) []byte {
	return frame(pbBytes(nil, fAppStateResponse, pbVarint(nil, 1, state)))
}

func exchange(data []byte) []byte {
	return frame(pbBytes(nil, fAppDataExchange, pbBytes(nil, 1, data)))
}

func (f *fakeFlipper) send(chunks ...[]byte) {
	all := bytes.Join(chunks, nil)
	if f.splitMerged {
		f.deliver(all)
		return
	}
	for len(all) > 0 {
		n := 1 + f.rnd.Intn(7)
		if n > len(all) {
			n = len(all)
		}
		f.deliver(all[:n])
		all = all[n:]
	}
}

func (f *fakeFlipper) Write(p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	msgs, err := f.dec.feed(p)
	if err != nil {
		f.t.Errorf("fake: bad frame: %v", err)
	}
	for _, m := range msgs {
		fs, err := pbParse(m)
		if err != nil {
			f.t.Errorf("fake: bad message: %v", err)
			continue
		}
		f.handle(fs)
	}
	return nil
}

func (f *fakeFlipper) handle(fs pbFields) {
	id := uint32(fs.uint(fCommandID))
	switch {
	case fs.has(fPingRequest):
		data := mustParse(f.t, fs.bytes(fPingRequest)).bytes(1)
		m := pbVarint(nil, fCommandID, uint64(id))
		f.send(frame(pbBytes(m, fPingResponse, pbBytes(nil, 1, data))))
	case fs.has(fDesktopIsLockedRequest):
		st := uint64(StatusError)
		if f.desktopLock {
			st = StatusOK
		}
		f.send(respEmpty(id, st))
	case fs.has(fAppStartRequest):
		in := mustParse(f.t, fs.bytes(fAppStartRequest))
		if string(in.bytes(2)) != "RPC" {
			f.t.Errorf("fake: app args %q", in.bytes(2))
		}
		if f.startStatus != 0 {
			f.send(respEmpty(id, f.startStatus))
			return
		}
		f.appRunning = true
		if f.noAppState {
			f.send(respEmpty(id, 0))
		} else {
			f.send(respEmpty(id, 0), appState(AppStarted))
		}
	case fs.has(fAppExitRequest):
		f.exited++
		if !f.appRunning {
			f.send(respEmpty(id, StatusErrorAppNotRunning))
			return
		}
		f.appRunning = false
		f.send(respEmpty(id, 0), appState(AppClosed))
	case fs.has(fAppDataExchange):
		data := mustParse(f.t, fs.bytes(fAppDataExchange)).bytes(1)
		f.sent = append(f.sent, append([]byte(nil), data...))
		ack := respEmpty(id, 0)
		if !f.appRunning {
			f.send(respEmpty(id, StatusErrorAppNotRunning))
			return
		}
		f.app(ack, data)
	default:
		f.send(respEmpty(id, StatusErrorNotImplemented))
	}
}

// app emulates the FAP: answers are sent after the RPC ack.
func (f *fakeFlipper) app(ack, data []byte) {
	if len(data) == 0 {
		f.send(ack)
		return
	}
	switch data[0] {
	case cmdPing:
		f.send(ack, exchange([]byte{rspPong, 1}))
	case cmdCancel:
		f.cancelled++
		f.send(ack, exchange(append([]byte{rspStatus}, "Cancelled"...)))
	case cmdRead:
		st := exchange(append([]byte{rspStatus}, "Place the tag on the Flipper"...))
		if f.noTag {
			f.send(ack, st)
			return
		}
		n := len(f.tagMem) / f.blockSize
		p := append([]byte{rspReadOK}, f.tagUID...)
		p = append(p, byte(n), byte(n>>8), byte(f.blockSize))
		p = append(p, f.tagMem...)
		f.send(ack, st, exchange(p))
	case cmdWrite:
		if len(data) < 10 {
			f.send(ack, exchange(append([]byte{rspError}, "bad write"...)))
			return
		}
		flags, uid, img := data[1], data[2:10], data[10:]
		st := exchange(append([]byte{rspStatus}, "Place the tag on the Flipper"...))
		if f.noTag {
			f.send(ack, st)
			return
		}
		if flags&1 != 0 && !bytes.Equal(uid, f.tagUID) {
			f.send(ack, st, exchange(append([]byte{rspError}, "Wrong tag (UID differs)"...)))
			return
		}
		f.tagMem = append([]byte(nil), img...)
		n := (len(img) + f.blockSize - 1) / f.blockSize
		p := append([]byte{rspWriteOK}, f.tagUID...)
		p = append(p, byte(n), byte(n>>8))
		p = append(p, "Written and verified"...)
		f.send(ack, st, exchange(p))
	default:
		f.send(ack, exchange(append([]byte{rspError}, "unknown command"...)))
	}
}

func mustParse(t *testing.T, b []byte) pbFields {
	fs, err := pbParse(b)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return fs
}
