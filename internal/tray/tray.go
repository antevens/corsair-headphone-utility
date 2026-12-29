// Package tray shows headset status and settings in a StatusNotifierItem tray icon.
package tray

import (
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"

	"corsair-headphone-utility/internal/headset"
)

const (
	pollInterval      = time.Minute
	reconnectInterval = 5 * time.Second
	// busName is owned on the session bus by the running tray icon, one per session.
	busName = "corsair_headset.Tray"
)

var (
	sidetoneLevels = []int{0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	sleepTimeouts  = []time.Duration{
		0, time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour,
	}
	errNoDevice = errors.New("no supported Corsair headset found")
	// ErrAlreadyRunning is returned by Run when the session already shows the tray icon.
	ErrAlreadyRunning = errors.New("the tray icon is already running in this session")
)

// Run shows the tray icon until Quit is chosen. devicePath selects a hidraw node;
// an empty path uses the first supported device. A non-nil trace receives every report.
func Run(devicePath string, trace io.Writer) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return fmt.Errorf("connecting to the session bus: %w", err)
	}
	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("requesting bus name %s: %w", busName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return ErrAlreadyRunning
	}
	a := &app{devicePath: devicePath, trace: trace, actions: make(chan func())}
	systray.Run(a.onReady, nil)
	return nil
}

// app owns the headset connection; all its methods except onReady run on the loop goroutine.
type app struct {
	devicePath string
	trace      io.Writer
	actions    chan func()
	hs         *headset.Headset
	status     headset.Status
	err        error
	// lightsKnown reports whether lightsOff reflects the connected headset; lightsErr is why not.
	lightsKnown bool
	lightsOff   bool
	lightsErr   error

	summary         *systray.MenuItem
	noiseCancelling *choice[headset.NoiseCancelling]
	sidetone        *choice[int]
	micIndicator    *systray.MenuItem
	sleep           *choice[time.Duration]
	lights          *systray.MenuItem
}

func (a *app) onReady() {
	systray.SetTitle("Corsair Headset")
	a.summary = systray.AddMenuItem("", "")
	a.summary.Disable()
	systray.AddSeparator()
	a.noiseCancelling = newChoice("Noise cancelling", headset.NoiseCancellingModes, noiseCancellingLabel, a.actions,
		func(mode headset.NoiseCancelling) {
			a.apply(func(h *headset.Headset) error { return h.SetNoiseCancelling(mode) })
		})
	a.sidetone = newChoice("Sidetone", sidetoneLevels, sidetoneLabel, a.actions, func(percent int) {
		a.apply(func(h *headset.Headset) error { return h.SetSidetone(percent) })
	})
	a.micIndicator = systray.AddMenuItemCheckbox("Mic indicator light", "Light up while the microphone is unmuted", false)
	go forward(a.micIndicator, a.actions, func() {
		a.apply(func(h *headset.Headset) error { return h.SetMicIndicator(!a.status.MicIndicator) })
	})
	a.sleep = newChoice("Automatic sleep", sleepTimeouts, sleepLabel, a.actions, func(timeout time.Duration) {
		a.apply(func(h *headset.Headset) error { return h.SetSleepTimer(timeout) })
	})
	a.lights = systray.AddMenuItemCheckbox("Lights", "Store dark lighting in the headset, or restore the saved lighting", false)
	go forward(a.lights, a.actions, a.toggleLights)
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")
	go func() {
		<-quit.ClickedCh
		systray.Quit()
	}()
	a.render()
	go a.loop()
}

func (a *app) loop() {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if a.hs == nil && !a.connect() {
			select {
			case <-time.After(reconnectInterval):
			case action := <-a.actions:
				action()
			}
			continue
		}
		select {
		case action := <-a.actions:
			action()
		case _, ok := <-a.hs.Notifications():
			if !ok {
				a.disconnect()
				continue
			}
			a.discardNotifications()
			a.refresh()
		case <-ticker.C:
			a.refresh()
		}
	}
}

// connect opens the configured or first supported device and reports whether it succeeded.
func (a *app) connect() bool {
	device, err := a.findDevice()
	if err == nil {
		a.hs, err = headset.Open(device, a.trace)
	}
	if err != nil {
		a.fail(err)
		return false
	}
	log.Printf("connected to %s (%s)", a.hs.Model.Name, a.hs.Path)
	a.err = nil
	a.refresh()
	return true
}

func (a *app) findDevice() (headset.Device, error) {
	devices, err := headset.Devices()
	if err != nil {
		return headset.Device{}, err
	}
	for _, d := range devices {
		if a.devicePath == "" || d.Path == a.devicePath {
			return d, nil
		}
	}
	return headset.Device{}, errNoDevice
}

func (a *app) disconnect() {
	log.Printf("lost %s (%s): %v", a.hs.Model.Name, a.hs.Path, a.hs.Client().Err())
	a.hs.Close()
	a.hs = nil
	a.status = headset.Status{}
	a.lightsKnown = false
	a.lightsErr = nil
	a.render()
}

// discardNotifications drops queued notifications; one refresh covers them all.
func (a *app) discardNotifications() {
	for {
		select {
		case _, ok := <-a.hs.Notifications():
			if !ok {
				return
			}
		default:
			return
		}
	}
}

func (a *app) refresh() {
	status, err := a.hs.Status()
	if err != nil {
		a.fail(err)
		return
	}
	a.status = status
	a.err = nil
	if !status.Connected {
		a.lightsKnown = false
	} else if !a.lightsKnown && a.hs.Model.Has(headset.FeatureLighting) {
		a.readLights()
	}
	a.render()
}

// readLights reads whether the headset's stored lighting is off. A failure disables the
// Lights item and is logged once per distinct message.
func (a *app) readLights() {
	off, err := a.hs.LightsOff()
	if err != nil && (a.lightsErr == nil || a.lightsErr.Error() != err.Error()) {
		log.Printf("reading lighting: %v", err)
	}
	a.lightsKnown = err == nil
	a.lightsOff = off
	a.lightsErr = err
}

// toggleLights stores dark lighting in the headset or restores the saved lighting.
func (a *app) toggleLights() {
	dir, err := headset.DefaultBackupDir()
	if err != nil {
		a.fail(err)
		return
	}
	off := a.lightsOff
	a.apply(func(h *headset.Headset) error {
		if off {
			return h.RestoreLights(dir)
		}
		return h.TurnLightsOff(dir)
	})
	if a.hs != nil && a.status.Connected {
		a.readLights()
		a.render()
	}
}

// apply runs a settings change and shows the resulting state.
func (a *app) apply(change func(*headset.Headset) error) {
	if a.hs == nil {
		return
	}
	err := change(a.hs)
	a.refresh()
	if err != nil {
		a.fail(err)
	}
}

// fail records an error for display, logging it once per distinct message.
func (a *app) fail(err error) {
	if a.err == nil || a.err.Error() != err.Error() {
		log.Print(err)
	}
	a.err = err
	a.render()
}

func (a *app) render() {
	active := a.hs != nil && a.status.Connected && a.err == nil
	icon, err := renderIcon(active, a.status.Battery, a.status.BatteryStatus.Charging())
	if err != nil {
		log.Printf("rendering icon: %v", err)
	} else {
		systray.SetIcon(icon)
	}
	summary := a.summaryText()
	systray.SetTooltip(summary)
	a.summary.SetTitle(summary)

	var model *headset.Model
	if a.hs != nil {
		model = a.hs.Model
	}
	has := func(f headset.Feature) bool { return model != nil && model.Has(f) }
	a.noiseCancelling.show(has(headset.FeatureNoiseCancelling), active)
	a.sidetone.show(has(headset.FeatureSidetone), active)
	a.sleep.show(has(headset.FeatureSleepTimer), active)
	showItem(a.micIndicator, has(headset.FeatureMicIndicator), active)
	showItem(a.lights, has(headset.FeatureLighting), active && a.lightsKnown)
	if a.lightsErr != nil {
		a.lights.SetTitle("Lights (unavailable)")
	} else {
		a.lights.SetTitle("Lights")
	}

	a.noiseCancelling.selectValue(a.status.NoiseCancelling)
	sidetone := a.status.Sidetone
	if a.status.SidetoneMuted {
		sidetone = 0
	}
	a.sidetone.selectValue(sidetone)
	sleep := a.status.SleepTimeout
	if !a.status.SleepEnabled {
		sleep = 0
	}
	a.sleep.selectValue(sleep)
	setChecked(a.micIndicator, a.status.MicIndicator)
	setChecked(a.lights, a.lightsKnown && !a.lightsOff)
}

func (a *app) summaryText() string {
	switch {
	case a.hs == nil && a.err != nil:
		return a.err.Error()
	case a.hs == nil:
		return "Searching for headset"
	case a.err != nil:
		return fmt.Sprintf("%s: %v", a.hs.Model.Name, a.err)
	case !a.status.Connected:
		return a.hs.Model.Name + ": headset off"
	}
	return fmt.Sprintf("%s: %d%% battery, %s", a.hs.Model.Name, a.status.Battery, a.status.BatteryStatus)
}

// choice is a submenu of mutually exclusive checkbox items.
type choice[T comparable] struct {
	menu   *systray.MenuItem
	items  []*systray.MenuItem
	values []T
}

func newChoice[T comparable](title string, values []T, label func(T) string, actions chan<- func(), selected func(T)) *choice[T] {
	c := &choice[T]{menu: systray.AddMenuItem(title, ""), values: values}
	for _, v := range values {
		item := c.menu.AddSubMenuItemCheckbox(label(v), "", false)
		c.items = append(c.items, item)
		go forward(item, actions, func() { selected(v) })
	}
	return c
}

func (c *choice[T]) show(visible, enabled bool) {
	showItem(c.menu, visible, enabled)
}

func (c *choice[T]) selectValue(v T) {
	for i, item := range c.items {
		setChecked(item, c.values[i] == v)
	}
}

// forward queues fn on actions each time item is clicked.
func forward(item *systray.MenuItem, actions chan<- func(), fn func()) {
	for range item.ClickedCh {
		actions <- fn
	}
}

func showItem(item *systray.MenuItem, visible, enabled bool) {
	if !visible {
		item.Hide()
		return
	}
	item.Show()
	if enabled {
		item.Enable()
	} else {
		item.Disable()
	}
}

func setChecked(item *systray.MenuItem, checked bool) {
	if checked {
		item.Check()
	} else {
		item.Uncheck()
	}
}

func noiseCancellingLabel(mode headset.NoiseCancelling) string {
	switch mode {
	case headset.NoiseCancellingOff:
		return "Off"
	case headset.NoiseCancellingOn:
		return "On"
	case headset.NoiseCancellingTransparency:
		return "Transparency"
	}
	return mode.String()
}

func sidetoneLabel(percent int) string {
	if percent == 0 {
		return "Off"
	}
	return fmt.Sprintf("%d%%", percent)
}

func sleepLabel(timeout time.Duration) string {
	if timeout == 0 {
		return "Never"
	}
	return fmt.Sprintf("After %d min", int(timeout.Minutes()))
}
