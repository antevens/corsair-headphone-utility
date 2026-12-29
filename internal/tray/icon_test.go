package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func decode(t *testing.T, active bool, percent int, charging bool) image.Image {
	t.Helper()
	data, err := renderIcon(active, percent, charging)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != iconSize || img.Bounds().Dy() != iconSize {
		t.Fatalf("icon size = %v, want %dx%d", img.Bounds().Size(), iconSize, iconSize)
	}
	return img
}

func at(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

// Pixels lying entirely inside one shape, so anti-aliasing does not blend them.
var (
	earcupFrame    = image.Pt(6, 15)
	leftGaugeLow   = image.Pt(6, 26)
	leftGaugeHigh  = image.Pt(6, 18)
	rightGaugeLow  = image.Pt(25, 26)
	boltCentre     = image.Pt(15, 20)
	transparentTop = image.Pt(0, 0)
)

func TestRenderIconLevels(t *testing.T) {
	tests := []struct {
		percent int
		want    color.NRGBA
	}{
		{100, colorHigh},
		{30, colorLow},
		{5, colorCritical},
		{0, colorCritical},
	}
	for _, tt := range tests {
		img := decode(t, true, tt.percent, false)
		for _, p := range []image.Point{leftGaugeLow, rightGaugeLow} {
			if got := at(img, p.X, p.Y); got != tt.want {
				t.Errorf("%d%%: gauge at %v = %v, want %v", tt.percent, p, got, tt.want)
			}
		}
	}
	if got := at(decode(t, true, 50, false), leftGaugeHigh.X, leftGaugeHigh.Y); got != colorInside {
		t.Errorf("50%%: top of gauge = %v, want empty %v", got, colorInside)
	}
}

func TestRenderIconInactive(t *testing.T) {
	img := decode(t, false, 100, true)
	if got := at(img, earcupFrame.X, earcupFrame.Y); got != colorInactive {
		t.Errorf("earcup = %v, want %v", got, colorInactive)
	}
	if got := at(img, leftGaugeLow.X, leftGaugeLow.Y); got != colorInside {
		t.Errorf("gauge = %v, want empty %v", got, colorInside)
	}
	if got := at(img, boltCentre.X, boltCentre.Y); got.A != 0 {
		t.Errorf("bolt drawn while inactive: %v", got)
	}
}

func TestRenderIconCharging(t *testing.T) {
	if got := at(decode(t, true, 50, true), boltCentre.X, boltCentre.Y); got != colorBolt {
		t.Errorf("bolt centre = %v, want %v", got, colorBolt)
	}
	if got := at(decode(t, true, 50, false), boltCentre.X, boltCentre.Y); got.A != 0 {
		t.Errorf("bolt drawn while not charging: %v", got)
	}
}

func TestRenderIconTransparentBackground(t *testing.T) {
	if got := at(decode(t, true, 50, false), transparentTop.X, transparentTop.Y); got.A != 0 {
		t.Errorf("corner pixel = %v, want transparent", got)
	}
}
