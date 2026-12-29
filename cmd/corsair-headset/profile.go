package main

import (
	"errors"
	"fmt"
	"io"
	"strconv"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/headset"
	"corsair-headphone-utility/internal/hwp"
)

// profile prints the device's file listing and its hardware profiles: every file in hex,
// decoded where its format is known. Files that fail to read or decode are reported and skipped.
func profile(h *headset.Headset, out io.Writer) error {
	connected, err := h.Connected()
	if err != nil {
		return err
	}
	if !connected {
		return headset.ErrNotConnected
	}
	d := dumper{h: h, target: h.Target(), out: out}
	if _, err := d.read("file listing", bragi.FileListing); err != nil {
		fmt.Fprintf(out, "  unavailable: %v\n", err)
	}
	ids := h.ProfileFiles()
	if len(ids) == 0 {
		fmt.Fprintf(out, "%s has no hardware profiles\n", h.Model.Name)
	}
	for _, id := range ids {
		d.profile(id)
	}
	return errors.Join(d.errs...)
}

// file prints one file from the storage of the headset, or of the receiver.
func file(h *headset.Headset, params []string, out io.Writer) error {
	n, err := strconv.ParseUint(params[0], 0, 16)
	if err != nil {
		return fmt.Errorf("file ID %q is not a 16-bit number", params[0])
	}
	d := dumper{h: h, target: h.Target(), out: out}
	if len(params) == 2 {
		d.target = bragi.Self
	}
	_, err = d.read("file", bragi.FileID(n))
	return err
}

type dumper struct {
	h      *headset.Headset
	target bragi.Target
	out    io.Writer
	errs   []error
}

func (d *dumper) profile(id bragi.FileID) {
	data, ok := d.file("profile", id)
	if !ok {
		return
	}
	p, err := hwp.ParseProfile(data)
	if !d.check(err) {
		return
	}
	fmt.Fprintf(d.out, "  name %q, active %v, settings %s, lightings %s\n", p.Name, p.Active, p.Settings, p.Lightings)

	if data, ok := d.file("settings", p.Settings); ok {
		settings, err := hwp.ParsePropertyMap(data)
		d.check(err)
		for _, s := range settings {
			fmt.Fprintf(d.out, "  %s = %d (%#x)\n", s.Property, s.Value, s.Value)
		}
	}
	data, ok = d.file("lightings", p.Lightings)
	if !ok {
		return
	}
	layers, err := hwp.ParseLightingsList(data)
	d.check(err)
	for _, layer := range layers {
		fmt.Fprintf(d.out, "  layer %s, flags %#04x\n", layer.File, layer.Flags)
	}
	for _, layer := range layers {
		data, ok := d.file("layer", layer.File)
		if magic, err := hwp.Magic(data); !ok || err != nil || magic != hwp.MagicStaticColor {
			continue
		}
		s, err := hwp.ParseStaticColor(data)
		if d.check(err) {
			fmt.Fprintf(d.out, "  colour #%02x%02x%02x, opacity %d%%, zones %v\n", s.R, s.G, s.B, s.Opacity, s.Zones)
		}
	}
}

// file reads and prints one file, recording a failure.
func (d *dumper) file(label string, id bragi.FileID) ([]byte, bool) {
	data, err := d.read(label, id)
	return data, d.check(err)
}

// read reads and prints one file.
func (d *dumper) read(label string, id bragi.FileID) ([]byte, error) {
	data, err := d.h.Client().ReadFile(d.target, id)
	if err != nil {
		fmt.Fprintf(d.out, "%s %s:\n", label, id)
		return nil, err
	}
	kind := "empty"
	if magic, err := hwp.Magic(data); err == nil {
		kind = hwp.MagicName(magic)
	}
	fmt.Fprintf(d.out, "%s %s: %s, %d bytes\n  % x\n", label, id, kind, len(data), data)
	return data, nil
}

// check prints and records err, and reports whether it was nil.
func (d *dumper) check(err error) bool {
	if err == nil {
		return true
	}
	fmt.Fprintf(d.out, "  error: %v\n", err)
	d.errs = append(d.errs, err)
	return false
}
