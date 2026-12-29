package hwp

import (
	"bytes"
	"slices"
	"testing"

	"corsair-headphone-utility/internal/bragi"
)

// Fixture files as read from a Bragi device (OpenMouse-Project/mouse-protocol PR #333).
var (
	lightingList = []byte{0x69, 0x6c, 0x02, 0x00, 0x08, 0x00, 0x72, 0x6d, 0x08, 0x00, 0x76, 0x6d}
	staticBlue   = []byte{0x7e, 0x20, 0x01, 0x00, 0x00, 0x00, 0x01, 0x64, 0xff, 0x00, 0x00, 0x04, 0x00, 0x01, 0x02, 0x03}
)

func profileFile(active uint16, settings, lightings bragi.FileID, name string) []byte {
	data := make([]byte, profileNameOffset, profileNameOffset+len(name))
	data[0], data[1] = 0x1e, 0xf1
	data[2], data[3] = byte(active), byte(active>>8)
	data[8], data[9] = byte(settings), byte(settings>>8)
	data[12], data[13] = byte(lightings), byte(lightings>>8)
	data[30] = byte(len(name))
	return append(data, name...)
}

func TestParseProfile(t *testing.T) {
	got, err := ParseProfile(profileFile(0x017e, 0x6d9a, 0x6d99, "Scimitar RGB ELITE HW1\x00\x00"))
	if err != nil {
		t.Fatal(err)
	}
	want := Profile{Active: true, Settings: 0x6d9a, Lightings: 0x6d99, Name: "Scimitar RGB ELITE HW1"}
	if got != want {
		t.Errorf("ParseProfile() = %+v, want %+v", got, want)
	}
	if _, err := ParseProfile(lightingList); err == nil {
		t.Error("ParseProfile() accepted a lighting list")
	}
}

func TestParsePropertyMap(t *testing.T) {
	data := []byte{0x3d, 0xd4, 0x02, 0x00, 0x2f, 0x00, 0x00, 0x00, 0xff, 0x00, 0x02, 0x00, 0xe8, 0x03, 0x00, 0x00}
	got, err := ParsePropertyMap(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Setting{{0x2f, 0xff0000}, {bragi.PropBrightness, 1000}}
	if !slices.Equal(got, want) {
		t.Errorf("ParsePropertyMap() = %v, want %v", got, want)
	}
}

func TestLightingsList(t *testing.T) {
	got, err := ParseLightingsList(lightingList)
	if err != nil {
		t.Fatal(err)
	}
	want := []Layer{{8, 0x6d72}, {8, 0x6d76}}
	if !slices.Equal(got, want) {
		t.Errorf("ParseLightingsList() = %v, want %v", got, want)
	}
	if encoded := EncodeLightingsList(got); !bytes.Equal(encoded, lightingList) {
		t.Errorf("EncodeLightingsList() = % x, want % x", encoded, lightingList)
	}
}

func TestStaticColor(t *testing.T) {
	got, err := ParseStaticColor(staticBlue)
	if err != nil {
		t.Fatal(err)
	}
	if got.Opacity != 100 || got.R != 0 || got.G != 0 || got.B != 0xff || !slices.Equal(got.Zones, []uint8{0, 1, 2, 3}) {
		t.Errorf("ParseStaticColor() = %+v", got)
	}
	if encoded := EncodeStaticColor(got); !bytes.Equal(encoded, staticBlue) {
		t.Errorf("EncodeStaticColor() = % x, want % x", encoded, staticBlue)
	}
}

func TestMagicName(t *testing.T) {
	if got := MagicName(0xa402); got != "RainbowLighting" {
		t.Errorf("MagicName(0xa402) = %q", got)
	}
	if got := MagicName(0x4242); got != "Unknown(0x4242)" {
		t.Errorf("MagicName(0x4242) = %q", got)
	}
}
