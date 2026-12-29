package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

const (
	// iconSize is the edge length of the tray icon in pixels.
	iconSize = 32
	// designSize is the edge length of the coordinate system the shapes are defined in.
	designSize = 32.0
	// samples is the number of anti-aliasing samples per pixel along each axis.
	samples = 4
	// edgeWidth is the width of the dark outline that keeps the icon visible on light panels.
	edgeWidth = 1.0
)

var (
	colorEdge     = color.NRGBA{0x20, 0x20, 0x20, 0xff}
	colorFrame    = color.NRGBA{0xee, 0xee, 0xee, 0xff}
	colorInactive = color.NRGBA{0x9e, 0x9e, 0x9e, 0xff}
	colorInside   = color.NRGBA{0x00, 0x00, 0x00, 0x80}
	colorHigh     = color.NRGBA{0x43, 0xa0, 0x47, 0xff}
	colorLow      = color.NRGBA{0xfb, 0x8c, 0x00, 0xff}
	colorCritical = color.NRGBA{0xe5, 0x39, 0x35, 0xff}
	colorBolt     = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// Headset geometry in design coordinates.
var (
	headband    = arc{cx: 16, cy: 17, inner: 9.5, outer: 13.5}
	leftEarcup  = roundRect{x0: 2, y0: 15, x1: 11, y1: 29, radius: 3}
	rightEarcup = roundRect{x0: 21, y0: 15, x1: 30, y1: 29, radius: 3}
	leftGauge   = roundRect{x0: 4, y0: 17, x1: 9, y1: 27, radius: 1.5}
	rightGauge  = roundRect{x0: 23, y0: 17, x1: 28, y1: 27, radius: 1.5}
	bolt        = polygon{{17, 14.5}, {13, 22}, {15.5, 22}, {14.5, 28}, {19, 20}, {16.5, 20}, {18.5, 14.5}}
)

// renderIcon draws the tray icon as a PNG.
func renderIcon(active bool, percent int, charging bool) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, rasterize(iconSize, iconLayers(active, percent, charging))); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// iconLayers describes a headset whose earcups show the battery level, with a bolt while
// charging. An inactive headset is grey with empty earcups.
func iconLayers(active bool, percent int, charging bool) []layer {
	frame := colorFrame
	if !active {
		frame = colorInactive
	}
	layers := []layer{
		{colorEdge, headband.grow(edgeWidth)},
		{colorEdge, leftEarcup.grow(edgeWidth)},
		{colorEdge, rightEarcup.grow(edgeWidth)},
		{frame, headband},
		{frame, leftEarcup},
		{frame, rightEarcup},
		{colorInside, leftGauge},
		{colorInside, rightGauge},
	}
	if active {
		percent = max(0, min(percent, 100))
		level := levelColor(percent)
		layers = append(layers, layer{level, leftGauge.fillFromBottom(percent)}, layer{level, rightGauge.fillFromBottom(percent)})
		if charging {
			layers = append(layers, layer{colorEdge, bolt.grow(edgeWidth)}, layer{colorBolt, bolt})
		}
	}
	return layers
}

// levelColor uses the battery thresholds iCUE shows as critical (10%) and low (33%).
func levelColor(percent int) color.NRGBA {
	switch {
	case percent <= 10:
		return colorCritical
	case percent <= 33:
		return colorLow
	}
	return colorHigh
}

// shape reports whether a point in design coordinates lies inside it.
type shape interface {
	contains(x, y float64) bool
}

// layer paints a shape; later layers replace earlier ones where they overlap.
type layer struct {
	color color.NRGBA
	shape shape
}

// rasterize renders layers into a size×size image, averaging samples×samples points per pixel.
func rasterize(size int, layers []layer) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := designSize / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/samples) * scale
					y := (float64(py) + (float64(sy)+0.5)/samples) * scale
					for i := len(layers) - 1; i >= 0; i-- {
						if layers[i].shape.contains(x, y) {
							c := layers[i].color
							alpha := float64(c.A)
							r += float64(c.R) * alpha
							g += float64(c.G) * alpha
							b += float64(c.B) * alpha
							a += alpha
							break
						}
					}
				}
			}
			if a == 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r / a)),
				G: uint8(math.Round(g / a)),
				B: uint8(math.Round(b / a)),
				A: uint8(math.Round(a / (samples * samples))),
			})
		}
	}
	return img
}

// arc is the upper half of a ring centred on (cx, cy).
type arc struct {
	cx, cy, inner, outer float64
}

func (a arc) contains(x, y float64) bool {
	d := math.Hypot(x-a.cx, y-a.cy)
	return y <= a.cy && d >= a.inner && d <= a.outer
}

func (a arc) grow(w float64) arc {
	return arc{cx: a.cx, cy: a.cy, inner: a.inner - w, outer: a.outer + w}
}

// roundRect is a rectangle with rounded corners.
type roundRect struct {
	x0, y0, x1, y1, radius float64
}

func (r roundRect) contains(x, y float64) bool {
	if x < r.x0 || x > r.x1 || y < r.y0 || y > r.y1 {
		return false
	}
	cx := min(max(x, r.x0+r.radius), r.x1-r.radius)
	cy := min(max(y, r.y0+r.radius), r.y1-r.radius)
	return math.Hypot(x-cx, y-cy) <= r.radius
}

func (r roundRect) grow(w float64) roundRect {
	return roundRect{x0: r.x0 - w, y0: r.y0 - w, x1: r.x1 + w, y1: r.y1 + w, radius: r.radius + w}
}

// fillFromBottom returns the part of r below the given fill level. The fill is at least
// minFill high so that the colour of a nearly empty battery stays visible.
func (r roundRect) fillFromBottom(percent int) shape {
	const minFill = 1.5
	top := r.y1 - minFill - (r.y1-r.y0-minFill)*float64(percent)/100
	return clipped{r, top}
}

// clipped is a shape restricted to points at or below the line y = top.
type clipped struct {
	shape shape
	top   float64
}

func (c clipped) contains(x, y float64) bool {
	return y >= c.top && c.shape.contains(x, y)
}

// polygon is a closed polygon filled with the even-odd rule.
type polygon [][2]float64

func (p polygon) contains(x, y float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		xi, yi, xj, yj := p[i][0], p[i][1], p[j][0], p[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

func (p polygon) grow(w float64) shape {
	return grownPolygon{p, w}
}

// grownPolygon is a polygon extended outward by a fixed distance.
type grownPolygon struct {
	polygon polygon
	width   float64
}

func (g grownPolygon) contains(x, y float64) bool {
	if g.polygon.contains(x, y) {
		return true
	}
	p := g.polygon
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if segmentDistance(x, y, p[j], p[i]) <= g.width {
			return true
		}
	}
	return false
}

// segmentDistance returns the distance from (x, y) to the segment a-b.
func segmentDistance(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		t = max(0, min(1, ((x-a[0])*dx+(y-a[1])*dy)/length))
	}
	return math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy))
}
