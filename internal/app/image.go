package app

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"viff/internal/gitcli"
	"viff/internal/svgrender"
)

// The picture formats Viff shows in a diff or single-file preview: standard
// raster formats (PNG, JPEG, GIF, WebP) and bounded offline SVG vector files.
const (
	imagePNG  = "PNG"
	imageJPEG = "JPEG"
	imageGIF  = "GIF"
	imageWebP = "WebP"
	imageSVG  = "SVG"
)

const maxImageDecodePixels = 16 << 20

// ImageSide is one picture of an image diff: its format and pixel size. The
// bytes stay in the Content of the side; the interface decodes them when the
// tab is shown, so loading a diff never pays for a picture nobody looks at.
type ImageSide struct {
	Format string
	Width  int
	Height int
}

// ImageDiff is set when the two sides are pictures instead of text. A side is
// the zero value when the file does not exist there (added or deleted).
type ImageDiff struct {
	Old, New ImageSide
}

// IsSVG reports whether every present side of the picture diff/view is SVG, so
// the interface can switch between rendered vector preview and XML text source.
func (d *ImageDiff) IsSVG() bool {
	if d == nil {
		return false
	}
	hasSVG := d.Old.Format == imageSVG || d.New.Format == imageSVG
	oldOK := d.Old.Format == "" || d.Old.Format == imageSVG
	newOK := d.New.Format == "" || d.New.Format == imageSVG
	return hasSVG && oldOK && newOK
}

// ImageFormat names the picture format of data, or "" when Viff cannot draw
// it. The bytes decide, not the file name: a picture keeps its type through a
// rename, and a text file called .png is not one.
func ImageFormat(data []byte) string {
	switch {
	case len(data) > 8 && bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return imagePNG
	case len(data) > 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return imageJPEG
	case len(data) > 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return imageGIF
	case len(data) >= 16 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return imageWebP
	case svgrender.Sniff(data):
		return imageSVG
	}
	return ""
}

// imageSide describes one side, or the zero value when it is not a picture.
func imageSide(c gitcli.Content) ImageSide {
	if !c.Exists || c.TooLarge || c.Submodule || c.Symlink || len(c.Data) == 0 {
		return ImageSide{}
	}
	format := ImageFormat(c.Data)
	if format == "" {
		return ImageSide{}
	}
	if format == imageSVG {
		w, h, err := svgrender.DecodeConfig(c.Data)
		if err != nil || w <= 0 || h <= 0 || w > maxImageDecodePixels/h {
			return ImageSide{}
		}
		return ImageSide{Format: imageSVG, Width: w, Height: h}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(c.Data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageDecodePixels/cfg.Height {
		return ImageSide{}
	}
	return ImageSide{Format: format, Width: cfg.Width, Height: cfg.Height}
}

// imageDiffInfo returns both picture sizes when this diff compares pictures: at
// least one side is one, and no side that exists is something else.
func imageDiffInfo(o, n gitcli.Content) *ImageDiff {
	oldSide, newSide := imageSide(o), imageSide(n)
	if oldSide.Format == "" && newSide.Format == "" {
		return nil
	}
	if o.Exists && oldSide.Format == "" {
		return nil
	}
	if n.Exists && newSide.Format == "" {
		return nil
	}
	return &ImageDiff{Old: oldSide, New: newSide}
}
