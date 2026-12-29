// Command corsair-headset reads and changes the settings of Corsair headsets and shows them in a tray icon.
package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"corsair-headphone-utility/internal/bragi"
	"corsair-headphone-utility/internal/headset"
	"corsair-headphone-utility/internal/tray"
)

const usage = `Usage: corsair-headset [-device PATH] COMMAND [ARGUMENTS]

Commands:
  list                                   list supported devices
  status                                 show headset status
  set noise-cancelling off|on|transparency
  set sidetone PERCENT                   0 mutes sidetone
  set mic-indicator on|off               light while the microphone is unmuted
  set sleep MINUTES                      0 disables automatic sleep
  set lights on|off                      off stores dark lighting in the headset; on restores the saved lighting
  get PROPERTY [receiver]                read a property by name or number
  profile                                print the hardware profiles stored in the headset
  file ID [receiver]                     print a file from device storage by number
  tray                                   show the tray icon
  udev-rules                             print udev rules granting access to supported devices
  version                                print the program version

Options:
`

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

var errUsage = errors.New("invalid arguments")

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if !errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, "corsair-headset:", err)
		}
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("corsair-headset", flag.ContinueOnError)
	devicePath := flags.String("device", "", "hidraw `path` of the headset or receiver (default: first supported device)")
	debug := flags.Bool("debug", false, "log every HID report sent and received to standard error")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errUsage
	}
	args = flags.Args()
	if len(args) == 0 {
		flags.Usage()
		return errUsage
	}
	var trace io.Writer
	if *debug {
		trace = os.Stderr
	}
	open := func(fn func(*headset.Headset) error) error { return withHeadset(*devicePath, trace, fn) }
	command, params := args[0], args[1:]
	receiverArg := len(params) == 1 || len(params) == 2 && params[1] == "receiver"

	switch {
	case command == "list" && len(params) == 0:
		return list(out)
	case command == "udev-rules" && len(params) == 0:
		return udevRules(out)
	case command == "version" && len(params) == 0:
		_, err := fmt.Fprintln(out, version)
		return err
	case command == "tray" && len(params) == 0:
		tray.Run(*devicePath, trace)
		return nil
	case command == "status" && len(params) == 0:
		return open(func(h *headset.Headset) error { return status(h, out) })
	case command == "set" && len(params) == 2:
		return open(func(h *headset.Headset) error { return set(h, params[0], params[1]) })
	case command == "get" && receiverArg:
		return open(func(h *headset.Headset) error { return get(h, params, out) })
	case command == "file" && receiverArg:
		return open(func(h *headset.Headset) error { return file(h, params, out) })
	case command == "profile" && len(params) == 0:
		return open(func(h *headset.Headset) error { return profile(h, out) })
	}
	flags.Usage()
	return errUsage
}

func list(out io.Writer) error {
	devices, err := headset.Devices()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PATH\tUSB ID\tMODEL\tCONNECTION")
	for _, d := range devices {
		connection := "cable"
		if d.Receiver {
			connection = "receiver"
		}
		fmt.Fprintf(w, "%s\t%04x:%04x\t%s\t%s\n", d.Path, d.VendorID, d.ProductID, d.Model.Name, connection)
	}
	return w.Flush()
}

func udevRules(out io.Writer) error {
	fmt.Fprintln(out, "# Corsair headsets: give the logged-in user access to the HID control interface.")
	for _, m := range headset.Models {
		for _, pid := range append([]uint16{m.HeadsetPID}, m.ReceiverPIDs...) {
			_, err := fmt.Fprintf(out, "SUBSYSTEM==\"hidraw\", ATTRS{idVendor}==\"1b1c\", ATTRS{idProduct}==\"%04x\", TAG+=\"uaccess\"\n", pid)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func withHeadset(path string, trace io.Writer, fn func(*headset.Headset) error) error {
	devices, err := headset.Devices()
	if err != nil {
		return err
	}
	for _, d := range devices {
		if path != "" && d.Path != path {
			continue
		}
		h, err := headset.Open(d, trace)
		if err != nil {
			return err
		}
		return errors.Join(fn(h), h.Close())
	}
	if path != "" {
		return fmt.Errorf("%s is not a supported Corsair headset", path)
	}
	return errors.New("no supported Corsair headset found")
}

func status(h *headset.Headset, out io.Writer) error {
	s, err := h.Status()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "Device:\t%s (%s, %04x:%04x)\n", h.Path, h.Model.Name, h.VendorID, h.ProductID)
	if !s.Connected {
		fmt.Fprintln(w, "Connected:\tno")
		return w.Flush()
	}
	fmt.Fprintln(w, "Connected:\tyes")
	fmt.Fprintf(w, "Firmware:\t%s\n", s.Firmware)
	fmt.Fprintf(w, "Battery:\t%d%% (%s)\n", s.Battery, s.BatteryStatus)
	if h.Model.Has(headset.FeatureNoiseCancelling) {
		fmt.Fprintf(w, "Noise cancelling:\t%s\n", s.NoiseCancelling)
	}
	if h.Model.Has(headset.FeatureSidetone) {
		state := "on"
		if s.SidetoneMuted {
			state = "muted"
		}
		fmt.Fprintf(w, "Sidetone:\t%s, level %d%%\n", state, s.Sidetone)
	}
	if h.Model.Has(headset.FeatureMicIndicator) {
		fmt.Fprintf(w, "Mic indicator:\t%s\n", onOff(s.MicIndicator))
	}
	if h.Model.Has(headset.FeatureSleepTimer) {
		sleep := "off"
		if s.SleepEnabled {
			sleep = fmt.Sprintf("after %s", s.SleepTimeout)
		}
		fmt.Fprintf(w, "Automatic sleep:\t%s\n", sleep)
	}
	if h.Model.Has(headset.FeatureLighting) {
		off, err := h.LightsOff()
		if err != nil {
			return errors.Join(w.Flush(), err)
		}
		fmt.Fprintf(w, "Lights:\t%s\n", onOff(!off))
	}
	return w.Flush()
}

func set(h *headset.Headset, setting, value string) error {
	switch setting {
	case "noise-cancelling":
		mode, err := headset.ParseNoiseCancelling(value)
		if err != nil {
			return err
		}
		return h.SetNoiseCancelling(mode)
	case "sidetone":
		percent, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("sidetone level %q is not a number", value)
		}
		return h.SetSidetone(percent)
	case "mic-indicator":
		on, err := parseOnOff(value)
		if err != nil {
			return err
		}
		return h.SetMicIndicator(on)
	case "sleep":
		minutes, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("sleep time %q is not a number of minutes", value)
		}
		return h.SetSleepTimer(time.Duration(minutes) * time.Minute)
	case "lights":
		on, err := parseOnOff(value)
		if err != nil {
			return err
		}
		dir, err := headset.DefaultBackupDir()
		if err != nil {
			return err
		}
		if on {
			return h.RestoreLights(dir)
		}
		return h.TurnLightsOff(dir)
	}
	return fmt.Errorf("unknown setting %q", setting)
}

func get(h *headset.Headset, params []string, out io.Writer) error {
	property, err := bragi.ParseProperty(params[0])
	if err != nil {
		return err
	}
	target := h.Target()
	if len(params) == 2 {
		target = bragi.Self
	}
	payload, err := h.Client().GetRaw(target, property)
	if err != nil {
		return err
	}
	value := binary.LittleEndian.Uint32(payload)
	_, err = fmt.Fprintf(out, "%s = %d (%#x), payload % x\n", property, value, value, payload[:min(8, len(payload))])
	return err
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func parseOnOff(s string) (bool, error) {
	switch s {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, fmt.Errorf("expected on or off, got %q", s)
}
