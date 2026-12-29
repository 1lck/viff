package svgrender

import (
	"bytes"
	"testing"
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
