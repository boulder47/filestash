package plg_image_golang

import (
	"bytes"
	. "github.com/mickael-kerjean/filestash/server/common"
	"golang.org/x/image/draw"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"

	// Pure-Go decoders (UX-5): registering these lets image.Decode handle the
	// extra formats, and they add no CGO dependency. We always re-encode the
	// thumbnail to PNG, so webp being decode-only is fine.
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"

	"io"
	"net/http"
	"strconv"
)

const THUMB_SIZE int = 400

// supported maps the MIME types we can thumbnail to true. Keep the thumbnailer
// registrations (init) and the Generate guard driven by this one set so they
// can't drift apart. Note ".bmp" resolves to image/x-ms-bmp in the mime table,
// so both bmp spellings are listed.
var supported = map[string]bool{
	"image/jpeg":     true,
	"image/png":      true,
	"image/gif":      true,
	"image/tiff":     true,
	"image/webp":     true,
	"image/bmp":      true,
	"image/x-ms-bmp": true,
}

// viewConvert lists formats that browsers can't display natively, so the image
// viewer (which requests a sized render via ?size=) needs them rasterised to
// PNG server-side. jpeg/png/gif/webp/bmp all render natively and are left
// untouched to keep the download hot-path cheap.
var viewConvert = map[string]bool{
	"image/tiff": true,
}

func init() {
	for mType := range supported {
		Hooks.Register.Thumbnailer(mType, thumbnailer{})
	}
	Hooks.Register.ProcessFileContentBeforeSend(convertForViewing)
}

// convertForViewing makes non-native image formats (TIFF) viewable by
// rasterising them to PNG when the viewer asks for a sized render. It is a
// strict passthrough for thumbnails (handled by the Thumbnailer above), plain
// downloads (no ?size=, so a real .tiff download is never altered), and any
// format a browser can already display.
func convertForViewing(reader io.ReadCloser, ctx *App, res *http.ResponseWriter, req *http.Request) (io.ReadCloser, bool, error) {
	query := req.URL.Query()
	if query.Get("thumbnail") == "true" {
		return reader, false, nil
	} else if query.Get("size") == "" {
		return reader, false, nil
	} else if viewConvert[GetMimeType(query.Get("path"))] == false {
		return reader, false, nil
	}
	width, err := strconv.Atoi(query.Get("size"))
	if err != nil || width <= 0 {
		return reader, false, nil
	}
	src, _, err := image.Decode(reader)
	if err != nil {
		return reader, false, nil // serve the original on any decode failure
	}
	output := bytes.NewBuffer(nil)
	if err := png.Encode(output, downscaleToWidth(src, width)); err != nil {
		return reader, false, nil
	}
	if res != nil && *res != nil {
		(*res).Header().Set("Content-Type", "image/png")
	}
	return NewReadCloserFromBytes(output.Bytes()), true, nil
}

// downscaleToWidth scales src down so its width is at most maxWidth, preserving
// aspect ratio. It never upscales.
func downscaleToWidth(src image.Image, maxWidth int) image.Image {
	b := src.Bounds()
	if b.Dx() <= maxWidth || maxWidth <= 0 {
		return src
	}
	h := int(float64(b.Dy()) * float64(maxWidth) / float64(b.Dx()))
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, maxWidth, h))
	draw.ApproxBiLinear.Scale(dst, dst.Rect, src, b, draw.Over, nil)
	return dst
}

type thumbnailer struct{}

func (this thumbnailer) Generate(reader io.ReadCloser, ctx *App, res *http.ResponseWriter, req *http.Request) (io.ReadCloser, error) {
	query := req.URL.Query()
	mType := GetMimeType(query.Get("path"))

	if query.Get("thumbnail") != "true" {
		return reader, nil
	} else if supported[mType] == false {
		return reader, nil
	}

	src, _, err := image.Decode(reader)
	if err != nil {
		return reader, nil
	}
	ratio := func(i image.Image) int {
		b := src.Bounds()
		max := b.Max.X
		if b.Max.X < b.Max.Y {
			max = b.Max.Y
		}
		r := max / THUMB_SIZE
		if r <= 1 {
			return 1
		}
		return r
	}(src)

	dst := image.NewRGBA(image.Rect(0, 0, src.Bounds().Max.X/ratio, src.Bounds().Max.Y/ratio))
	draw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Bounds(), draw.Over, nil)
	output := bytes.NewBuffer([]byte(""))
	if err = png.Encode(output, dst); err != nil {
		return reader, err
	}
	return NewReadCloserFromBytes(output.Bytes()), nil
}
