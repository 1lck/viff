package svgrender

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSniffDecodeConfigAndRender(t *testing.T) {
	doc := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 48" width="64" height="48">
  <script>alert("ignored")</script>
  <rect x="4" y="4" width="56" height="40" rx="6" fill="#2563eb"/>
  <circle cx="24" cy="24" r="10" fill="#ffffff"/>
  <path d="M 36 16 L 52 24 L 36 32 Z" fill="orange" stroke="#000" stroke-width="2"/>
</svg>`)

	if !Sniff(doc) {
		t.Fatal("expected Sniff(doc) = true")
	}
	if Sniff([]byte("<html><body><svg></svg></body></html>")) {
		t.Fatal("HTML document must not sniff as root SVG")
	}

	w, h, err := DecodeConfig(doc)
	if err != nil || w != 64 || h != 48 {
		t.Fatalf("DecodeConfig = (%d, %d, %v), want (64, 48, nil)", w, h, err)
	}

	img, err := Render(doc, 256)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 {
		t.Fatalf("Render bounds = %v, want 64x48", img.Bounds())
	}
	// Center of white circle at (24, 24) must be white; rect corner (10, 10) must be blue.
	whitePx := img.RGBAAt(24, 24)
	if whitePx.R < 240 || whitePx.G < 240 || whitePx.B < 240 || whitePx.A != 255 {
		t.Fatalf("circle pixel at (24,24) = %+v, want white", whitePx)
	}
	bluePx := img.RGBAAt(10, 10)
	if bluePx.B < 200 || bluePx.R > 60 || bluePx.A != 255 {
		t.Fatalf("rect pixel at (10,10) = %+v, want #2563eb blue", bluePx)
	}

	// Oversized input (> MaxSVGBytes) must be rejected cleanly.
	huge := append([]byte(`<svg width="10" height="10"><!--`), bytes.Repeat([]byte("a"), MaxSVGBytes)...)
	if Sniff(huge) {
		t.Fatal("oversized SVG must not sniff true")
	}
	if _, err := Render(huge, 256); err == nil {
		t.Fatal("oversized SVG must fail Render")
	}
}

func TestStrokedClosedPrimitivesOverflowAndPerformanceBudget(t *testing.T) {
	// 1. Stroked closed <rect>, rounded <rect rx="3">, <circle>, <polygon>,
	// stroke="currentColor" before color="...", and stroke-width="0px".
	stroked := []byte(`<svg viewBox="0 0 64 24" width="64" height="24">
  <rect x="4" y="4" width="16" height="16" fill="none" stroke="currentColor" color="#ff0000" stroke-width="2"/>
  <rect x="24" y="4" width="16" height="16" rx="3" fill="none" stroke="#00ff00" stroke-width="2"/>
  <circle cx="52" cy="12" r="8" fill="none" stroke="#0000ff" stroke-width="2"/>
  <polygon points="2,2 10,2 6,10" fill="none" stroke="#ff00ff" stroke-width="0px"/>
</svg>`)
	img, err := Render(stroked, 256)
	if err != nil {
		t.Fatalf("Render stroked shapes: %v", err)
	}
	// Stroked rect left closing edge at (4, 12) must be red (with color after stroke="currentColor").
	if px := img.RGBAAt(4, 12); px.R < 180 || px.A < 180 {
		t.Fatalf("stroked rect left closing edge (4,12) = %+v, want opaque red", px)
	}
	// Rounded rect top closing edge at (32, 4) must be green.
	if px := img.RGBAAt(32, 4); px.G < 180 || px.A < 180 {
		t.Fatalf("stroked rounded rect top closing edge (32,4) = %+v, want opaque green", px)
	}
	// Stroked circle closing arc near 355 degrees -> (60, 11) must be blue.
	if px := img.RGBAAt(60, 11); px.B < 150 || px.A < 150 {
		t.Fatalf("stroked circle closing arc (60,11) = %+v, want opaque blue", px)
	}
	// stroke-width="0px" polygon must not draw magenta at (6, 2).
	if px := img.RGBAAt(6, 2); px.A != 0 {
		t.Fatalf("stroke-width=0px drew pixel %+v at (6,2), want transparent", px)
	}

	// Stroked polygon closing edge (6,10) -> (2,2) midpoint (4, 6).
	polyImg, err := Render([]byte(`<svg viewBox="0 0 16 16"><polygon points="2,2 14,2 2,14" fill="none" stroke="#ff0000" stroke-width="2"/></svg>`), 256)
	if err != nil {
		t.Fatal(err)
	}
	if px := polyImg.RGBAAt(2, 8); px.R < 180 || px.A < 180 {
		t.Fatalf("stroked polygon closing edge (2,8) = %+v, want opaque red", px)
	}

	// 2. Float-to-int overflow & extreme transforms (amd64 CVTTSD2SI safety).
	for _, bad := range []string{
		`<svg width="1e20" height="1e20"/>`,
		`<svg width="100" viewBox="0 0 1e-308 1e20"/>`,
	} {
		if _, _, err := DecodeConfig([]byte(bad)); err == nil {
			t.Fatalf("DecodeConfig(%s) succeeded, want overflow error", bad)
		}
		if _, err := Render([]byte(bad), 2048); err == nil {
			t.Fatalf("Render(%s) succeeded, want overflow error", bad)
		}
	}
	if _, err := Render([]byte(`<svg viewBox="0 0 24 24"><rect width="10" height="10" transform="scale(1e200) scale(1e200)" fill="red"/></svg>`), 256); err != nil {
		t.Fatalf("extreme transform should skip safely without error: %v", err)
	}

	// 3. Pathological 2048x2048 diagonal path & stacked fills must finish quickly.
	var sb strings.Builder
	sb.WriteString(`<svg viewBox="0 0 2048 2048"><path stroke="#ff0000" stroke-width="2" fill="none" d="M0 0`)
	for i := 0; i < 2500; i++ {
		sb.WriteString(" L2048 2048 L0 0")
	}
	sb.WriteString(`"/></svg>`)
	start := time.Now()
	if _, err := Render([]byte(sb.String()), 2048); err != nil {
		t.Fatalf("Render diagonal stress path: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Render diagonal stress path took %v, want bounded milliseconds", elapsed)
	}
}
