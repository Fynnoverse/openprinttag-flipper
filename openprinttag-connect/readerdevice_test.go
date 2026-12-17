package main

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/fynnoverse/openprinttag-connect/internal/nfcv/nfcvtest"
)

// readerDevice must behave as a device for the routes: read, write with the
// UID check, and the checks every reader's data goes through.
func TestReaderDevice(t *testing.T) {
	v, err := nfcvtest.LoadVectors("../docs/multi-reader/test-vectors/vectors.json")
	if os.IsNotExist(err) {
		t.Skip("test vectors not found")
	}
	if err != nil {
		t.Fatal(err)
	}
	spec := v.Tags["small"]
	tag := nfcvtest.NewTag(&spec, nfcvtest.Faults{})
	var dev device = newReaderDevice("test reader", tag, nil)

	st, err := dev.ReadTag(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Source != "tag" || st.BlockCount != 8 || st.BlockSize != 4 || !bytes.Equal(st.UID, nfcvtest.Hex(spec.UID)) {
		t.Fatalf("tag %+v", st)
	}
	img := bytes.Clone(st.Image)
	img[0] = 0xFF
	gotUID, written, msg, err := dev.WriteTag(context.Background(), img, st.UID)
	if err != nil || written != 1 || msg == "" || !bytes.Equal(gotUID, st.UID) {
		t.Fatalf("write %X %d %q %v", gotUID, written, msg, err)
	}
	if _, _, _, err := dev.WriteTag(context.Background(), img, nfcvtest.Hex("E0040108662F6FBD")); err == nil {
		t.Error("a different tag must be refused")
	}
	dev.Cancel()
	dev.Reject("x")
	dev.Close()
}
