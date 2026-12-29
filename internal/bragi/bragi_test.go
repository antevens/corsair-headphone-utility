package bragi_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/bragi/bragitest"
)

const timeout = 200 * time.Millisecond

func newClient(t *testing.T, dev *bragitest.Device) *bragi.Client {
	t.Helper()
	c := bragi.NewClient(dev, timeout)
	t.Cleanup(func() { c.Close() })
	return c
}

func TestGet(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{
		bragi.Self:       {bragi.PropUsbPid: 0x2a02},
		bragi.Subdevice1: {bragi.PropBatteryChargeLevel: 380},
	})
	c := newClient(t, dev)

	if v, err := c.Get(bragi.Self, bragi.PropUsbPid); err != nil || v != 0x2a02 {
		t.Errorf("Get(Self, UsbPid) = %#x, %v; want 0x2a02", v, err)
	}
	if v, err := c.Get(bragi.Subdevice1, bragi.PropBatteryChargeLevel); err != nil || v != 380 {
		t.Errorf("Get(Subdevice1, BatteryChargeLevel) = %d, %v; want 380", v, err)
	}
	if _, err := c.Get(bragi.Self, bragi.PropSidetoneLevel); !errors.Is(err, bragi.StatusPropertyNotSupported) {
		t.Errorf("Get(unsupported) error = %v, want %v", err, bragi.StatusPropertyNotSupported)
	}
}

func TestGetTimeout(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{
		bragi.Subdevice1: {bragi.PropBatteryChargeLevel: 500},
	})
	dev.SetUnreachable(bragi.Subdevice1, true)
	c := newClient(t, dev)

	if _, err := c.Get(bragi.Subdevice1, bragi.PropBatteryChargeLevel); !errors.Is(err, bragi.ErrTimeout) {
		t.Errorf("Get() error = %v, want %v", err, bragi.ErrTimeout)
	}
}

func TestSetRequiresHostControl(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{
		bragi.Subdevice1: {bragi.PropSidetoneLevel: 0},
	})
	c := newClient(t, dev)

	if err := c.Set(bragi.Subdevice1, bragi.PropSidetoneLevel, 500); !errors.Is(err, bragi.StatusInvalidOperation) {
		t.Errorf("Set() while self-operated error = %v, want %v", err, bragi.StatusInvalidOperation)
	}
}

func TestWithHostControl(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{
		bragi.Self:       {},
		bragi.Subdevice1: {bragi.PropSidetoneLevel: 0},
	})
	c := newClient(t, dev)

	err := c.WithHostControl([]bragi.Target{bragi.Self, bragi.Subdevice1}, func() error {
		return c.Set(bragi.Subdevice1, bragi.PropSidetoneLevel, 500)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"0 OperatingMode=2",
		"1 OperatingMode=2",
		"1 SidetoneLevel=500",
		"1 OperatingMode=1",
		"0 OperatingMode=1",
	}
	if got := dev.Log(); !slices.Equal(got, want) {
		t.Errorf("writes = %q, want %q", got, want)
	}
}

func TestWithHostControlRestoresOnError(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{bragi.Self: {}})
	c := newClient(t, dev)
	failure := errors.New("failure")

	err := c.WithHostControl([]bragi.Target{bragi.Self}, func() error { return failure })
	if !errors.Is(err, failure) {
		t.Errorf("WithHostControl() error = %v, want %v", err, failure)
	}
	if mode := dev.Prop(bragi.Self, bragi.PropOperatingMode); mode != bragi.ModeSelfOperated {
		t.Errorf("mode after error = %d, want %d", mode, bragi.ModeSelfOperated)
	}
}

func TestNotifications(t *testing.T) {
	dev := bragitest.New(nil)
	c := newClient(t, dev)

	dev.Notify(bragi.Subdevice1, bragi.PropBatteryChargeLevel, 750)
	select {
	case n := <-c.Notifications():
		want := bragi.Notification{
			Source:   bragi.Subdevice1,
			Type:     bragi.NotificationPropertyValueChange,
			Property: bragi.PropBatteryChargeLevel,
			Value:    750,
		}
		if n != want {
			t.Errorf("notification = %+v, want %+v", n, want)
		}
	case <-time.After(timeout):
		t.Fatal("no notification received")
	}
}

func TestCloseEndsNotifications(t *testing.T) {
	c := bragi.NewClient(bragitest.New(nil), timeout)
	c.Close()
	if _, ok := <-c.Notifications(); ok {
		t.Error("notification channel still open after Close")
	}
	if _, err := c.Get(bragi.Self, bragi.PropUsbPid); err == nil {
		t.Error("Get() after Close succeeded")
	}
}

func TestParseProperty(t *testing.T) {
	tests := map[string]bragi.Property{
		"SidetoneLevel": bragi.PropSidetoneLevel,
		"sidetonelevel": bragi.PropSidetoneLevel,
		"0xd1":          bragi.PropActiveNoiseCancellationMode,
		"15":            bragi.PropBatteryChargeLevel,
	}
	for in, want := range tests {
		if got, err := bragi.ParseProperty(in); err != nil || got != want {
			t.Errorf("ParseProperty(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := bragi.ParseProperty("nope"); err == nil {
		t.Error("ParseProperty(\"nope\") succeeded")
	}
}
