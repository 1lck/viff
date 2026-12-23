package viffui

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
)

// TestRefStyleOf pins the kind→chip mapping: tags get the tag glyph, remote
// branches get an outlined chip, and the checked-out branch always reads as
// the head regardless of where it lives. Both palettes are covered so the
// mapping cannot start carrying a literal colour.
func TestRefStyleOf(t *testing.T) {
	for name, pal := range map[string]*Palette{"dark": DarkPalette(), "light": LightPalette()} {
		t.Run(name, func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				kind    domain.RefKind
				current bool
				glyph   refGlyph
				shape   refShape
				color   func(*Palette) ui.Color
			}{
				{"local", domain.RefLocal, false, refGlyphBranch, refShapeFilled, func(p *Palette) ui.Color { return p.RefLocal }},
				{"local current", domain.RefLocal, true, refGlyphHead, refShapeFilled, func(p *Palette) ui.Color { return p.RefHead }},
				{"remote", domain.RefRemote, false, refGlyphBranch, refShapeOutlined, func(p *Palette) ui.Color { return p.RefRemote }},
				{"remote current", domain.RefRemote, true, refGlyphHead, refShapeFilled, func(p *Palette) ui.Color { return p.RefHead }},
				{"tag", domain.RefTag, false, refGlyphTag, refShapeFilled, func(p *Palette) ui.Color { return p.RefTag }},
				{"tag current", domain.RefTag, true, refGlyphHead, refShapeFilled, func(p *Palette) ui.Color { return p.RefHead }},
				{"head", domain.RefHead, false, refGlyphHead, refShapeFilled, func(p *Palette) ui.Color { return p.RefHead }},
				{"stash", domain.RefStash, false, refGlyphStash, refShapeFilled, func(p *Palette) ui.Color { return p.RefStash }},
			} {
				t.Run(tc.name, func(t *testing.T) {
					got := refStyleOf(pal, tc.kind, tc.current)
					if got.glyph != tc.glyph {
						t.Fatalf("glyph = %v, want %v", got.glyph, tc.glyph)
					}
					if got.shape != tc.shape {
						t.Fatalf("shape = %v, want %v", got.shape, tc.shape)
					}
					if want := tc.color(pal); got.color != want {
						t.Fatalf("color = %v, want %v", got.color, want)
					}
				})
			}
		})
	}
}

// TestRefGlyphIcons guards the visual half of the mapping: tags and the current
// branch must not fall back to the plain branch glyph, which is what made a tag
// indistinguishable from a branch in the graph.
func TestRefGlyphIcons(t *testing.T) {
	branch := refGlyphBranch.icon()
	for _, tc := range []struct {
		name  string
		glyph refGlyph
	}{
		{"head", refGlyphHead},
		{"tag", refGlyphTag},
		{"stash", refGlyphStash},
	} {
		if reflect.DeepEqual(tc.glyph.icon(), branch) {
			t.Fatalf("%s glyph reuses the branch icon", tc.name)
		}
	}
}
