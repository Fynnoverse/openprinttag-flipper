package opt

import (
	"testing"
	"time"
)

// A map with many keys decodes in linear time; the old lookup hashed every
// key again for each insert.
func TestCborMapManyKeysIsFast(t *testing.T) {
	const n = 100000
	u := uint32(n)
	data := []byte{0xba, byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u)}
	for i := range n {
		data = append(data, 0x1a, byte(i>>24), byte(i>>16), byte(i>>8), byte(i), 0xf6)
	}
	start := time.Now()
	v, size, err := cborLoad(data)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("decoding %d keys took %v", n, d)
	}
	m := v.(*cborMap)
	if size != len(data) || m.Len() != n {
		t.Fatalf("decoded %d keys from %d bytes, want %d from %d", m.Len(), size, n, len(data))
	}
	for _, i := range []int64{0, 1, n / 2, n - 1} {
		if _, ok := m.Get(i); !ok {
			t.Errorf("key %d is missing", i)
		}
		if m.keys[i] != i {
			t.Errorf("key at position %d is %v; insertion order lost", i, m.keys[i])
		}
	}
}

// Equal keys behave like a Python dict: 1, 1.0 and True are one key, the
// first key object and its position stay, the last value wins.
func TestCborMapDuplicateKeys(t *testing.T) {
	// {1: "a", "x": 0, 1.0: "b", true: "c"}
	data := []byte{0xa4, 0x01, 0x61, 'a', 0x61, 'x', 0x00, 0xf9, 0x3c, 0x00, 0x61, 'b', 0xf5, 0x61, 'c'}
	v, _, err := cborLoad(data)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(*cborMap)
	if m.Len() != 2 {
		t.Fatalf("%d keys, want 2", m.Len())
	}
	if k, ok := m.keys[0].(int64); !ok || k != 1 {
		t.Errorf("first key is %#v, want int64 1", m.keys[0])
	}
	if got, _ := m.Get(1.0); got != "c" {
		t.Errorf("value of 1 is %#v, want the last one, c", got)
	}

	// Deleting moves the later keys; lookups still find them.
	if !m.Delete(true) {
		t.Fatal("key true (== 1) was not deleted")
	}
	if got, ok := m.Get("x"); !ok || got != int64(0) {
		t.Errorf("x after deleting 1: %#v %v", got, ok)
	}
	m.Set(int64(1), "d")
	if m.Len() != 2 || m.keys[1] != int64(1) {
		t.Errorf("1 set again is not appended at the end: %#v", m.keys)
	}
}
