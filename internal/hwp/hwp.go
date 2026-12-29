// Package hwp decodes and encodes the hardware profile files Bragi devices keep in storage.
//
// Every file starts with a little-endian 16-bit magic naming its type. A profile names its
// settings table (property values applied with the profile) and its lighting list; the
// lighting list names one file per lighting layer.
package hwp

import (
	"encoding/binary"
	"errors"
	"fmt"

	"corsair-headphone-utility/internal/bragi"
)

// File magics.
const (
	MagicProfilesList  uint16 = 0x0013
	MagicProfile       uint16 = 0xf11e
	MagicPropertyMap   uint16 = 0xd43d
	MagicLightingsList uint16 = 0x6c69
	MagicStaticColor   uint16 = 0x207e
)

var magicNames = map[uint16]string{
	MagicProfilesList:  "ProfilesList",
	MagicProfile:       "Profile",
	MagicPropertyMap:   "PropertyMap",
	MagicLightingsList: "LightingsList",
	MagicStaticColor:   "StaticColorLighting",
	0x0017:             "SequentialLighting",
	0x0018:             "ColorWarpLighting",
	0x0019:             "MarqueeLighting",
	0x001a:             "StrobingLighting",
	0x001b:             "ArcLighting",
	0x001c:             "HeartbeatLighting",
	0x001e:             "TemperatureLighting",
	0x0022:             "WaterColorLighting",
	0x0028:             "TypeWaveLighting",
	0x002c:             "SuperXLighting",
	0x002d:             "AssignmentMapV2",
	0x0031:             "WatercolorSpectrumLighting",
	0x0065:             "HorizonLighting",
	0x0075:             "AssignmentMapV3",
	0x0087:             "SolidLighting",
	0x03ac:             "TextAction",
	0x076e:             "RemapAction",
	0x09a2:             "RippleTypeLighting",
	0x0aae:             "RippleLighting",
	0x0baf:             "KeyMappings",
	0x1fea:             "WaveLighting",
	0x30ac:             "MacroAction",
	0x5ba1:             "SpiralLighting",
	0x7bff:             "ColorWaveLighting",
	0x90c0:             "VisorLighting",
	0xa07e:             "RainLighting",
	0xa402:             "RainbowLighting",
	0xa5fa:             "ColorShiftLighting",
	0xab5b:             "FileListing",
	0xab87:             "SpiralRainbowLighting",
	0xac3d:             "AssignmentMap",
	0xad4f:             "ColorPulseLighting",
	0xb10b:             "BlobContainer",
	0xb1f9:             "GradientTypeLighting",
	0xb94c:             "RainbowWaveLighting",
	0xebf4:             "GradientLighting",
}

var errShort = errors.New("hwp: file too short")

// Magic returns the type magic at the start of a file.
func Magic(data []byte) (uint16, error) {
	if len(data) < 2 {
		return 0, errShort
	}
	return binary.LittleEndian.Uint16(data), nil
}

// MagicName returns the type name for a magic.
func MagicName(magic uint16) string {
	if name, ok := magicNames[magic]; ok {
		return name
	}
	return fmt.Sprintf("Unknown(%#04x)", magic)
}

// header checks the magic and returns the 16-bit count that follows it.
func header(data []byte, magic uint16, entrySize int) (int, error) {
	got, err := Magic(data)
	if err != nil {
		return 0, err
	}
	if got != magic {
		return 0, fmt.Errorf("hwp: %s file has magic %#04x", MagicName(magic), got)
	}
	if len(data) < 4 {
		return 0, errShort
	}
	count := int(binary.LittleEndian.Uint16(data[2:4]))
	if len(data) < 4+count*entrySize {
		return 0, fmt.Errorf("hwp: %s file of %d bytes too short for %d entries", MagicName(magic), len(data), count)
	}
	return count, nil
}

// Profile is the decoded header of a profile file.
type Profile struct {
	Active    bool
	Settings  bragi.FileID // property map
	Lightings bragi.FileID // lighting list
	Name      string
}

const (
	profileActiveOffset    = 2
	profileSettingsOffset  = 8
	profileLightingsOffset = 12
	profileNameLenOffset   = 30
	profileNameOffset      = 32
)

// ParseProfile decodes a profile file.
func ParseProfile(data []byte) (Profile, error) {
	var p Profile
	magic, err := Magic(data)
	if err != nil {
		return p, err
	}
	if magic != MagicProfile {
		return p, fmt.Errorf("hwp: Profile file has magic %#04x", magic)
	}
	if len(data) < profileNameOffset {
		return p, errShort
	}
	p.Active = binary.LittleEndian.Uint16(data[profileActiveOffset:]) != 0
	p.Settings = bragi.FileID(binary.LittleEndian.Uint16(data[profileSettingsOffset:]))
	p.Lightings = bragi.FileID(binary.LittleEndian.Uint16(data[profileLightingsOffset:]))
	nameLen := int(binary.LittleEndian.Uint16(data[profileNameLenOffset:]))
	name := data[profileNameOffset:min(len(data), profileNameOffset+nameLen)]
	if end := indexZero(name); end >= 0 {
		name = name[:end]
	}
	p.Name = string(name)
	return p, nil
}

func indexZero(b []byte) int {
	for i, c := range b {
		if c == 0 {
			return i
		}
	}
	return -1
}

// Setting is a property value stored in a profile's property map.
type Setting struct {
	Property bragi.Property
	Value    uint32
}

// ParsePropertyMap decodes a property map file.
func ParsePropertyMap(data []byte) ([]Setting, error) {
	count, err := header(data, MagicPropertyMap, 6)
	if err != nil {
		return nil, err
	}
	settings := make([]Setting, count)
	for i := range settings {
		entry := data[4+6*i:]
		settings[i] = Setting{
			Property: bragi.Property(binary.LittleEndian.Uint16(entry)),
			Value:    binary.LittleEndian.Uint32(entry[2:]),
		}
	}
	return settings, nil
}

// Layer is an entry of a lighting list.
type Layer struct {
	Flags uint16
	File  bragi.FileID
}

// ParseLightingsList decodes a lighting list file.
func ParseLightingsList(data []byte) ([]Layer, error) {
	count, err := header(data, MagicLightingsList, 4)
	if err != nil {
		return nil, err
	}
	layers := make([]Layer, count)
	for i := range layers {
		entry := data[4+4*i:]
		layers[i] = Layer{
			Flags: binary.LittleEndian.Uint16(entry),
			File:  bragi.FileID(binary.LittleEndian.Uint16(entry[2:])),
		}
	}
	return layers, nil
}

// EncodeLightingsList encodes a lighting list file.
func EncodeLightingsList(layers []Layer) []byte {
	data := binary.LittleEndian.AppendUint16(nil, MagicLightingsList)
	data = binary.LittleEndian.AppendUint16(data, uint16(len(layers)))
	for _, l := range layers {
		data = binary.LittleEndian.AppendUint16(data, l.Flags)
		data = binary.LittleEndian.AppendUint16(data, uint16(l.File))
	}
	return data
}

// StaticColor is a lighting layer that shows one colour on a set of zones.
type StaticColor struct {
	Opacity uint8 // percent
	R, G, B uint8
	Zones   []uint8
}

// staticColorHeader holds the bytes between the magic and the opacity, as written by the
// device's own static colour layers.
var staticColorHeader = []byte{0x01, 0x00, 0x00, 0x00, 0x01}

const staticColorZonesOffset = 12

// ParseStaticColor decodes a static colour layer file.
func ParseStaticColor(data []byte) (StaticColor, error) {
	var s StaticColor
	magic, err := Magic(data)
	if err != nil {
		return s, err
	}
	if magic != MagicStaticColor {
		return s, fmt.Errorf("hwp: StaticColorLighting file has magic %#04x", magic)
	}
	if len(data) < staticColorZonesOffset {
		return s, errShort
	}
	s.Opacity = data[7]
	s.B, s.G, s.R = data[8], data[9], data[10]
	count := int(data[11])
	if len(data) < staticColorZonesOffset+count {
		return s, errShort
	}
	s.Zones = append([]uint8(nil), data[staticColorZonesOffset:staticColorZonesOffset+count]...)
	return s, nil
}

// EncodeStaticColor encodes a static colour layer file.
func EncodeStaticColor(s StaticColor) []byte {
	data := binary.LittleEndian.AppendUint16(nil, MagicStaticColor)
	data = append(data, staticColorHeader...)
	data = append(data, min(s.Opacity, 100), s.B, s.G, s.R, uint8(len(s.Zones)))
	return append(data, s.Zones...)
}
