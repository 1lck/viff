package viffui

import (
	"github.com/vivaui/viva/ui"

	"viff/internal/domain"
	"viff/internal/ui/icons"
)

// refGlyph names the icon drawn for a reference. Naming the glyph instead of
// returning icons.Pair keeps the kind→style mapping unit-testable: compiled
// icons are slices and cannot be compared.
type refGlyph uint8

const (
	refGlyphBranch refGlyph = iota // local or remote-tracking branch
	refGlyphHead                   // checked-out branch
	refGlyphTag                    // tag
	refGlyphStash                  // stash
)

// icon returns the compiled glyph for the theme in use. Tags reuse the
// bookmark ribbon: the set's `tag.svg` draws `< >`, which reads as markup in a
// name chip, while the ribbon is its only tag/marker shape.
func (g refGlyph) icon() icons.Pair {
	switch g {
	case refGlyphHead:
		return icons.CurrentBranchLabel
	case refGlyphTag:
		return icons.Bookmarks
	case refGlyphStash:
		return icons.Shelve
	default:
		return icons.BranchLabel
	}
}

// refShape is the chip body drawn behind a reference label. Refs that live in
// this repository get a filled pill; remote-tracking branches get a hollow,
// outlined one, so local and remote read apart without depending on hue.
type refShape uint8

const (
	refShapeFilled refShape = iota
	refShapeOutlined
)

// refStyle is how one reference is drawn in the log graph, the branch tree and
// the branch filter menu.
type refStyle struct {
	glyph refGlyph
	shape refShape
	color ui.Color
}

// icon returns the glyph this style draws.
func (s refStyle) icon() icons.Pair { return s.glyph.icon() }

// refStyleOf maps a reference kind to its style. The checked-out ref always
// wins over its kind: one branch is current, whether it is local or pushed.
func refStyleOf(pal *Palette, kind domain.RefKind, current bool) refStyle {
	switch {
	case current, kind == domain.RefHead:
		return refStyle{glyph: refGlyphHead, shape: refShapeFilled, color: pal.RefHead}
	case kind == domain.RefTag:
		return refStyle{glyph: refGlyphTag, shape: refShapeFilled, color: pal.RefTag}
	case kind == domain.RefRemote:
		return refStyle{glyph: refGlyphBranch, shape: refShapeOutlined, color: pal.RefRemote}
	case kind == domain.RefStash:
		return refStyle{glyph: refGlyphStash, shape: refShapeFilled, color: pal.RefStash}
	default:
		return refStyle{glyph: refGlyphBranch, shape: refShapeFilled, color: pal.RefLocal}
	}
}
