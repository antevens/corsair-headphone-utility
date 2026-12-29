package headset

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"testing"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/bragi/bragitest"
)

var (
	lightingList = []byte{0x69, 0x6c, 0x02, 0x00, 0x08, 0x00, 0x72, 0x6d, 0x08, 0x00, 0x76, 0x6d}
	staticBlue   = []byte{0x7e, 0x20, 0x01, 0x00, 0x00, 0x00, 0x01, 0x64, 0xff, 0x00, 0x00, 0x02, 0x00, 0x01}
	rainbow      = []byte{0x02, 0xa4, 0x03, 0x04, 0x00, 0x00, 0x00, 0x02, 0x03, 0x04}
	blackLayer   = []byte{0x7e, 0x20, 0x01, 0x00, 0x00, 0x00, 0x01, 0x64, 0x00, 0x00, 0x00, 0x06, 0x00, 0x01, 0x02, 0x03, 0x04, 0x05}
	offList      = []byte{0x69, 0x6c, 0x01, 0x00, 0x08, 0x00, 0x72, 0x6d}
)

func profileFile() []byte {
	data := make([]byte, 32)
	copy(data, []byte{0x1e, 0xf1, 0x7e, 0x01})
	data[8], data[9] = 0x9a, 0x6d   // settings
	data[12], data[13] = 0x99, 0x6d // lightings
	data[30] = 3
	return append(data, "HW1"...)
}

func litHeadset(t *testing.T) (*Headset, *bragitest.Device) {
	t.Helper()
	h, dev := virtuosoMaxReceiver(t, true)
	files := map[bragi.FileID][]byte{
		bragi.FileStoredProfile1: profileFile(),
		0x6d99:                   lightingList,
		0x6d72:                   staticBlue,
		0x6d76:                   rainbow,
	}
	for id, data := range files {
		dev.SetFile(bragi.Subdevice1, id, data)
	}
	return h, dev
}

func TestLightsOffAndRestore(t *testing.T) {
	h, dev := litHeadset(t)
	dir := t.TempDir()

	if off, err := h.LightsOff(); err != nil || off {
		t.Fatalf("LightsOff() before = %v, %v; want false", off, err)
	}
	if err := h.TurnLightsOff(dir); err != nil {
		t.Fatal(err)
	}
	if got := dev.File(bragi.Subdevice1, 0x6d72); !bytes.Equal(got, blackLayer) {
		t.Errorf("layer file = % x, want % x", got, blackLayer)
	}
	if got := dev.File(bragi.Subdevice1, 0x6d99); !bytes.Equal(got, offList) {
		t.Errorf("lighting list = % x, want % x", got, offList)
	}
	wantLog := []string{
		"0 OperatingMode=2", "1 OperatingMode=2",
		"1 file 0x6d72", "1 file 0x6d99",
		"1 OperatingMode=1", "0 OperatingMode=1",
	}
	if got := dev.Log(); !slices.Equal(got, wantLog) {
		t.Errorf("writes = %q, want %q", got, wantLog)
	}
	if off, err := h.LightsOff(); err != nil || !off {
		t.Errorf("LightsOff() after = %v, %v; want true", off, err)
	}

	backup, err := os.ReadFile(h.backupPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.TurnLightsOff(dir); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(h.backupPath(dir)); !bytes.Equal(again, backup) {
		t.Error("turning the lights off twice replaced the backup")
	}

	if err := h.RestoreLights(dir); err != nil {
		t.Fatal(err)
	}
	if got := dev.File(bragi.Subdevice1, 0x6d72); !bytes.Equal(got, staticBlue) {
		t.Errorf("restored layer = % x, want % x", got, staticBlue)
	}
	if got := dev.File(bragi.Subdevice1, 0x6d99); !bytes.Equal(got, lightingList) {
		t.Errorf("restored list = % x, want % x", got, lightingList)
	}
	if _, err := os.Stat(h.backupPath(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("backup still present after restore: %v", err)
	}
	if err := h.RestoreLights(dir); !errors.Is(err, ErrNoBackup) {
		t.Errorf("second RestoreLights() error = %v, want %v", err, ErrNoBackup)
	}
}

func TestLightsRejectUnexpectedProfile(t *testing.T) {
	h, dev := litHeadset(t)
	dev.SetFile(bragi.Subdevice1, 0x6d99, rainbow) // not a lighting list
	if err := h.TurnLightsOff(t.TempDir()); err == nil {
		t.Fatal("TurnLightsOff() accepted a malformed lighting list")
	}
	if got := dev.File(bragi.Subdevice1, 0x6d72); !bytes.Equal(got, staticBlue) {
		t.Errorf("layer file changed to % x", got)
	}
}

func TestLightsUnsupported(t *testing.T) {
	model, receiver, _ := Lookup(0x0a8f) // HS55 WIRELESS has no lighting
	h := newHeadset(Device{Model: model, Receiver: receiver}, bragitest.New(nil))
	defer h.Close()
	if err := h.TurnLightsOff(t.TempDir()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("TurnLightsOff() error = %v, want %v", err, ErrUnsupported)
	}
}
