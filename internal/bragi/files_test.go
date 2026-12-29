package bragi_test

import (
	"bytes"
	"testing"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/bragi/bragitest"
)

func pattern(n int) []byte {
	data := make([]byte, n)
	for i := range data {
		data[i] = byte(i * 7)
	}
	return data
}

func TestReadFile(t *testing.T) {
	for _, size := range []int{0, 1, 60, 61, 150} {
		dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{bragi.Subdevice1: {}})
		dev.SetFile(bragi.Subdevice1, 0x6d72, pattern(size))
		c := newClient(t, dev)

		got, err := c.ReadFile(bragi.Subdevice1, 0x6d72)
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if !bytes.Equal(got, pattern(size)) {
			t.Errorf("size %d: ReadFile() = % x", size, got)
		}
	}
}

func TestWriteFile(t *testing.T) {
	for _, size := range []int{1, 56, 57, 117, 300} {
		dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{bragi.Subdevice1: {}})
		dev.SetFile(bragi.Subdevice1, 0x6d99, []byte{0xff})
		c := newClient(t, dev)

		if err := c.WriteFile(bragi.Subdevice1, 0x6d99, pattern(size)); err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if got := dev.File(bragi.Subdevice1, 0x6d99); !bytes.Equal(got, pattern(size)) {
			t.Errorf("size %d: stored % x", size, got)
		}
	}
}

func TestReadFileMissing(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{bragi.Self: {}})
	c := newClient(t, dev)
	if _, err := c.ReadFile(bragi.Self, 0x1234); err == nil {
		t.Error("ReadFile() of a missing file succeeded")
	}
	// The failed open must not leave the handle busy.
	dev.SetFile(bragi.Self, 0x1234, []byte{1, 2})
	if got, err := c.ReadFile(bragi.Self, 0x1234); err != nil || !bytes.Equal(got, []byte{1, 2}) {
		t.Errorf("ReadFile() after failure = % x, %v", got, err)
	}
}
