// Package headset reads and changes the settings of Corsair Bragi headsets.
package headset

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/hidraw"
)

const (
	corsairVendorID = 0x1b1c
	bragiUsagePage  = 0xff42
	requestTimeout  = time.Second
)

var (
	// ErrUnsupported is returned for settings the model does not have.
	ErrUnsupported = errors.New("not supported by this headset")
	// ErrNotConnected is returned when the receiver has no headset connected.
	ErrNotConnected = errors.New("headset is not connected")
)

// NoiseCancelling is an active noise cancellation mode.
type NoiseCancelling uint32

const (
	NoiseCancellingOff          = NoiseCancelling(bragi.NoiseCancellationOff)
	NoiseCancellingOn           = NoiseCancelling(bragi.NoiseCancellationOn)
	NoiseCancellingTransparency = NoiseCancelling(bragi.NoiseCancellationTransparency)
)

// NoiseCancellingModes lists the modes in menu order.
var NoiseCancellingModes = []NoiseCancelling{NoiseCancellingOff, NoiseCancellingOn, NoiseCancellingTransparency}

func (n NoiseCancelling) String() string {
	switch n {
	case NoiseCancellingOff:
		return "off"
	case NoiseCancellingOn:
		return "on"
	case NoiseCancellingTransparency:
		return "transparency"
	}
	return fmt.Sprintf("mode %d", uint32(n))
}

// ParseNoiseCancelling parses "off", "on" or "transparency".
func ParseNoiseCancelling(s string) (NoiseCancelling, error) {
	for _, mode := range NoiseCancellingModes {
		if mode.String() == s {
			return mode, nil
		}
	}
	return 0, fmt.Errorf("unknown noise cancelling mode %q", s)
}

// BatteryStatus is the power state of the headset battery.
type BatteryStatus uint32

func (b BatteryStatus) String() string {
	switch uint32(b) {
	case bragi.BatteryNotInstalled:
		return "no battery"
	case bragi.BatteryCharging:
		return "charging"
	case bragi.BatteryDraining:
		return "discharging"
	case bragi.BatteryNotUsed:
		return "not in use"
	}
	return fmt.Sprintf("status %d", uint32(b))
}

// Charging reports whether the battery is being charged.
func (b BatteryStatus) Charging() bool {
	return uint32(b) == bragi.BatteryCharging
}

// Status is a snapshot of headset state. Fields of unsupported features are zero.
type Status struct {
	Connected       bool
	Battery         int // percent
	BatteryStatus   BatteryStatus
	Firmware        string
	NoiseCancelling NoiseCancelling
	SidetoneMuted   bool
	Sidetone        int // percent
	MicIndicator    bool
	SleepEnabled    bool
	SleepTimeout    time.Duration
}

// Device is a hidraw node of a supported headset or receiver.
type Device struct {
	hidraw.Info
	Model    *Model
	Receiver bool
}

// Devices lists the supported headsets and receivers present on the system.
func Devices() ([]Device, error) {
	infos, err := hidraw.Enumerate("/sys", "/dev")
	if err != nil {
		return nil, err
	}
	var devices []Device
	for _, info := range infos {
		if info.VendorID != corsairVendorID {
			continue
		}
		model, receiver, ok := Lookup(info.ProductID)
		if !ok {
			continue
		}
		pages, err := hidraw.UsagePages(info.Descriptor)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", info.Path, err)
		}
		if slices.Contains(pages, bragiUsagePage) {
			devices = append(devices, Device{Info: info, Model: model, Receiver: receiver})
		}
	}
	return devices, nil
}

// Headset is an open connection to a headset, directly or through its receiver.
type Headset struct {
	Device
	client *bragi.Client
	target bragi.Target
}

// Open opens the hidraw node of d. A non-nil trace receives every report sent and received.
func Open(d Device, trace io.Writer) (*Headset, error) {
	file, err := hidraw.Open(d.Path)
	if err != nil {
		return nil, err
	}
	if trace != nil {
		return newHeadset(d, bragi.Trace(file, trace)), nil
	}
	return newHeadset(d, file), nil
}

func newHeadset(d Device, transport io.ReadWriteCloser) *Headset {
	h := &Headset{Device: d, client: bragi.NewClient(transport, requestTimeout), target: bragi.Self}
	if d.Receiver {
		h.target = bragi.Subdevice1
	}
	return h
}

// Close closes the device node.
func (h *Headset) Close() error {
	return h.client.Close()
}

// Notifications returns property change notifications from the receiver and headset.
// The channel is closed when the device goes away.
func (h *Headset) Notifications() <-chan bragi.Notification {
	return h.client.Notifications()
}

// Client returns the underlying protocol client for raw property access.
func (h *Headset) Client() *bragi.Client {
	return h.client
}

// Target returns the protocol target that addresses the headset.
func (h *Headset) Target() bragi.Target {
	return h.target
}

// Connected reports whether the headset is reachable.
func (h *Headset) Connected() (bool, error) {
	if !h.Receiver {
		return true, nil
	}
	bitmap, err := h.client.Get(bragi.Self, bragi.PropConnectedSubdevicesBitmap)
	if err != nil {
		return false, err
	}
	return bitmap&(1<<h.target) != 0, nil
}

// Status reads the current headset state.
func (h *Headset) Status() (Status, error) {
	var s Status
	var err error
	if s.Connected, err = h.Connected(); err != nil || !s.Connected {
		return s, err
	}
	get := func(p bragi.Property) uint32 {
		if err != nil {
			return 0
		}
		var v uint32
		v, err = h.client.Get(h.target, p)
		return v
	}

	s.Battery = int(get(bragi.PropBatteryChargeLevel) / 10)
	s.BatteryStatus = BatteryStatus(get(bragi.PropBatteryStatus))
	if h.Model.Has(FeatureNoiseCancelling) {
		s.NoiseCancelling = NoiseCancelling(get(bragi.PropActiveNoiseCancellationMode))
	}
	if h.Model.Has(FeatureSidetone) {
		s.SidetoneMuted = get(bragi.PropSidetoneMuted) != 0
		s.Sidetone = int(get(bragi.PropSidetoneLevel) / 10)
	}
	if h.Model.Has(FeatureMicIndicator) {
		s.MicIndicator = get(bragi.PropMicrophoneUnmutedIndication) != bragi.MicIndicationDisabled
	}
	if h.Model.Has(FeatureSleepTimer) {
		s.SleepEnabled = get(bragi.PropAutomaticSleepEnabled) != 0
		s.SleepTimeout = time.Duration(get(bragi.PropAutomaticSleepTimeout)) * time.Millisecond
	}
	if err != nil {
		return s, err
	}
	firmware, err := h.client.GetRaw(h.target, bragi.PropFirmwareVersion)
	if err != nil {
		return s, err
	}
	s.Firmware = fmt.Sprintf("%d.%d.%d", firmware[0], firmware[1], firmware[2])
	return s, nil
}

// SetNoiseCancelling selects the noise cancellation mode. Sidetone is muted when noise
// cancellation or transparency is enabled, as the two do not operate together.
func (h *Headset) SetNoiseCancelling(mode NoiseCancelling) error {
	if !h.Model.Has(FeatureNoiseCancelling) {
		return ErrUnsupported
	}
	return h.write(func() error {
		if mode != NoiseCancellingOff && h.Model.Has(FeatureSidetone) {
			if err := h.client.Set(h.target, bragi.PropSidetoneMuted, 1); err != nil {
				return err
			}
		}
		return h.client.Set(h.target, bragi.PropActiveNoiseCancellationMode, uint32(mode))
	})
}

// SetSidetone sets the sidetone level in percent; 0 mutes sidetone. Enabling sidetone
// turns noise cancellation off.
func (h *Headset) SetSidetone(percent int) error {
	if !h.Model.Has(FeatureSidetone) {
		return ErrUnsupported
	}
	if percent < 0 || percent > 100 {
		return fmt.Errorf("sidetone level %d outside 0-100", percent)
	}
	return h.write(func() error {
		if percent == 0 {
			return h.client.Set(h.target, bragi.PropSidetoneMuted, 1)
		}
		if h.Model.Has(FeatureNoiseCancelling) {
			err := h.client.Set(h.target, bragi.PropActiveNoiseCancellationMode, bragi.NoiseCancellationOff)
			if err != nil {
				return err
			}
		}
		if err := h.client.Set(h.target, bragi.PropSidetoneMuted, 0); err != nil {
			return err
		}
		return h.client.Set(h.target, bragi.PropSidetoneLevel, uint32(percent*10))
	})
}

// SetMicIndicator turns the light that shows an unmuted microphone on or off.
func (h *Headset) SetMicIndicator(on bool) error {
	if !h.Model.Has(FeatureMicIndicator) {
		return ErrUnsupported
	}
	value := bragi.MicIndicationDisabled
	if on {
		value = bragi.MicIndicationContinuous
	}
	return h.write(func() error {
		return h.client.Set(h.target, bragi.PropMicrophoneUnmutedIndication, value)
	})
}

// SetSleepTimer sets the idle time before the headset sleeps; 0 disables automatic sleep.
func (h *Headset) SetSleepTimer(timeout time.Duration) error {
	if !h.Model.Has(FeatureSleepTimer) {
		return ErrUnsupported
	}
	if timeout < 0 || timeout.Milliseconds() > int64(^uint32(0)) {
		return fmt.Errorf("sleep timeout %s out of range", timeout)
	}
	return h.write(func() error {
		if timeout == 0 {
			return h.client.Set(h.target, bragi.PropAutomaticSleepEnabled, 0)
		}
		if err := h.client.Set(h.target, bragi.PropAutomaticSleepEnabled, 1); err != nil {
			return err
		}
		return h.client.Set(h.target, bragi.PropAutomaticSleepTimeout, uint32(timeout.Milliseconds()))
	})
}

// write runs fn with the receiver and headset in host-controlled mode, which property
// writes require, and returns both to their previous mode afterwards.
func (h *Headset) write(fn func() error) error {
	connected, err := h.Connected()
	if err != nil {
		return err
	}
	if !connected {
		return ErrNotConnected
	}
	targets := []bragi.Target{bragi.Self}
	if h.target != bragi.Self {
		targets = append(targets, h.target)
	}
	return h.client.WithHostControl(targets, fn)
}
