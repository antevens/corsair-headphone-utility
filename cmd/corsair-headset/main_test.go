package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"corsair-headphone-utility/internal/headset"
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != version+"\n" {
		t.Errorf("version output = %q, want %q", got, version+"\n")
	}
}

func TestUdevRules(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"udev-rules"}, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := 1 // comment line
	for _, m := range headset.Models {
		want += 1 + len(m.ReceiverPIDs)
	}
	if len(lines) != want {
		t.Errorf("udev-rules printed %d lines, want %d", len(lines), want)
	}
	rule := `SUBSYSTEM=="hidraw", ATTRS{idVendor}=="1b1c", ATTRS{idProduct}=="2a02", TAG+="uaccess"`
	if !strings.Contains(out.String(), rule+"\n") {
		t.Errorf("udev-rules output lacks %q", rule)
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"set", "sidetone"}, {"get", "Brightness", "other"}, {"-bogus"}} {
		var out bytes.Buffer
		if err := run(args, &out); !errors.Is(err, errUsage) {
			t.Errorf("run(%q) error = %v, want %v", args, err, errUsage)
		}
	}
}
