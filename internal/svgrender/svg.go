// Package svgrender provides a bounded, offline, pure-Go SVG vector rasterizer
// for previewing and diffing repository SVG icons, badges and diagrams without
// executing scripts, loading external resources or expanding custom XML entities.
package svgrender

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	// MaxSVGBytes caps the raw XML byte size accepted for SVG previewing.
	MaxSVGBytes = 512 << 10
	// MaxSVGElements caps the number of XML elements visited in one document.
	MaxSVGElements = 4096
	// MaxSVGPathSegments caps the number of flattened segments in one document.
	MaxSVGPathSegments = 16384
	// MaxSVGDepth caps nested <g>/<svg> group depth.
	MaxSVGDepth = 64
	// MaxSVGPixels caps logical width*height.
	MaxSVGPixels = 16 << 20
	// MaxSVGPixelOps bounds total inner pixel evaluations/blends per Render call
	// so pathological overlapping shapes or thousands of full-canvas diagonal
	// strokes always finish in milliseconds on the UI thread.
	MaxSVGPixelOps = 32 << 20
)

var (
	ErrTooLarge = errors.New("svg exceeds the 512 KiB preview limit")
	ErrNotSVG   = errors.New("not an svg document")
)

// Sniff reports whether data begins with an offline <svg> XML root element
// within MaxSVGBytes. HTML documents embedding inline <svg> return false so
// .html files continue to render as text/HTML source.
func Sniff(data []byte) bool {
	if len(data) == 0 || len(data) > MaxSVGBytes || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	dec := xml.NewDecoder(bytes.NewReader(stripBOM(data)))
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if se, ok := tok.(xml.StartElement); ok {
			return strings.EqualFold(se.Name.Local, "svg")
		}
	}
}

// DecodeConfig parses the root <svg> element's logical pixel dimensions and
// verifies that the XML document is well-formed.
func DecodeConfig(data []byte) (width, height int, err error) {
	if len(data) == 0 {
		return 0, 0, ErrNotSVG
	}
	if len(data) > MaxSVGBytes {
		return 0, 0, ErrTooLarge
	}
	dec := xml.NewDecoder(bytes.NewReader(stripBOM(data)))
	gotRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			if !gotRoot {
				return 0, 0, ErrNotSVG
			}
			return width, height, nil
		}
		if err != nil {
			return 0, 0, ErrNotSVG
		}
		se, ok := tok.(xml.StartElement)
		if !ok || gotRoot {
			continue
		}
		if !strings.EqualFold(se.Name.Local, "svg") {
			return 0, 0, ErrNotSVG
		}
		w, h, _, _, _, _, merr := rootMetrics(se.Attr)
		if merr != nil {
			return 0, 0, merr
		}
		width, height, gotRoot = w, h, true
	}
}

type affine struct {
	a, b, c, d, e, f float64
}

func identityAffine() affine { return affine{a: 1, d: 1} }

func (m affine) mul(n affine) affine {
	return affine{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

func (m affine) scaleFactor() float64 {
	sx := math.Hypot(m.a, m.b)
	sy := math.Hypot(m.c, m.d)
	return (sx + sy) * 0.5
}

type paintState struct {
	xform         affine
	fill          color.NRGBA
	hasFill       bool
	stroke        color.NRGBA
	hasStroke     bool
	strokeWidth   float64
	opacity       float64
	fillOpacity   float64
	strokeOpacity float64
	evenOdd       bool
	currentColor  color.NRGBA
}

type pt struct{ x, y float64 }

type subpath struct {
	pts    []pt
	closed bool
}

// Render rasterizes an SVG document into a bounded *image.RGBA whose longest
// side is at most maxSide pixels.
func Render(data []byte, maxSide int) (*image.RGBA, error) {
	if len(data) == 0 {
		return nil, ErrNotSVG
	}
	if len(data) > MaxSVGBytes {
		return nil, ErrTooLarge
	}
	if maxSide <= 0 {
		maxSide = 1024
	}
	dec := xml.NewDecoder(bytes.NewReader(stripBOM(data)))

	var (
		img       *image.RGBA
		stack     []paintState
		elemCount int
		segBudget = MaxSVGPathSegments
		opsBudget = MaxSVGPixelOps
		skipDepth int
	)

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse svg xml: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			elemCount++
			if elemCount > MaxSVGElements {
				if img != nil {
					return img, nil
				}
				return nil, errors.New("svg element limit exceeded")
			}
			tag := strings.ToLower(t.Name.Local)
			if skipDepth > 0 {
				skipDepth++
				continue
			}
			// Never render scripts, external images, defs, style, metadata, or foreign HTML.
			switch tag {
			case "defs", "clippath", "mask", "pattern", "lineargradient", "radialgradient",
				"filter", "style", "script", "foreignobject", "metadata", "title", "desc", "symbol", "marker", "image":
				skipDepth = 1
				continue
			}
			if img == nil {
				if tag != "svg" {
					return nil, ErrNotSVG
				}
				origW, origH, vbX, vbY, vbW, vbH, merr := rootMetrics(t.Attr)
				if merr != nil {
					return nil, merr
				}
				scale := 1.0
				if longest := max(origW, origH); longest > maxSide {
					scale = float64(maxSide) / float64(longest)
				}
				dw := max(1, int(math.Round(float64(origW)*scale)))
				dh := max(1, int(math.Round(float64(origH)*scale)))
				img = image.NewRGBA(image.Rect(0, 0, dw, dh))

				sx := float64(dw) / vbW
				sy := float64(dh) / vbH
				uni := math.Min(sx, sy)
				ox := (float64(dw)-vbW*uni)*0.5 - vbX*uni
				oy := (float64(dh)-vbH*uni)*0.5 - vbY*uni
				base := paintState{
					xform:         affine{a: uni, d: uni, e: ox, f: oy},
					fill:          color.NRGBA{R: 0, G: 0, B: 0, A: 255},
					hasFill:       true,
					strokeWidth:   1,
					opacity:       1,
					fillOpacity:   1,
					strokeOpacity: 1,
					currentColor:  color.NRGBA{R: 32, G: 34, B: 38, A: 255},
				}
				stack = append(stack, applyAttrs(base, t.Attr))
				continue
			}
			if len(stack) >= MaxSVGDepth {
				skipDepth = 1
				continue
			}
			st := applyAttrs(stack[len(stack)-1], t.Attr)
			stack = append(stack, st)

			var paths []subpath
			switch tag {
			case "g", "svg", "a":
				// Group container only.
			case "rect":
				paths = buildRect(t.Attr)
			case "circle":
				paths = buildEllipse(attrFloat(t.Attr, "cx", 0), attrFloat(t.Attr, "cy", 0), attrFloat(t.Attr, "r", 0), attrFloat(t.Attr, "r", 0))
			case "ellipse":
				paths = buildEllipse(attrFloat(t.Attr, "cx", 0), attrFloat(t.Attr, "cy", 0), attrFloat(t.Attr, "rx", 0), attrFloat(t.Attr, "ry", 0))
			case "line":
				x1, y1 := attrFloat(t.Attr, "x1", 0), attrFloat(t.Attr, "y1", 0)
				x2, y2 := attrFloat(t.Attr, "x2", 0), attrFloat(t.Attr, "y2", 0)
				paths = []subpath{{pts: []pt{{x1, y1}, {x2, y2}}, closed: false}}
			case "polyline":
				if pts := parsePoints(attrVal(t.Attr, "points")); len(pts) >= 2 {
					paths = []subpath{{pts: pts, closed: false}}
				}
			case "polygon":
				if pts := parsePoints(attrVal(t.Attr, "points")); len(pts) >= 3 {
					paths = []subpath{{pts: pts, closed: true}}
				}
			case "path":
				paths = parsePathD(attrVal(t.Attr, "d"), &segBudget)
			}
			if len(paths) > 0 && opsBudget > 0 {
				drawSubpaths(img, st, paths, &opsBudget)
			}
		case xml.EndElement:
			if skipDepth > 0 {
				skipDepth--
				continue
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if img == nil {
		return nil, ErrNotSVG
	}
	return img, nil
}

func stripBOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func clampIntFloor(v float64, lo, hi int) int {
	if !isFinite(v) {
		return lo
	}
	f := math.Floor(v)
	if f <= float64(lo) {
		return lo
	}
	if f >= float64(hi) {
		return hi
	}
	return int(f)
}

func clampIntCeil(v float64, lo, hi int) int {
	if !isFinite(v) {
		return hi
	}
	c := math.Ceil(v)
	if c <= float64(lo) {
		return lo
	}
	if c >= float64(hi) {
		return hi
	}
	return int(c)
}

func rootMetrics(attrs []xml.Attr) (w, h int, vbX, vbY, vbW, vbH float64, err error) {
	hasVB := false
	if vb := strings.TrimSpace(attrVal(attrs, "viewBox")); vb != "" {
		nums := parseNumbers(vb)
		if len(nums) == 4 && isFinite(nums[0]) && isFinite(nums[1]) && isFinite(nums[2]) && isFinite(nums[3]) && nums[2] > 0 && nums[3] > 0 {
			vbX, vbY, vbW, vbH = nums[0], nums[1], nums[2], nums[3]
			hasVB = true
		}
	}
	wf := parseLength(attrVal(attrs, "width"))
	hf := parseLength(attrVal(attrs, "height"))
	switch {
	case wf > 0 && hf > 0:
	case hasVB && wf > 0:
		hf = wf * (vbH / vbW)
	case hasVB && hf > 0:
		wf = hf * (vbW / vbH)
	case hasVB:
		wf, hf = vbW, vbH
	default:
		wf, hf = 256, 256
	}
	if !isFinite(wf) || !isFinite(hf) || wf <= 0 || hf <= 0 {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("invalid svg dimensions")
	}
	rw, rh := math.Round(wf), math.Round(hf)
	if !isFinite(rw) || !isFinite(rh) || rw > float64(MaxSVGPixels) || rh > float64(MaxSVGPixels) {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("svg dimensions exceed %d-pixel limit", MaxSVGPixels)
	}
	if !hasVB {
		vbX, vbY, vbW, vbH = 0, 0, wf, hf
	}
	w = max(1, int(rw))
	h = max(1, int(rh))
	if w <= 0 || h <= 0 || w > MaxSVGPixels/h {
		return 0, 0, 0, 0, 0, 0, fmt.Errorf("svg dimensions %dx%d exceed %d-pixel limit", w, h, MaxSVGPixels)
	}
	return w, h, vbX, vbY, vbW, vbH, nil
}

func parseNonNegLength(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || strings.HasSuffix(s, "%") {
		return 0, false
	}
	mult := 1.0
	for _, u := range []struct {
		suf string
		k   float64
	}{
		{"px", 1}, {"pt", 96.0 / 72.0}, {"pc", 16}, {"in", 96},
		{"cm", 96.0 / 2.54}, {"mm", 96.0 / 25.4}, {"em", 16}, {"rem", 16},
	} {
		if strings.HasSuffix(s, u.suf) {
			s = strings.TrimSpace(strings.TrimSuffix(s, u.suf))
			mult = u.k
			break
		}
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v < 0 || !isFinite(v) {
		return 0, false
	}
	res := v * mult
	if !isFinite(res) {
		return 0, false
	}
	return res, true
}

func parseLength(s string) float64 {
	v, ok := parseNonNegLength(s)
	if !ok || v <= 0 {
		return 0
	}
	return v
}

func applyAttrs(st paintState, attrs []xml.Attr) paintState {
	// Resolve color="..." first (both presentation attribute and inline style)
	// so fill="currentColor" and stroke="currentColor" on the same element use
	// the updated currentColor regardless of XML attribute order.
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, "color") {
			if c, has, ok := parseColor(a.Value, st.currentColor); ok && has {
				st.currentColor = c
			}
		}
	}
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, "style") {
			for _, decl := range strings.Split(a.Value, ";") {
				if k, v, ok := strings.Cut(decl, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "color") {
					if c, has, ok := parseColor(v, st.currentColor); ok && has {
						st.currentColor = c
					}
				}
			}
		}
	}

	applyKV := func(k, v string) {
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "color":
		case "fill":
			if c, has, ok := parseColor(v, st.currentColor); ok {
				st.fill, st.hasFill = c, has
			}
		case "stroke":
			if c, has, ok := parseColor(v, st.currentColor); ok {
				st.stroke, st.hasStroke = c, has
			}
		case "stroke-width":
			if f, ok := parseNonNegLength(v); ok {
				st.strokeWidth = f
			}
		case "opacity":
			if f, ok := parseUnitAlpha(v); ok {
				st.opacity *= f
			}
		case "fill-opacity":
			if f, ok := parseUnitAlpha(v); ok {
				st.fillOpacity = f
			}
		case "stroke-opacity":
			if f, ok := parseUnitAlpha(v); ok {
				st.strokeOpacity = f
			}
		case "fill-rule":
			st.evenOdd = strings.EqualFold(v, "evenodd")
		case "display":
			if strings.EqualFold(v, "none") {
				st.opacity = 0
			}
		case "visibility":
			if strings.EqualFold(v, "hidden") {
				st.opacity = 0
			}
		case "transform":
			st.xform = st.xform.mul(parseTransform(v))
		}
	}
	for _, a := range attrs {
		if !strings.EqualFold(a.Name.Local, "style") {
			applyKV(a.Name.Local, a.Value)
		}
	}
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, "style") {
			for _, decl := range strings.Split(a.Value, ";") {
				if k, v, ok := strings.Cut(decl, ":"); ok {
					applyKV(k, v)
				}
			}
		}
	}
	return st
}

func parseUnitAlpha(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return 0, false
		}
		return clamp01(v / 100), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) {
		return 0, false
	}
	return clamp01(v), true
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

var namedColors = map[string]color.NRGBA{
	"black": {0, 0, 0, 255}, "white": {255, 255, 255, 255}, "red": {255, 0, 0, 255},
	"green": {0, 128, 0, 255}, "blue": {0, 0, 255, 255}, "yellow": {255, 255, 0, 255},
	"cyan": {0, 255, 255, 255}, "aqua": {0, 255, 255, 255}, "magenta": {255, 0, 255, 255},
	"fuchsia": {255, 0, 255, 255}, "gray": {128, 128, 128, 255}, "grey": {128, 128, 128, 255},
	"silver": {192, 192, 192, 255}, "maroon": {128, 0, 0, 255}, "olive": {128, 128, 0, 255},
	"lime": {0, 255, 0, 255}, "teal": {0, 128, 128, 255}, "navy": {0, 0, 128, 255},
	"purple": {128, 0, 128, 255}, "orange": {255, 165, 0, 255}, "coral": {255, 127, 80, 255},
	"crimson": {220, 20, 60, 255}, "gold": {255, 215, 0, 255}, "indigo": {75, 0, 130, 255},
	"pink": {255, 192, 203, 255}, "salmon": {250, 128, 114, 255}, "skyblue": {135, 206, 235, 255},
	"slategray": {112, 128, 144, 255}, "slategrey": {112, 128, 144, 255},
	"steelblue": {70, 130, 180, 255}, "tomato": {255, 99, 71, 255}, "violet": {238, 130, 238, 255},
	"darkgray": {169, 169, 169, 255}, "darkgrey": {169, 169, 169, 255},
	"lightgray": {211, 211, 211, 255}, "lightgrey": {211, 211, 211, 255},
}

func parseColor(s string, cur color.NRGBA) (c color.NRGBA, has bool, ok bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	switch {
	case s == "" || s == "inherit":
		return color.NRGBA{}, false, false
	case s == "none" || s == "transparent":
		return color.NRGBA{}, false, true
	case s == "currentcolor":
		return cur, true, true
	case strings.HasPrefix(s, "url("):
		// Fallback tint for gradient paint servers so shapes remain visible.
		return color.NRGBA{R: 110, G: 130, B: 165, A: 220}, true, true
	case strings.HasPrefix(s, "#"):
		hex := s[1:]
		switch len(hex) {
		case 3:
			r, ok1 := hexNib(hex[0])
			g, ok2 := hexNib(hex[1])
			b, ok3 := hexNib(hex[2])
			if ok1 && ok2 && ok3 {
				return color.NRGBA{R: r * 17, G: g * 17, B: b * 17, A: 255}, true, true
			}
		case 4:
			r, ok1 := hexNib(hex[0])
			g, ok2 := hexNib(hex[1])
			b, ok3 := hexNib(hex[2])
			a, ok4 := hexNib(hex[3])
			if ok1 && ok2 && ok3 && ok4 {
				return color.NRGBA{R: r * 17, G: g * 17, B: b * 17, A: a * 17}, true, true
			}
		case 6:
			v, err := strconv.ParseUint(hex, 16, 32)
			if err == nil {
				return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true, true
			}
		case 8:
			v, err := strconv.ParseUint(hex, 16, 32)
			if err == nil {
				return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true, true
			}
		}
	case strings.HasPrefix(s, "rgb(") && strings.HasSuffix(s, ")"),
		strings.HasPrefix(s, "rgba(") && strings.HasSuffix(s, ")"):
		open := strings.IndexByte(s, '(')
		nums := parseNumbers(s[open+1 : len(s)-1])
		if len(nums) >= 3 {
			a := 255.0
			if len(nums) >= 4 {
				if nums[3] <= 1 {
					a = clamp01(nums[3]) * 255
				} else {
					a = math.Min(255, math.Max(0, nums[3]))
				}
			}
			return color.NRGBA{
				R: uint8(math.Min(255, math.Max(0, math.Round(nums[0])))),
				G: uint8(math.Min(255, math.Max(0, math.Round(nums[1])))),
				B: uint8(math.Min(255, math.Max(0, math.Round(nums[2])))),
				A: uint8(math.Round(a)),
			}, true, true
		}
	default:
		if nc, exists := namedColors[s]; exists {
			return nc, true, true
		}
	}
	return color.NRGBA{}, false, false
}

func hexNib(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

func parseTransform(s string) affine {
	m := identityAffine()
	for len(s) > 0 {
		s = strings.TrimSpace(s)
		open := strings.IndexByte(s, '(')
		closeIdx := strings.IndexByte(s, ')')
		if open <= 0 || closeIdx <= open {
			break
		}
		fn := strings.ToLower(strings.TrimSpace(s[:open]))
		args := parseNumbers(s[open+1 : closeIdx])
		s = strings.TrimLeft(s[closeIdx+1:], " ,")
		switch fn {
		case "translate":
			if len(args) >= 1 {
				ty := 0.0
				if len(args) >= 2 {
					ty = args[1]
				}
				m = m.mul(affine{a: 1, d: 1, e: args[0], f: ty})
			}
		case "scale":
			if len(args) >= 1 {
				sy := args[0]
				if len(args) >= 2 {
					sy = args[1]
				}
				m = m.mul(affine{a: args[0], d: sy})
			}
		case "rotate":
			if len(args) >= 1 {
				rad := args[0] * math.Pi / 180
				cs, sn := math.Cos(rad), math.Sin(rad)
				if len(args) >= 3 {
					cx, cy := args[1], args[2]
					m = m.mul(affine{a: 1, d: 1, e: cx, f: cy}).mul(affine{a: cs, b: sn, c: -sn, d: cs}).mul(affine{a: 1, d: 1, e: -cx, f: -cy})
				} else {
					m = m.mul(affine{a: cs, b: sn, c: -sn, d: cs})
				}
			}
		case "matrix":
			if len(args) >= 6 {
				m = m.mul(affine{a: args[0], b: args[1], c: args[2], d: args[3], e: args[4], f: args[5]})
			}
		}
	}
	return m
}

func attrVal(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

func attrFloat(attrs []xml.Attr, name string, def float64) float64 {
	v := strings.TrimSpace(attrVal(attrs, name))
	if v == "" {
		return def
	}
	if f := parseLength(v); f > 0 {
		return f
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

func parseNumbers(s string) []float64 {
	var out []float64
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		if s[i] == '+' || s[i] == '-' {
			i++
		}
		hasDot := false
		hasExp := false
		for i < len(s) {
			c := s[i]
			if c >= '0' && c <= '9' {
				i++
			} else if c == '.' && !hasDot && !hasExp {
				hasDot = true
				i++
			} else if (c == 'e' || c == 'E') && !hasExp && i > start {
				hasExp = true
				i++
				if i < len(s) && (s[i] == '+' || s[i] == '-') {
					i++
				}
			} else {
				break
			}
		}
		if i == start {
			i++
			continue
		}
		if v, err := strconv.ParseFloat(s[start:i], 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			out = append(out, v)
		}
	}
	return out
}

func parsePoints(s string) []pt {
	nums := parseNumbers(s)
	var pts []pt
	for i := 0; i+1 < len(nums); i += 2 {
		pts = append(pts, pt{nums[i], nums[i+1]})
	}
	return pts
}

func buildRect(attrs []xml.Attr) []subpath {
	x := attrFloat(attrs, "x", 0)
	y := attrFloat(attrs, "y", 0)
	w := attrFloat(attrs, "width", 0)
	h := attrFloat(attrs, "height", 0)
	if w <= 0 || h <= 0 {
		return nil
	}
	rx := attrFloat(attrs, "rx", 0)
	ry := attrFloat(attrs, "ry", 0)
	if rx > 0 && ry == 0 {
		ry = rx
	} else if ry > 0 && rx == 0 {
		rx = ry
	}
	rx = math.Min(rx, w*0.5)
	ry = math.Min(ry, h*0.5)
	if rx <= 0 || ry <= 0 {
		return []subpath{{
			pts:    []pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}},
			closed: true,
		}}
	}
	var pts []pt
	addCorner := func(cx, cy, startAng float64) {
		const steps = 6
		for k := 0; k <= steps; k++ {
			a := startAng + (math.Pi*0.5)*float64(k)/steps
			pts = append(pts, pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)})
		}
	}
	addCorner(x+w-rx, y+ry, -math.Pi*0.5)
	addCorner(x+w-rx, y+h-ry, 0)
	addCorner(x+rx, y+h-ry, math.Pi*0.5)
	addCorner(x+rx, y+ry, math.Pi)
	return []subpath{{pts: pts, closed: true}}
}

func buildEllipse(cx, cy, rx, ry float64) []subpath {
	if rx <= 0 || ry <= 0 {
		return nil
	}
	const steps = 36
	pts := make([]pt, steps)
	for i := 0; i < steps; i++ {
		a := 2 * math.Pi * float64(i) / steps
		pts[i] = pt{cx + rx*math.Cos(a), cy + ry*math.Sin(a)}
	}
	return []subpath{{pts: pts, closed: true}}
}

func parsePathD(d string, budget *int) []subpath {
	var (
		subpaths  []subpath
		cur       subpath
		cx, cy    float64
		sx, sy    float64
		lastCtrlX float64
		lastCtrlY float64
		prevCmd   byte
		i         int
	)
	flush := func() {
		if len(cur.pts) >= 2 {
			subpaths = append(subpaths, cur)
		}
		cur = subpath{}
	}
	addPt := func(x, y float64) {
		if *budget <= 0 {
			return
		}
		*budget--
		cur.pts = append(cur.pts, pt{x, y})
		cx, cy = x, y
	}
	skipSep := func() {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\t' || d[i] == '\n' || d[i] == '\r') {
			i++
		}
	}
	readNum := func() (float64, bool) {
		skipSep()
		if i >= len(d) {
			return 0, false
		}
		start := i
		if d[i] == '+' || d[i] == '-' {
			i++
		}
		hasDot, hasExp, digits := false, false, false
		for i < len(d) {
			c := d[i]
			if c >= '0' && c <= '9' {
				digits = true
				i++
			} else if c == '.' && !hasDot && !hasExp {
				hasDot = true
				i++
			} else if (c == 'e' || c == 'E') && digits && !hasExp {
				hasExp = true
				i++
				if i < len(d) && (d[i] == '+' || d[i] == '-') {
					i++
				}
			} else {
				break
			}
		}
		if !digits {
			i = start
			return 0, false
		}
		v, err := strconv.ParseFloat(d[start:i], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	}
	readFlag := func() (bool, bool) {
		skipSep()
		if i < len(d) && (d[i] == '0' || d[i] == '1') {
			f := d[i] == '1'
			i++
			return f, true
		}
		return false, false
	}

	var cmd byte
	for i < len(d) && *budget > 0 {
		skipSep()
		if i >= len(d) {
			break
		}
		if isCmd(d[i]) {
			cmd = d[i]
			i++
		} else if cmd == 0 {
			break
		}
		switch cmd {
		case 'M', 'm':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				cmd = 0
				continue
			}
			if cmd == 'm' {
				x += cx
				y += cy
			}
			flush()
			addPt(x, y)
			sx, sy = x, y
			if cmd == 'M' {
				cmd = 'L'
			} else {
				cmd = 'l'
			}
			prevCmd = 'M'
		case 'L', 'l':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				cmd = 0
				continue
			}
			if cmd == 'l' {
				x += cx
				y += cy
			}
			addPt(x, y)
			prevCmd = 'L'
		case 'H', 'h':
			x, ok := readNum()
			if !ok {
				cmd = 0
				continue
			}
			if cmd == 'h' {
				x += cx
			}
			addPt(x, cy)
			prevCmd = 'H'
		case 'V', 'v':
			y, ok := readNum()
			if !ok {
				cmd = 0
				continue
			}
			if cmd == 'v' {
				y += cy
			}
			addPt(cx, y)
			prevCmd = 'V'
		case 'C', 'c':
			x1, ok1 := readNum()
			y1, ok2 := readNum()
			x2, ok3 := readNum()
			y2, ok4 := readNum()
			x, ok5 := readNum()
			y, ok6 := readNum()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
				cmd = 0
				continue
			}
			if cmd == 'c' {
				x1, y1 = x1+cx, y1+cy
				x2, y2 = x2+cx, y2+cy
				x, y = x+cx, y+cy
			}
			flattenCubic(cx, cy, x1, y1, x2, y2, x, y, addPt)
			lastCtrlX, lastCtrlY = x2, y2
			prevCmd = 'C'
		case 'S', 's':
			x2, ok1 := readNum()
			y2, ok2 := readNum()
			x, ok3 := readNum()
			y, ok4 := readNum()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				cmd = 0
				continue
			}
			if cmd == 's' {
				x2, y2 = x2+cx, y2+cy
				x, y = x+cx, y+cy
			}
			x1, y1 := cx, cy
			if prevCmd == 'C' || prevCmd == 'S' {
				x1, y1 = 2*cx-lastCtrlX, 2*cy-lastCtrlY
			}
			flattenCubic(cx, cy, x1, y1, x2, y2, x, y, addPt)
			lastCtrlX, lastCtrlY = x2, y2
			prevCmd = 'S'
		case 'Q', 'q':
			x1, ok1 := readNum()
			y1, ok2 := readNum()
			x, ok3 := readNum()
			y, ok4 := readNum()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				cmd = 0
				continue
			}
			if cmd == 'q' {
				x1, y1 = x1+cx, y1+cy
				x, y = x+cx, y+cy
			}
			flattenQuad(cx, cy, x1, y1, x, y, addPt)
			lastCtrlX, lastCtrlY = x1, y1
			prevCmd = 'Q'
		case 'T', 't':
			x, ok1 := readNum()
			y, ok2 := readNum()
			if !ok1 || !ok2 {
				cmd = 0
				continue
			}
			if cmd == 't' {
				x, y = x+cx, y+cy
			}
			x1, y1 := cx, cy
			if prevCmd == 'Q' || prevCmd == 'T' {
				x1, y1 = 2*cx-lastCtrlX, 2*cy-lastCtrlY
			}
			flattenQuad(cx, cy, x1, y1, x, y, addPt)
			lastCtrlX, lastCtrlY = x1, y1
			prevCmd = 'T'
		case 'A', 'a':
			rx, ok1 := readNum()
			ry, ok2 := readNum()
			rot, ok3 := readNum()
			largeArc, ok4 := readFlag()
			sweep, ok5 := readFlag()
			x, ok6 := readNum()
			y, ok7 := readNum()
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
				cmd = 0
				continue
			}
			if cmd == 'a' {
				x, y = x+cx, y+cy
			}
			flattenArc(cx, cy, rx, ry, rot, largeArc, sweep, x, y, addPt)
			prevCmd = 'A'
		case 'Z', 'z':
			cur.closed = true
			if cx != sx || cy != sy {
				addPt(sx, sy)
			}
			flush()
			cx, cy = sx, sy
			cmd = 0
			prevCmd = 'Z'
		default:
			cmd = 0
		}
	}
	flush()
	return subpaths
}

func isCmd(b byte) bool {
	switch b {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}

func flattenCubic(x0, y0, x1, y1, x2, y2, x3, y3 float64, add func(float64, float64)) {
	const steps = 12
	for k := 1; k <= steps; k++ {
		t := float64(k) / steps
		mt := 1 - t
		x := mt*mt*mt*x0 + 3*mt*mt*t*x1 + 3*mt*t*t*x2 + t*t*t*x3
		y := mt*mt*mt*y0 + 3*mt*mt*t*y1 + 3*mt*t*t*y2 + t*t*t*y3
		add(x, y)
	}
}

func flattenQuad(x0, y0, x1, y1, x2, y2 float64, add func(float64, float64)) {
	const steps = 10
	for k := 1; k <= steps; k++ {
		t := float64(k) / steps
		mt := 1 - t
		x := mt*mt*x0 + 2*mt*t*x1 + t*t*x2
		y := mt*mt*y0 + 2*mt*t*y1 + t*t*y2
		add(x, y)
	}
}

func flattenArc(x1, y1, rx, ry, phiDeg float64, largeArc, sweep bool, x2, y2 float64, add func(float64, float64)) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 || (x1 == x2 && y1 == y2) {
		add(x2, y2)
		return
	}
	phi := phiDeg * math.Pi / 180
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx2, dy2 := (x1-x2)*0.5, (y1-y2)*0.5
	x1p := cosPhi*dx2 + sinPhi*dy2
	y1p := -sinPhi*dx2 + cosPhi*dy2

	lam := (x1p*x1p)/(rx*rx) + (y1p*y1p)/(ry*ry)
	if lam > 1 {
		s := math.Sqrt(lam)
		rx *= s
		ry *= s
	}
	num := math.Max(0, rx*rx*ry*ry-rx*rx*y1p*y1p-ry*ry*x1p*x1p)
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	sq := 0.0
	if den > 0 {
		sq = math.Sqrt(num / den)
	}
	if largeArc == sweep {
		sq = -sq
	}
	cxp := sq * rx * y1p / ry
	cyp := -sq * ry * x1p / rx
	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)*0.5
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)*0.5

	vecAngle := func(ux, uy, vx, vy float64) float64 {
		dot := ux*vx + uy*vy
		det := ux*vy - uy*vx
		return math.Atan2(det, dot)
	}
	theta1 := vecAngle(1, 0, (x1p-cxp)/rx, (y1p-cyp)/ry)
	dtheta := vecAngle((x1p-cxp)/rx, (y1p-cyp)/ry, (-x1p-cxp)/rx, (-y1p-cyp)/ry)
	if !sweep && dtheta > 0 {
		dtheta -= 2 * math.Pi
	} else if sweep && dtheta < 0 {
		dtheta += 2 * math.Pi
	}
	steps := max(6, min(32, int(math.Ceil(math.Abs(dtheta)/(math.Pi/12)))))
	for k := 1; k <= steps; k++ {
		ang := theta1 + dtheta*float64(k)/float64(steps)
		xr, yr := rx*math.Cos(ang), ry*math.Sin(ang)
		add(cosPhi*xr-sinPhi*yr+cx, sinPhi*xr+cosPhi*yr+cy)
	}
}

func drawSubpaths(img *image.RGBA, st paintState, paths []subpath, opsBudget *int) {
	if st.opacity <= 0 || *opsBudget <= 0 {
		return
	}
	scale := st.xform.scaleFactor()
	if !isFinite(scale) {
		return
	}
	// Transform all vertices into device coordinates once, dropping any subpath
	// whose coordinates overflow to NaN/Inf.
	xpaths := make([]subpath, 0, len(paths))
	for _, sp := range paths {
		pts := make([]pt, len(sp.pts))
		valid := true
		for j, p := range sp.pts {
			x, y := st.xform.apply(p.x, p.y)
			if !isFinite(x) || !isFinite(y) {
				valid = false
				break
			}
			pts[j] = pt{x: x, y: y}
		}
		if valid {
			xpaths = append(xpaths, subpath{pts: pts, closed: sp.closed})
		}
	}
	if len(xpaths) == 0 {
		return
	}

	if st.hasFill && *opsBudget > 0 {
		fc := st.fill
		fa := clamp01(float64(fc.A) / 255.0 * st.opacity * st.fillOpacity)
		if fa > 0 {
			fc.A = uint8(math.Round(fa * 255))
			fillPolygon2x2(img, xpaths, fc, st.evenOdd, opsBudget)
		}
	}
	if st.hasStroke && st.strokeWidth > 0 && *opsBudget > 0 {
		sc := st.stroke
		sa := clamp01(float64(sc.A) / 255.0 * st.opacity * st.strokeOpacity)
		sw := st.strokeWidth * scale
		if isFinite(sw) && sa > 0 && sw > 0.05 {
			sc.A = uint8(math.Round(sa * 255))
			strokePaths(img, xpaths, sc, math.Max(0.75, sw), opsBudget)
		}
	}
}

type edge struct {
	x0, y0, x1, y1 float64
	dir            int
}

func fillPolygon2x2(img *image.RGBA, paths []subpath, col color.NRGBA, evenOdd bool, opsBudget *int) {
	b := img.Bounds()
	var edges []edge
	minY, maxY := float64(b.Max.Y), float64(b.Min.Y)
	for _, sp := range paths {
		if len(sp.pts) < 3 {
			continue
		}
		n := len(sp.pts)
		for i := 0; i < n; i++ {
			p0 := sp.pts[i]
			p1 := sp.pts[(i+1)%n]
			if !sp.closed && i == n-1 && (p0 == sp.pts[0]) {
				continue
			}
			if p0.y == p1.y {
				continue
			}
			e := edge{x0: p0.x, y0: p0.y, x1: p1.x, y1: p1.y, dir: 1}
			if p0.y > p1.y {
				e = edge{x0: p1.x, y0: p1.y, x1: p0.x, y1: p0.y, dir: -1}
			}
			minY = math.Min(minY, e.y0)
			maxY = math.Max(maxY, e.y1)
			edges = append(edges, e)
		}
	}
	if len(edges) == 0 || maxY < float64(b.Min.Y) || minY >= float64(b.Max.Y) {
		return
	}
	yStart := clampIntFloor(minY, b.Min.Y, b.Max.Y-1)
	yEnd := clampIntCeil(maxY, b.Min.Y, b.Max.Y-1)

	type xCross struct {
		x   float64
		dir int
	}
	var xs []xCross
	covRow := make([]uint8, b.Dx())
	subOffsets := [2]float64{0.25, 0.75}

	for py := yStart; py <= yEnd; py++ {
		if *opsBudget <= 0 {
			return
		}
		clear(covRow)
		touched := false
		for _, syOff := range subOffsets {
			sy := float64(py) + syOff
			xs = xs[:0]
			for _, e := range edges {
				if sy >= e.y0 && sy < e.y1 {
					t := (sy - e.y0) / (e.y1 - e.y0)
					xc := e.x0 + t*(e.x1-e.x0)
					if isFinite(xc) {
						xs = append(xs, xCross{x: xc, dir: e.dir})
					}
				}
			}
			if len(xs) < 2 {
				continue
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
			winding := 0
			spanStart := 0.0
			inFill := false
			for _, c := range xs {
				prevFill := inFill
				if evenOdd {
					winding ^= 1
					inFill = winding != 0
				} else {
					winding += c.dir
					inFill = winding != 0
				}
				if !prevFill && inFill {
					spanStart = c.x
				} else if prevFill && !inFill {
					if c.x < float64(b.Min.X) || spanStart >= float64(b.Max.X) {
						continue
					}
					x0 := clampIntFloor(spanStart, b.Min.X, b.Max.X-1)
					x1 := clampIntCeil(c.x, b.Min.X, b.Max.X-1)
					for px := x0; px <= x1; px++ {
						if *opsBudget <= 0 {
							break
						}
						*opsBudget--
						for _, sxOff := range subOffsets {
							sx := float64(px) + sxOff
							if sx >= spanStart && sx < c.x {
								covRow[px-b.Min.X]++
								touched = true
							}
						}
					}
				}
			}
		}
		if !touched {
			continue
		}
		for i, cov := range covRow {
			if cov == 0 {
				continue
			}
			c := col
			c.A = uint8((uint32(col.A) * uint32(cov)) / 4)
			blendPixel(img, b.Min.X+i, py, c)
		}
	}
}

func strokeSegment(img *image.RGBA, b image.Rectangle, p0, p1 pt, col color.NRGBA, rad, aa float64, opsBudget *int) {
	if *opsBudget <= 0 {
		return
	}
	loX, hiX := math.Min(p0.x, p1.x)-aa, math.Max(p0.x, p1.x)+aa
	loY, hiY := math.Min(p0.y, p1.y)-aa, math.Max(p0.y, p1.y)+aa
	if hiX < float64(b.Min.X) || loX >= float64(b.Max.X) || hiY < float64(b.Min.Y) || loY >= float64(b.Max.Y) {
		return
	}
	minX := clampIntFloor(loX, b.Min.X, b.Max.X-1)
	maxX := clampIntCeil(hiX, b.Min.X, b.Max.X-1)
	minY := clampIntFloor(loY, b.Min.Y, b.Max.Y-1)
	maxY := clampIntCeil(hiY, b.Min.Y, b.Max.Y-1)
	vx, vy := p1.x-p0.x, p1.y-p0.y
	lenSq := vx*vx + vy*vy
	absVy := math.Abs(vy)
	halfSpan := 0.0
	if absVy > 1e-6 {
		halfSpan = aa * math.Sqrt(lenSq) / absVy
	}
	for py := minY; py <= maxY; py++ {
		if *opsBudget <= 0 {
			return
		}
		cy := float64(py) + 0.5
		rowMinX, rowMaxX := minX, maxX
		if absVy > 1e-6 {
			xAtY := p0.x + (cy-p0.y)*(vx/vy)
			if xAtY+halfSpan < float64(minX) || xAtY-halfSpan > float64(maxX) {
				continue
			}
			rowMinX = clampIntFloor(xAtY-halfSpan, minX, maxX)
			rowMaxX = clampIntCeil(xAtY+halfSpan, minX, maxX)
		}
		for px := rowMinX; px <= rowMaxX; px++ {
			if *opsBudget <= 0 {
				return
			}
			*opsBudget--
			cx := float64(px) + 0.5
			t := 0.0
			if lenSq > 1e-9 {
				t = clamp01(((cx-p0.x)*vx + (cy-p0.y)*vy) / lenSq)
			}
			dx := cx - (p0.x + t*vx)
			dy := cy - (p0.y + t*vy)
			dist := math.Hypot(dx, dy)
			if dist >= rad+0.5 {
				continue
			}
			cov := clamp01(rad + 0.5 - dist)
			c := col
			c.A = uint8(math.Round(float64(col.A) * cov))
			blendPixel(img, px, py, c)
		}
	}
}

func strokePaths(img *image.RGBA, paths []subpath, col color.NRGBA, width float64, opsBudget *int) {
	b := img.Bounds()
	rad := width * 0.5
	aa := rad + 0.75
	for _, sp := range paths {
		if *opsBudget <= 0 {
			return
		}
		for i := 0; i+1 < len(sp.pts); i++ {
			strokeSegment(img, b, sp.pts[i], sp.pts[i+1], col, rad, aa, opsBudget)
		}
		if sp.closed && len(sp.pts) >= 2 && sp.pts[len(sp.pts)-1] != sp.pts[0] {
			strokeSegment(img, b, sp.pts[len(sp.pts)-1], sp.pts[0], col, rad, aa, opsBudget)
		}
	}
}

func blendPixel(img *image.RGBA, x, y int, src color.NRGBA) {
	if src.A == 0 {
		return
	}
	off := img.PixOffset(x, y)
	sa := uint32(src.A)
	sr := (uint32(src.R) * sa) / 255
	sg := (uint32(src.G) * sa) / 255
	sb := (uint32(src.B) * sa) / 255
	inv := 255 - sa
	img.Pix[off+0] = uint8(min(255, sr+(uint32(img.Pix[off+0])*inv)/255))
	img.Pix[off+1] = uint8(min(255, sg+(uint32(img.Pix[off+1])*inv)/255))
	img.Pix[off+2] = uint8(min(255, sb+(uint32(img.Pix[off+2])*inv)/255))
	img.Pix[off+3] = uint8(min(255, sa+(uint32(img.Pix[off+3])*inv)/255))
}
