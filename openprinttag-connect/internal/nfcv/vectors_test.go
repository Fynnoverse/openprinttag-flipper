package nfcv_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv"
	"github.com/fynnoverse/openprinttag-connect/internal/nfcv/nfcvtest"
)

func vectors(t *testing.T) *nfcvtest.Vectors {
	t.Helper()
	v, err := nfcvtest.LoadVectors(nfcvtest.VectorsPath)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("docs/multi-reader/test-vectors not found (module built without the repository)")
	}
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func tagFor(v *nfcvtest.Vectors, name *string, f nfcvtest.Faults) *nfcvtest.Tag {
	if name == nil {
		return nfcvtest.NewTag(nil, f)
	}
	spec := v.Tags[*name]
	return nfcvtest.NewTag(&spec, f)
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func TestFrames(t *testing.T) {
	v := vectors(t)
	uid := nfcvtest.Hex(v.Frames.UID)
	check := func(name string, got []byte, want string) {
		if !bytes.Equal(got, nfcvtest.Hex(want)) {
			t.Errorf("%s: got %X, want %s", name, got, strings.ReplaceAll(want, " ", ""))
		}
	}
	check("inventory", nfcv.InventoryFrame(), v.Frames.Inventory)
	check("read block 5", nfcv.ReadBlockFrame(uid, 5), v.Frames.ReadBlock5)
	check("write block 3", nfcv.WriteBlockFrame(uid, 3, nfcvtest.Hex("AABBCCDD")), v.Frames.WriteBlock3)
	check("system info", nfcv.SystemInfoFrame(uid), v.Frames.SystemInfo)
	check("security status", nfcv.SecurityStatusFrame(uid, 0, 8), v.Frames.SecurityStatus0to8)

	for _, r := range v.Frames.Responses {
		t.Run(r.Name, func(t *testing.T) {
			b := nfcvtest.Hex(r.Bytes)
			e := r.Expect
			switch {
			case e.TagError != nil:
				_, err := nfcv.ParseSystemInfo(b)
				var te *nfcv.TagError
				if !errors.As(err, &te) || int(te.Code) != *e.TagError {
					t.Errorf("got %v, want tag error %d", err, *e.TagError)
				}
			case e.Locked != nil:
				got, err := nfcv.ParseSecurityStatus(b, len(b)-1)
				if err != nil {
					t.Fatal(err)
				}
				var locked []int
				for i, l := range got {
					if l {
						locked = append(locked, i)
					}
				}
				if len(locked) != len(e.Locked) {
					t.Fatalf("locked %v, want %v", locked, e.Locked)
				}
				for i := range locked {
					if locked[i] != e.Locked[i] {
						t.Fatalf("locked %v, want %v", locked, e.Locked)
					}
				}
			case e.BlockCount != 0:
				si, err := nfcv.ParseSystemInfo(b)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(si.UID, nfcvtest.Hex(e.UID)) || si.BlockCount != e.BlockCount || si.BlockSize != e.BlockSize || si.ICRef != *e.ICRef {
					t.Errorf("got %+v, want %+v", si, e)
				}
			default:
				uid, err := nfcv.ParseInventory(b)
				if err != nil || !bytes.Equal(uid, nfcvtest.Hex(e.UID)) {
					t.Errorf("got %X, %v, want %s", uid, err, e.UID)
				}
			}
		})
	}
}

func TestUIDWithoutE0IsRefused(t *testing.T) {
	// a UID that is not reversed by the backend (or reversed twice) is no ISO 15693 UID
	resp := append([]byte{0x00, 0x00}, nfcvtest.Hex("E0040108662F6FBC")...) // canonical order in the frame
	if _, err := nfcv.ParseInventory(resp); err == nil || !containsFold(err.Error(), "not an ISO 15693") {
		t.Errorf("got %v", err)
	}
}

func TestRead(t *testing.T) {
	v := vectors(t)
	for _, c := range v.Read {
		t.Run(c.Name, func(t *testing.T) {
			layer := &nfcv.Layer{T: tagFor(v, c.Tag, c.Faults), PollInterval: time.Millisecond}
			got, err := layer.ReadTag(context.Background(), 30*time.Millisecond)
			if c.Expect.Error != "" {
				if err == nil || !containsFold(err.Error(), c.Expect.Error) {
					t.Fatalf("error %v, want it to contain %q", err, c.Expect.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.UID, nfcvtest.Hex(c.Expect.UID)) || got.BlockCount != c.Expect.BlockCount || got.BlockSize != c.Expect.BlockSize {
				t.Errorf("got uid %X, %d blocks of %d", got.UID, got.BlockCount, got.BlockSize)
			}
			if !bytes.Equal(got.Memory, c.Expect.Memory.Bytes()) {
				t.Errorf("memory %X, want %X", got.Memory, c.Expect.Memory.Bytes())
			}
		})
	}
}

func TestWrite(t *testing.T) {
	v := vectors(t)
	for _, c := range v.Write {
		t.Run(c.Name, func(t *testing.T) {
			tag := tagFor(v, &c.Tag, c.Faults)
			layer := &nfcv.Layer{T: tag, PollInterval: time.Millisecond}
			var uidCheck []byte
			if c.UIDCheck != nil {
				uidCheck = nfcvtest.Hex(*c.UIDCheck)
			}
			res, err := layer.WriteTag(context.Background(), c.Image.Bytes(), uidCheck, 30*time.Millisecond)
			e := c.Expect
			if e.OK {
				if err != nil {
					t.Fatal(err)
				}
				if e.Written != nil && res.Written != *e.Written {
					t.Errorf("written %d, want %d", res.Written, *e.Written)
				}
				if e.Message != "" && res.Message != e.Message {
					t.Errorf("message %q, want %q", res.Message, e.Message)
				}
			} else {
				if err == nil {
					t.Fatalf("no error, want one containing %q", e.Error)
				}
				if !containsFold(err.Error(), e.Error) || !containsFold(err.Error(), e.ErrorAlso) {
					t.Errorf("error %q, want it to contain %q and %q", err, e.Error, e.ErrorAlso)
				}
			}
			if e.WriteAttempts != nil {
				if len(tag.Attempts) != len(e.WriteAttempts.List) {
					t.Fatalf("write attempts %v, want %v", tag.Attempts, e.WriteAttempts.List)
				}
				for i, b := range tag.Attempts {
					if b != e.WriteAttempts.List[i] {
						t.Fatalf("write attempts %v, want %v", tag.Attempts, e.WriteAttempts.List)
					}
				}
			}
			if e.Final != nil && !bytes.Equal(tag.Mem, e.Final.Bytes()) {
				t.Errorf("final memory %X, want %X", tag.Mem, e.Final.Bytes())
			}
		})
	}
}

func TestWriteCancelled(t *testing.T) {
	v := vectors(t)
	name := "small"
	layer := &nfcv.Layer{T: tagFor(v, &name, nfcvtest.Faults{}), PollInterval: time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := layer.WriteTag(ctx, make([]byte, 32), nil, time.Second); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestSerialFrames(t *testing.T) {
	v := vectors(t)
	if got := nfcv.CRC16([]byte("123456789")); got != 0x29B1 || v.Serial.CRCCheck != "29B1" {
		t.Errorf("crc %04X", got)
	}
	for _, f := range v.Serial.Frames {
		t.Run(f.Name, func(t *testing.T) {
			want := nfcvtest.Hex(f.Frame)
			if got := nfcv.EncodeFrame(f.Type, nfcvtest.Hex(f.Payload)); !bytes.Equal(got, want) {
				t.Errorf("encode %X, want %X", got, want)
			}
			// decoded from a stream with garbage before it and one byte at a time
			var dec nfcv.FrameDecoder
			var got []nfcv.Frame
			for _, b := range append([]byte{0x00, 0xA5, 0xFF, 0xFF}, want...) {
				got = append(got, dec.Feed([]byte{b})...)
			}
			if len(got) != 1 || got[0].Type != f.Type || hex.EncodeToString(got[0].Payload) != strings.ToLower(f.Payload) {
				t.Errorf("decode %+v", got)
			}
		})
	}
}

func TestSerialDecoderResyncsAfterBadCRC(t *testing.T) {
	good := nfcv.EncodeFrame(nfcv.TypeInfo, nil)
	bad := bytes.Clone(good)
	bad[len(bad)-1] ^= 0xFF
	var dec nfcv.FrameDecoder
	got := dec.Feed(append(bad, good...))
	if len(got) != 1 || got[0].Type != nfcv.TypeInfo {
		t.Errorf("got %+v", got)
	}
}

func TestSerialReaderLoopback(t *testing.T) {
	v := vectors(t)
	name := "small"
	tag := tagFor(v, &name, nfcvtest.Faults{})
	host, dev := net.Pipe()
	go nfcvtest.ServeReader(dev, "Test reader", tag)
	tr := nfcv.NewSerialTransceiver(host)
	defer tr.Close()

	ctx := context.Background()
	info, err := tr.Info(ctx)
	if err != nil || info.Name != "Test reader" || info.Proto != 0 {
		t.Fatalf("info %+v, %v", info, err)
	}
	layer := &nfcv.Layer{T: tr, PollInterval: time.Millisecond}
	got, err := layer.ReadTag(ctx, time.Second)
	if err != nil || !bytes.Equal(got.Memory, nfcvtest.Hex("000102030405060708090A0B0C0D0E0F101112131415161718191A1B1C1D1E1F")) {
		t.Fatalf("read %v, %v", got, err)
	}
	img := bytes.Clone(got.Memory)
	img[8] = 0xFF
	res, err := layer.WriteTag(ctx, img, got.UID, time.Second)
	if err != nil || res.Written != 1 {
		t.Fatalf("write %+v, %v", res, err)
	}

	// no tag: the reader answers status 1, which the layer treats as "no tag"
	tag.Present = false
	if _, err := layer.ReadTag(ctx, 20*time.Millisecond); !errors.Is(err, nfcv.ErrNoTag) {
		t.Errorf("got %v", err)
	}
}

func TestSerialConnectionLost(t *testing.T) {
	host, dev := net.Pipe()
	tr := nfcv.NewSerialTransceiver(host)
	defer tr.Close()
	dev.Close()
	_, err := tr.Transceive(context.Background(), []byte{0x26, 0x01, 0x00}, 10*time.Millisecond)
	if err == nil {
		t.Fatal("expected an error")
	}
}
