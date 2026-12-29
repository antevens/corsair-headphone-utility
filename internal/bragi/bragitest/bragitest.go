// Package bragitest provides an in-memory Bragi device for tests.
package bragitest

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sync"

	"corsair-headphone-utility/internal/bragi"
)

// Device simulates a receiver and its subdevices. It answers property requests from its
// property table, rejects property writes while a target is not host-controlled, and
// serves file transfers from its file table.
type Device struct {
	mu          sync.Mutex
	props       map[bragi.Target]map[bragi.Property]uint32
	files       map[bragi.Target]map[bragi.FileID][]byte
	handles     map[bragi.Target]*handle
	unreachable map[bragi.Target]bool
	log         []string
	input       chan []byte
	closed      bool
}

// handle is an open file transfer.
type handle struct {
	file    bragi.FileID
	read    int
	write   []byte
	writing bool
	size    int
}

// New returns a device whose targets start self-operated with the given properties.
func New(props map[bragi.Target]map[bragi.Property]uint32) *Device {
	d := &Device{
		props:       make(map[bragi.Target]map[bragi.Property]uint32),
		files:       make(map[bragi.Target]map[bragi.FileID][]byte),
		handles:     make(map[bragi.Target]*handle),
		unreachable: make(map[bragi.Target]bool),
		input:       make(chan []byte, 64),
	}
	for t, values := range props {
		d.props[t] = map[bragi.Property]uint32{bragi.PropOperatingMode: bragi.ModeSelfOperated}
		for p, v := range values {
			d.props[t][p] = v
		}
	}
	return d
}

// SetUnreachable makes a target ignore requests, like a headset that is switched off.
func (d *Device) SetUnreachable(t bragi.Target, unreachable bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.unreachable[t] = unreachable
}

// Prop returns the current value of a property.
func (d *Device) Prop(t bragi.Target, p bragi.Property) uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.props[t][p]
}

// SetFile stores a file.
func (d *Device) SetFile(t bragi.Target, id bragi.FileID, data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.files[t] == nil {
		d.files[t] = make(map[bragi.FileID][]byte)
	}
	d.files[t][id] = append([]byte(nil), data...)
}

// File returns a stored file.
func (d *Device) File(t bragi.Target, id bragi.FileID) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]byte(nil), d.files[t][id]...)
}

// Log returns the writes received so far, formatted as "TARGET PROPERTY=VALUE" for
// properties and "TARGET file ID" for files.
func (d *Device) Log() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.log...)
}

// Notify queues a property change notification.
func (d *Device) Notify(source bragi.Target, p bragi.Property, value uint32) {
	report := make([]byte, 64)
	report[0] = 0x03
	report[1] = byte(source)
	report[2] = bragi.NotificationPropertyValueChange
	binary.LittleEndian.PutUint16(report[3:5], uint16(p))
	binary.LittleEndian.PutUint32(report[5:9], value)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closed {
		d.input <- report
	}
}

// Read returns the next queued input report.
func (d *Device) Read(p []byte) (int, error) {
	report, ok := <-d.input
	if !ok {
		return 0, io.EOF
	}
	return copy(p, report), nil
}

// Write handles one request report.
func (d *Device) Write(p []byte) (int, error) {
	if len(p) != 64 || p[0] != 0x02 {
		return 0, fmt.Errorf("bragitest: unexpected report % x", p)
	}
	target := bragi.Target(p[1] &^ 0x08)
	cmd := p[2]

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return 0, os.ErrClosed
	}
	if d.unreachable[target] {
		return len(p), nil
	}
	reply := make([]byte, 64)
	reply[0] = 0x01
	reply[1] = byte(target)
	reply[2] = cmd
	var status bragi.Status
	if d.props[target] == nil {
		status = bragi.StatusInvalidDeviceAddress
	} else if cmd == 0x01 || cmd == 0x02 {
		status = d.property(target, cmd, p[3:], reply[4:])
	} else {
		status = d.transfer(target, cmd, p[3:], reply[4:])
	}
	reply[3] = byte(status)
	d.input <- reply
	return len(p), nil
}

// property handles get (0x02) and set (0x01) property requests.
func (d *Device) property(t bragi.Target, cmd byte, args, payload []byte) bragi.Status {
	prop := bragi.Property(binary.LittleEndian.Uint16(args[0:2]))
	value := binary.LittleEndian.Uint32(args[2:6])
	current, known := d.props[t][prop]
	switch {
	case cmd == 0x02 && known:
		binary.LittleEndian.PutUint32(payload, current)
	case cmd == 0x02:
		return bragi.StatusPropertyNotSupported
	case prop != bragi.PropOperatingMode && d.props[t][bragi.PropOperatingMode] != bragi.ModeHostControlled:
		return bragi.StatusInvalidOperation
	default:
		d.props[t][prop] = value
		d.log = append(d.log, fmt.Sprintf("%d %s=%d", t, prop, value))
	}
	return bragi.StatusSuccess
}

// transfer handles open (0x0d), describe (0x09), read (0x08), write (0x06, 0x07) and close (0x05).
func (d *Device) transfer(t bragi.Target, cmd byte, args, payload []byte) bragi.Status {
	h := d.handles[t]
	switch cmd {
	case 0x0d:
		id := bragi.FileID(binary.LittleEndian.Uint16(args[1:3]))
		if h != nil {
			return bragi.StatusInvalidState
		}
		if _, ok := d.files[t][id]; !ok {
			return bragi.StatusInvalidArgument
		}
		d.handles[t] = &handle{file: id}
	case 0x05:
		if h == nil {
			return bragi.StatusInvalidState
		}
		if h.writing {
			if len(h.write) != h.size {
				return bragi.StatusInvalidState
			}
			d.files[t][h.file] = h.write
			d.log = append(d.log, fmt.Sprintf("%d file %s", t, h.file))
		}
		delete(d.handles, t)
	case 0x09:
		if h == nil {
			return bragi.StatusInvalidState
		}
		binary.LittleEndian.PutUint32(payload[2:6], uint32(len(d.files[t][h.file])))
	case 0x08:
		if h == nil {
			return bragi.StatusInvalidState
		}
		h.read += copy(payload, d.files[t][h.file][h.read:])
	case 0x06:
		if h == nil {
			return bragi.StatusInvalidState
		}
		h.writing = true
		h.size = int(binary.LittleEndian.Uint32(args[1:5]))
		h.write = append([]byte(nil), args[5:5+min(h.size, len(args)-5)]...)
	case 0x07:
		if h == nil || !h.writing {
			return bragi.StatusInvalidState
		}
		h.write = append(h.write, args[1:1+min(h.size-len(h.write), len(args)-1)]...)
	default:
		return bragi.StatusCommandNotSupported
	}
	return bragi.StatusSuccess
}

// Close ends the input stream.
func (d *Device) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closed {
		d.closed = true
		close(d.input)
	}
	return nil
}
