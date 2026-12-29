package headset

import (
	"errors"
	"slices"
	"testing"
	"time"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/bragi/bragitest"
)

func virtuosoMaxReceiver(t *testing.T, connected bool) (*Headset, *bragitest.Device) {
	t.Helper()
	bitmap := uint32(0)
	if connected {
		bitmap = 1 << bragi.Subdevice1
	}
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{
		bragi.Self: {bragi.PropConnectedSubdevicesBitmap: bitmap},
		bragi.Subdevice1: {
			bragi.PropBatteryChargeLevel:          765,
			bragi.PropBatteryStatus:               bragi.BatteryDraining,
			bragi.PropFirmwareVersion:             0x00030201,
			bragi.PropActiveNoiseCancellationMode: bragi.NoiseCancellationOn,
			bragi.PropSidetoneMuted:               1,
			bragi.PropSidetoneLevel:               400,
			bragi.PropMicrophoneUnmutedIndication: bragi.MicIndicationContinuous,
			bragi.PropAutomaticSleepEnabled:       1,
			bragi.PropAutomaticSleepTimeout:       15 * 60 * 1000,
		},
	})
	if !connected {
		dev.SetUnreachable(bragi.Subdevice1, true)
	}
	model, receiver, ok := Lookup(0x2a02)
	if !ok || !receiver {
		t.Fatal("Lookup(0x2a02) did not find the Virtuoso MAX receiver")
	}
	h := newHeadset(Device{Model: model, Receiver: receiver}, dev)
	t.Cleanup(func() { h.Close() })
	return h, dev
}

func TestStatus(t *testing.T) {
	h, _ := virtuosoMaxReceiver(t, true)
	got, err := h.Status()
	if err != nil {
		t.Fatal(err)
	}
	want := Status{
		Connected:       true,
		Battery:         76,
		BatteryStatus:   BatteryStatus(bragi.BatteryDraining),
		Firmware:        "1.2.3",
		NoiseCancelling: NoiseCancellingOn,
		SidetoneMuted:   true,
		Sidetone:        40,
		MicIndicator:    true,
		SleepEnabled:    true,
		SleepTimeout:    15 * time.Minute,
	}
	if got != want {
		t.Errorf("Status() = %+v, want %+v", got, want)
	}
}

func TestStatusNotConnected(t *testing.T) {
	h, _ := virtuosoMaxReceiver(t, false)
	got, err := h.Status()
	if err != nil {
		t.Fatal(err)
	}
	if got != (Status{}) {
		t.Errorf("Status() = %+v, want zero value", got)
	}
	if err := h.SetSidetone(50); !errors.Is(err, ErrNotConnected) {
		t.Errorf("SetSidetone() error = %v, want %v", err, ErrNotConnected)
	}
}

func TestSetters(t *testing.T) {
	tests := []struct {
		name  string
		apply func(*Headset) error
		want  []string
	}{
		{
			"sidetone on turns noise cancelling off",
			func(h *Headset) error { return h.SetSidetone(50) },
			[]string{"1 ActiveNoiseCancellationMode=0", "1 SidetoneMuted=0", "1 SidetoneLevel=500"},
		},
		{
			"sidetone off mutes",
			func(h *Headset) error { return h.SetSidetone(0) },
			[]string{"1 SidetoneMuted=1"},
		},
		{
			"transparency mutes sidetone",
			func(h *Headset) error { return h.SetNoiseCancelling(NoiseCancellingTransparency) },
			[]string{"1 SidetoneMuted=1", "1 ActiveNoiseCancellationMode=2"},
		},
		{
			"noise cancelling off leaves sidetone",
			func(h *Headset) error { return h.SetNoiseCancelling(NoiseCancellingOff) },
			[]string{"1 ActiveNoiseCancellationMode=0"},
		},
		{
			"mic indicator off",
			func(h *Headset) error { return h.SetMicIndicator(false) },
			[]string{"1 MicrophoneUnmutedIndication=0"},
		},
		{
			"sleep after 30 minutes",
			func(h *Headset) error { return h.SetSleepTimer(30 * time.Minute) },
			[]string{"1 AutomaticSleepEnabled=1", "1 AutomaticSleepTimeout=1800000"},
		},
		{
			"sleep disabled",
			func(h *Headset) error { return h.SetSleepTimer(0) },
			[]string{"1 AutomaticSleepEnabled=0"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, dev := virtuosoMaxReceiver(t, true)
			if err := tt.apply(h); err != nil {
				t.Fatal(err)
			}
			want := append([]string{"0 OperatingMode=2", "1 OperatingMode=2"}, tt.want...)
			want = append(want, "1 OperatingMode=1", "0 OperatingMode=1")
			if got := dev.Log(); !slices.Equal(got, want) {
				t.Errorf("writes = %q, want %q", got, want)
			}
		})
	}
}

func TestUnsupported(t *testing.T) {
	model, receiver, ok := Lookup(0x0a95)
	if !ok {
		t.Fatal("Lookup(0x0a95) failed")
	}
	h := newHeadset(Device{Model: model, Receiver: receiver}, bragitest.New(nil))
	defer h.Close()
	if err := h.SetSidetone(10); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SetSidetone() error = %v, want %v", err, ErrUnsupported)
	}
	if err := h.SetNoiseCancelling(NoiseCancellingOn); !errors.Is(err, ErrUnsupported) {
		t.Errorf("SetNoiseCancelling() error = %v, want %v", err, ErrUnsupported)
	}
}

func TestSidetoneRange(t *testing.T) {
	h, _ := virtuosoMaxReceiver(t, true)
	for _, level := range []int{-1, 101} {
		if err := h.SetSidetone(level); err == nil {
			t.Errorf("SetSidetone(%d) succeeded", level)
		}
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		pid      uint16
		name     string
		receiver bool
	}{
		{0x2a02, "VIRTUOSO MAX WIRELESS", true},
		{0x2a00, "VIRTUOSO MAX WIRELESS", false},
		{0x0a42, "VIRTUOSO", true},
		{0x2a12, "VOID MAX WIRELESS", true},
	}
	for _, tt := range tests {
		model, receiver, ok := Lookup(tt.pid)
		if !ok || model.Name != tt.name || receiver != tt.receiver {
			t.Errorf("Lookup(%#04x) = %v, %v, %v; want %q, %v", tt.pid, model, receiver, ok, tt.name, tt.receiver)
		}
	}
	if _, _, ok := Lookup(0x1b2a); ok {
		t.Error("Lookup(0x1b2a) found a model for a non-Bragi headset")
	}
}

func TestModelPIDsUnique(t *testing.T) {
	seen := map[uint16]string{}
	for _, m := range Models {
		for _, pid := range append([]uint16{m.HeadsetPID}, m.ReceiverPIDs...) {
			if other, dup := seen[pid]; dup {
				t.Errorf("PID %#04x used by %s and %s", pid, other, m.Name)
			}
			seen[pid] = m.Name
		}
	}
}

func TestParseNoiseCancelling(t *testing.T) {
	for _, mode := range NoiseCancellingModes {
		if got, err := ParseNoiseCancelling(mode.String()); err != nil || got != mode {
			t.Errorf("ParseNoiseCancelling(%q) = %v, %v", mode, got, err)
		}
	}
	if _, err := ParseNoiseCancelling("loud"); err == nil {
		t.Error("ParseNoiseCancelling(\"loud\") succeeded")
	}
}
