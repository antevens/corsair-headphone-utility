// Package hidraw discovers and opens Linux hidraw devices.
package hidraw

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Info describes a hidraw device node.
type Info struct {
	Path       string // device node, e.g. /dev/hidraw1
	VendorID   uint16
	ProductID  uint16
	Name       string
	Descriptor []byte // HID report descriptor
}

var errTruncated = errors.New("hidraw: truncated report descriptor")

// Enumerate lists the hidraw devices registered under sysRoot (normally /sys)
// with device nodes under devRoot (normally /dev).
func Enumerate(sysRoot, devRoot string) ([]Info, error) {
	dir := filepath.Join(sysRoot, "class", "hidraw")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	infos := make([]Info, 0, len(entries))
	for _, entry := range entries {
		info, err := readInfo(filepath.Join(dir, entry.Name(), "device"))
		if err != nil {
			return nil, fmt.Errorf("hidraw: %s: %w", entry.Name(), err)
		}
		info.Path = filepath.Join(devRoot, entry.Name())
		infos = append(infos, info)
	}
	return infos, nil
}

// readInfo reads the HID identity and report descriptor of a sysfs HID device directory.
func readInfo(dir string) (Info, error) {
	var info Info
	file, err := os.Open(filepath.Join(dir, "uevent"))
	if err != nil {
		return info, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, _ := strings.Cut(scanner.Text(), "=")
		switch key {
		case "HID_ID":
			if info.VendorID, info.ProductID, err = parseHIDID(value); err != nil {
				return info, err
			}
		case "HID_NAME":
			info.Name = value
		}
	}
	if err := scanner.Err(); err != nil {
		return info, err
	}
	info.Descriptor, err = os.ReadFile(filepath.Join(dir, "report_descriptor"))
	return info, err
}

// parseHIDID parses a uevent HID_ID value of the form BUS:VENDOR:PRODUCT in hexadecimal.
func parseHIDID(value string) (vendor, product uint16, err error) {
	fields := strings.Split(value, ":")
	if len(fields) != 3 {
		return 0, 0, fmt.Errorf("malformed HID_ID %q", value)
	}
	v, err := strconv.ParseUint(fields[1], 16, 16)
	if err != nil {
		return 0, 0, fmt.Errorf("malformed HID_ID %q: %w", value, err)
	}
	p, err := strconv.ParseUint(fields[2], 16, 16)
	if err != nil {
		return 0, 0, fmt.Errorf("malformed HID_ID %q: %w", value, err)
	}
	return uint16(v), uint16(p), nil
}

// UsagePages returns the usage pages declared in a HID report descriptor, in order of appearance.
func UsagePages(desc []byte) ([]uint32, error) {
	var pages []uint32
	for i := 0; i < len(desc); {
		prefix := desc[i]
		if prefix == 0xfe { // long item: size byte, tag byte, data
			if i+2 >= len(desc) || i+3+int(desc[i+1]) > len(desc) {
				return nil, errTruncated
			}
			i += 3 + int(desc[i+1])
			continue
		}
		size := int(prefix & 0x03)
		if size == 3 {
			size = 4
		}
		if i+1+size > len(desc) {
			return nil, errTruncated
		}
		if prefix&0xfc == 0x04 { // global item, tag 0: usage page
			var page uint32
			for k := size; k > 0; k-- {
				page = page<<8 | uint32(desc[i+k])
			}
			pages = append(pages, page)
		}
		i += 1 + size
	}
	return pages, nil
}

// Open opens a hidraw device node. Each Read returns one input report, starting with its report ID.
func Open(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDWR, 0)
}
