package flipper

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestVarintRoundTrip(t *testing.T) {
	for _, v := range []uint64{0, 1, 127, 128, 300, 16383, 16384, 1<<32 - 1, 1<<63 + 5} {
		b := appendVarint(nil, v)
		got, pos, err := readVarint(b, 0)
		if err != nil || got != v || pos != len(b) {
			t.Fatalf("v=%d: got %d pos %d err %v", v, got, pos, err)
		}
	}
	if !bytes.Equal(appendVarint(nil, 300), []byte{0xAC, 0x02}) {
		t.Fatal("300 encoding")
	}
	if _, _, err := readVarint([]byte{0x80}, 0); !errors.Is(err, errTruncated) {
		t.Fatalf("truncated: %v", err)
	}
	if _, _, err := readVarint(bytes.Repeat([]byte{0xFF}, 11), 0); !errors.Is(err, errVarintLong) {
		t.Fatalf("too long: %v", err)
	}
}

// Port of test_codec.py::test_protobuf_framing.
func TestProtobufFraming(t *testing.T) {
	msg := mainMessage(7, fAppDataExchange, pbBytes(nil, 1, []byte{0x01}))
	n, pos, err := readVarint(msg, 0)
	if err != nil || int(n) != len(msg)-pos {
		t.Fatalf("length prefix %d/%d %v", n, len(msg)-pos, err)
	}
	f := mustParse(t, msg[pos:])
	if f.uint(fCommandID) != 7 {
		t.Fatal("command id")
	}
	if !bytes.Equal(mustParse(t, f.bytes(fAppDataExchange)).bytes(1), []byte{0x01}) {
		t.Fatal("payload")
	}
	// known bytes: len=7, field1 varint 7, field 65 (key 0x8a 0x04) len 3 {0a 01 01}
	want := []byte{0x08, 0x08, 0x07, 0x8a, 0x04, 0x03, 0x0a, 0x01, 0x01}
	if !bytes.Equal(msg, want) {
		t.Fatalf("encoding %x want %x", msg, want)
	}
}

func TestPbParseWireTypes(t *testing.T) {
	b := pbVarint(nil, 2, 17)
	b = append(b, 0x0d, 1, 2, 3, 4)             // field 1 fixed32
	b = append(b, 0x19, 1, 2, 3, 4, 5, 6, 7, 8) // field 3 fixed64
	b = pbBytes(b, 4, []byte("hi"))
	f := mustParse(t, b)
	if f.uint(2) != 17 || len(f) != 4 || string(f.bytes(4)) != "hi" {
		t.Fatalf("%+v", f)
	}
	if _, err := pbParse([]byte{0x22, 0x05, 'a'}); err == nil {
		t.Fatal("expected length error")
	}
	if _, err := pbParse([]byte{0x0b}); err == nil {
		t.Fatal("expected wire type error")
	}
}

func TestFrameDecoderSplitAndMerged(t *testing.T) {
	var all []byte
	var want [][]byte
	for i := 0; i < 20; i++ {
		payload := bytes.Repeat([]byte{byte(i)}, i*17) // lengths up to 323: 2-byte prefixes
		m := pbBytes(nil, 1, payload)
		want = append(want, m)
		all = append(all, frame(m)...)
	}
	for _, step := range []int{1, 2, 3, 7, 64, len(all)} {
		var d frameDecoder
		var got [][]byte
		for i := 0; i < len(all); i += step {
			msgs, err := d.feed(all[i:min(i+step, len(all))])
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, msgs...)
		}
		if len(got) != len(want) {
			t.Fatalf("step %d: %d msgs", step, len(got))
		}
		for i := range got {
			if !bytes.Equal(got[i], want[i]) {
				t.Fatalf("step %d msg %d differs", step, i)
			}
		}
		if len(d.buf) != 0 {
			t.Fatalf("leftover %d", len(d.buf))
		}
	}
	var d frameDecoder
	if _, err := d.feed(appendVarint(nil, maxFrame+1)); err == nil {
		t.Fatal("expected oversize error")
	}
}

// rawTransport is a Transport driven by the test.
type rawTransport struct {
	*pipe
	mu      sync.Mutex
	written [][]byte
}

func newRaw() *rawTransport          { return &rawTransport{pipe: newPipe()} }
func (r *rawTransport) Name() string { return "raw" }
func (r *rawTransport) Close() error { r.shutdown(nil); return nil }
func (r *rawTransport) Write(p []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.written = append(r.written, append([]byte(nil), p...))
	return nil
}
func (r *rawTransport) lastID(t *testing.T) uint32 {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		n := len(r.written)
		var last []byte
		if n > 0 {
			last = r.written[n-1]
		}
		r.mu.Unlock()
		if last != nil {
			_, pos, _ := readVarint(last, 0)
			return uint32(mustParse(t, last[pos:]).uint(fCommandID))
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("nothing written")
	return 0
}

// Port of test_codec.py::test_rpc_dispatch_exchange_and_response.
func TestRPCDispatchExchangeAndResponse(t *testing.T) {
	tr := newRaw()
	r := NewRPC(tr)
	defer r.Close()
	errc := make(chan error, 1)
	go func() { errc <- r.DataExchange(context.Background(), []byte{0x01}) }()
	id := tr.lastID(t)
	resp := pbBytes(pbVarint(nil, fCommandID, uint64(id)), fEmpty, nil)
	tr.deliver(frame(resp))
	if err := <-errc; err != nil {
		t.Fatal(err)
	}
	ex := pbBytes(nil, fAppDataExchange, pbBytes(nil, 1, []byte{0x84, 0x01}))
	pre := appendVarint(nil, uint64(len(ex)))
	tr.deliver(pre[:1]) // split delivery
	tr.deliver(append(pre[1:], ex...))
	select {
	case got := <-r.Exchange():
		if !bytes.Equal(got, []byte{0x84, 0x01}) {
			t.Fatalf("got %x", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no exchange message")
	}
}

func TestRPCRequestMatchingAndHasNext(t *testing.T) {
	tr := newRaw()
	r := NewRPC(tr)
	defer r.Close()

	type res struct {
		m   *Message
		err error
	}
	c1, c2 := make(chan res, 1), make(chan res, 1)
	go func() { m, err := r.Request(context.Background(), fPingRequest, nil); c1 <- res{m, err} }()
	id1 := tr.lastID(t)
	go func() { m, err := r.Request(context.Background(), fAppLockStatusRequest, nil); c2 <- res{m, err} }()
	var id2 uint32
	for id2 = tr.lastID(t); id2 == id1; id2 = tr.lastID(t) {
		time.Sleep(time.Millisecond)
	}
	if id1 == id2 || id1 == 0 || id2 == 0 {
		t.Fatalf("ids %d %d", id1, id2)
	}
	// answer the second request first, as a two-part answer, merged into one chunk,
	// with an unrelated id and an app state in between
	p1 := pbBytes(pbVarint(pbVarint(nil, fCommandID, uint64(id2)), fHasNext, 1), fAppLockStatusResponse, pbVarint(nil, 1, 0))
	other := pbBytes(pbVarint(nil, fCommandID, 999), fEmpty, nil)
	st := pbBytes(nil, fAppStateResponse, pbVarint(nil, 1, AppStarted))
	p2 := pbBytes(pbVarint(nil, fCommandID, uint64(id2)), fAppLockStatusResponse, pbVarint(nil, 1, 1))
	tr.deliver(append(append(append(frame(p1), frame(other)...), frame(st)...), frame(p2)...))
	got := <-c2
	if got.err != nil || len(got.m.Parts) != 1 || got.m.HasNext || !got.m.Parts[0].HasNext {
		t.Fatalf("multi-part: %+v %v", got.m, got.err)
	}
	if mustParse(t, got.m.Content(fAppLockStatusResponse)).uint(1) != 1 {
		t.Fatal("final part content")
	}
	select {
	case <-c1:
		t.Fatal("first request answered by foreign id")
	default:
	}
	select {
	case s := <-r.AppStates():
		if s != AppStarted {
			t.Fatal("app state")
		}
	case <-time.After(time.Second):
		t.Fatal("no app state")
	}
	// error status for the first one
	tr.deliver(frame(pbBytes(pbVarint(pbVarint(nil, fCommandID, uint64(id1)), fCommandStatus, StatusErrorAppSystemLocked), fEmpty, nil)))
	g1 := <-c1
	if st, ok := statusOf(g1.err); !ok || st != StatusErrorAppSystemLocked {
		t.Fatalf("err %v", g1.err)
	}
	if !strings.Contains(g1.err.Error(), "ERROR_APP_SYSTEM_LOCKED") {
		t.Fatal(g1.err)
	}
}

func TestRPCTimeoutAndDisconnect(t *testing.T) {
	tr := newRaw()
	r := NewRPC(tr)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := r.Ping(ctx); !errors.Is(err, ErrTimeout) {
		t.Fatalf("timeout: %v", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- r.Ping(context.Background()) }()
	tr.lastID(t)
	time.Sleep(10 * time.Millisecond)
	tr.shutdown(errors.New("unplugged"))
	if err := <-errc; !errors.Is(err, ErrDisconnected) {
		t.Fatalf("disconnect: %v", err)
	}
	<-r.Done()
	if !errors.Is(r.Err(), ErrDisconnected) {
		t.Fatal(r.Err())
	}
	if err := r.Ping(context.Background()); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("after disconnect: %v", err)
	}
}

func startedDevice(t *testing.T, f *fakeFlipper) (*Device, *[]string) {
	t.Helper()
	var mu sync.Mutex
	statuses := &[]string{}
	d := NewDevice(NewRPC(f), func(s string) { mu.Lock(); *statuses = append(*statuses, s); mu.Unlock() })
	t.Cleanup(func() { d.RPC().Close() })
	v, err := d.StartApp(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if v != 1 {
		t.Fatalf("version %d", v)
	}
	return d, statuses
}

func TestDeviceReadWrite(t *testing.T) {
	f := newFake(t)
	d, statuses := startedDevice(t, f)
	tag, err := d.ReadTag(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(tag.UID, f.tagUID) || tag.BlockCount != 8 || tag.BlockSize != 4 || !bytes.Equal(tag.Memory, f.tagMem) {
		t.Fatalf("%+v", tag)
	}
	if len(*statuses) == 0 || (*statuses)[0] != "Place the tag on the Flipper" {
		t.Fatalf("statuses %q", *statuses)
	}

	img := bytes.Repeat([]byte{0xAB}, 40)
	wr, err := d.WriteTag(context.Background(), img, f.tagUID)
	if err != nil {
		t.Fatal(err)
	}
	if wr.Written != 10 || wr.Message != "Written and verified" || !bytes.Equal(wr.UID, f.tagUID) {
		t.Fatalf("%+v", wr)
	}
	last := f.sent[len(f.sent)-1]
	if last[0] != cmdWrite || last[1] != 1 || !bytes.Equal(last[2:10], f.tagUID) || !bytes.Equal(last[10:], img) {
		t.Fatalf("write payload %x", last)
	}
	// any tag: flags 0, zero UID
	if _, err := d.WriteTag(context.Background(), img, nil); err != nil {
		t.Fatal(err)
	}
	last = f.sent[len(f.sent)-1]
	if last[1] != 0 || !bytes.Equal(last[2:10], make([]byte, 8)) {
		t.Fatalf("any-tag payload %x", last[:10])
	}
	// wrong UID -> app error text
	_, err = d.WriteTag(context.Background(), img, []byte{1, 2, 3, 4, 5, 6, 7, 8})
	var ae *AppError
	if !errors.As(err, &ae) || ae.Message != "Wrong tag (UID differs)" {
		t.Fatalf("wrong uid: %v", err)
	}
	if err := d.StopApp(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := d.StopApp(context.Background()); err != nil { // not running anymore: ignored
		t.Fatal(err)
	}
}

func TestDeviceReadTimeoutCancels(t *testing.T) {
	f := newFake(t)
	d, _ := startedDevice(t, f)
	f.mu.Lock()
	f.noTag = true
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := d.ReadTag(ctx)
	if !errors.Is(err, ErrNoTag) {
		t.Fatalf("got %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancelled != 1 || f.sent[len(f.sent)-1][0] != cmdCancel {
		t.Fatalf("cancel not sent: %d", f.cancelled)
	}
	if d.Busy() {
		t.Fatal("still busy")
	}
}

func TestDeviceBusy(t *testing.T) {
	f := newFake(t)
	f.noTag = true
	d, _ := startedDevice(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := d.ReadTag(ctx); done <- err }()
	for !d.Busy() {
		time.Sleep(time.Millisecond)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel2()
	if _, err := d.WriteTag(ctx2, []byte{1}, nil); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy: %v", err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read: %v", err)
	}
}

func TestDeviceStartErrors(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeFlipper)
		want  error
	}{
		{"app running", func(f *fakeFlipper) { f.startStatus = StatusErrorAppSystemLocked }, ErrAppRunning},
		{"not found", func(f *fakeFlipper) { f.startStatus = StatusErrorInvalidParams }, ErrAppNotFound},
		{"locked", func(f *fakeFlipper) { f.startStatus = StatusError; f.desktopLock = true }, ErrFlipperLocked},
		{"no pc mode", func(f *fakeFlipper) { f.noAppState = true }, ErrAppNotPCMode},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(t)
			c.setup(f)
			d := NewDevice(NewRPC(f), nil)
			defer d.RPC().Close()
			_, err := d.StartApp(context.Background(), "")
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v want %v", err, c.want)
			}
		})
	}
}

func TestDeviceDisconnectDuringRead(t *testing.T) {
	f := newFake(t)
	f.noTag = true
	d, _ := startedDevice(t, f)
	done := make(chan error, 1)
	go func() { _, err := d.ReadTag(context.Background()); done <- err }()
	for !d.Busy() {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	f.shutdown(errors.New("usb gone"))
	select {
	case err := <-done:
		if !errors.Is(err, ErrDisconnected) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("read did not fail on disconnect")
	}
}

func TestIsAuthError(t *testing.T) {
	for _, s := range []string{
		"org.bluez.Error.NotPermitted: Read not permitted",
		"org.bluez.Error.Failed: Operation failed with ATT error: 0x05",
		"bluetooth: read failed: operation failed with code 3",
		"org.bluez.Error.AuthenticationFailed",
	} {
		if !isAuthError(errors.New(s)) {
			t.Errorf("not detected: %s", s)
		}
	}
	if isAuthError(errors.New("org.bluez.Error.InProgress")) {
		t.Error("false positive")
	}
}
