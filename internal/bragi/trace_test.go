package bragi_test

import (
	"strings"
	"testing"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/bragi/bragitest"
)

func TestTrace(t *testing.T) {
	dev := bragitest.New(map[bragi.Target]map[bragi.Property]uint32{bragi.Subdevice1: {bragi.PropBatteryChargeLevel: 0x17c}})
	var log strings.Builder
	c := bragi.NewClient(bragi.Trace(dev, &log), timeout)
	if _, err := c.Get(bragi.Subdevice1, bragi.PropBatteryChargeLevel); err != nil {
		t.Fatal(err)
	}
	c.Close()
	want := "> 02 09 02 0f\n< 01 01 02 00 7c 01\n"
	if got := log.String(); got != want {
		t.Errorf("trace = %q, want %q", got, want)
	}
}
