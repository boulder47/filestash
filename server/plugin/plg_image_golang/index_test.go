package plg_image_golang

import (
	"bytes"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

func sampleImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 32, 20))
	for x := 0; x < 32; x++ {
		for y := 0; y < 20; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 8), uint8(y * 12), 128, 255})
		}
	}
	return img
}

func runThumb(t *testing.T, path string, body []byte) io.ReadCloser {
	t.Helper()
	req := httptest.NewRequest("GET", "/?path="+path+"&thumbnail=true", nil)
	out, err := thumbnailer{}.Generate(io.NopCloser(bytes.NewReader(body)), nil, nil, req)
	if err != nil {
		t.Fatalf("Generate(%s): %v", path, err)
	}
	return out
}

func assertPNG(t *testing.T, r io.ReadCloser, label string) {
	t.Helper()
	defer r.Close()
	data, _ := io.ReadAll(r)
	if len(data) == 0 {
		t.Fatalf("%s: empty thumbnail", label)
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: thumbnail not a decodable image: %v", label, err)
	}
	if format != "png" {
		t.Errorf("%s: thumbnail format = %q, want png", label, format)
	}
}

func TestThumbnailBMP(t *testing.T) {
	var buf bytes.Buffer
	if err := bmp.Encode(&buf, sampleImage()); err != nil {
		t.Fatalf("encode bmp: %v", err)
	}
	assertPNG(t, runThumb(t, "sample.bmp", buf.Bytes()), "bmp")
}

func TestThumbnailTIFF(t *testing.T) {
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, sampleImage(), nil); err != nil {
		t.Fatalf("encode tiff: %v", err)
	}
	assertPNG(t, runThumb(t, "sample.tiff", buf.Bytes()), "tiff")
}

func TestSupportedSetCoversNewFormats(t *testing.T) {
	for _, m := range []string{"image/tiff", "image/webp", "image/bmp", "image/x-ms-bmp"} {
		if supported[m] == false {
			t.Errorf("expected %s to be supported", m)
		}
	}
}

func TestNonThumbnailRequestPassesThrough(t *testing.T) {
	body := []byte("not an image, but must pass through untouched")
	req := httptest.NewRequest("GET", "/?path=sample.bmp&thumbnail=false", nil)
	out, err := thumbnailer{}.Generate(io.NopCloser(bytes.NewReader(body)), nil, nil, req)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	defer out.Close()
	got, _ := io.ReadAll(out)
	if string(got) != string(body) {
		t.Errorf("non-thumbnail request should pass the reader through unchanged")
	}
}

func TestViewConvertTIFFToPNG(t *testing.T) {
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1200, 800)), nil); err != nil {
		t.Fatalf("encode tiff: %v", err)
	}
	req := httptest.NewRequest("GET", "/?path=photo.tiff&size=600", nil)
	var rw http.ResponseWriter = httptest.NewRecorder()
	out, changed, err := convertForViewing(io.NopCloser(bytes.NewReader(buf.Bytes())), nil, &rw, req)
	if err != nil {
		t.Fatalf("convertForViewing: %v", err)
	}
	if changed == false {
		t.Fatalf("expected TIFF to be converted for viewing")
	}
	if ct := rw.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	defer out.Close()
	data, _ := io.ReadAll(out)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" {
		t.Fatalf("output not png: format=%q err=%v", format, err)
	}
	if cfg.Width != 600 {
		t.Errorf("downscaled width = %d, want 600", cfg.Width)
	}
}

func TestViewConvertSkipsDownloadAndNativeFormats(t *testing.T) {
	body := []byte("raw bytes")
	// plain download (no size) of a tiff must NOT be altered
	req1 := httptest.NewRequest("GET", "/?path=photo.tiff", nil)
	var rw1 http.ResponseWriter = httptest.NewRecorder()
	if _, changed, _ := convertForViewing(io.NopCloser(bytes.NewReader(body)), nil, &rw1, req1); changed {
		t.Errorf("a plain .tiff download must pass through unchanged")
	}
	// sized view of a browser-native format (png) must NOT be re-encoded here
	req2 := httptest.NewRequest("GET", "/?path=photo.png&size=600", nil)
	var rw2 http.ResponseWriter = httptest.NewRecorder()
	if _, changed, _ := convertForViewing(io.NopCloser(bytes.NewReader(body)), nil, &rw2, req2); changed {
		t.Errorf("native formats should pass through the view-convert hook")
	}
}

func TestUnsupportedTypePassesThrough(t *testing.T) {
	body := []byte("%PDF-1.7 fake")
	req := httptest.NewRequest("GET", "/?path=doc.pdf&thumbnail=true", nil)
	out, err := thumbnailer{}.Generate(io.NopCloser(bytes.NewReader(body)), nil, nil, req)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	defer out.Close()
	got, _ := io.ReadAll(out)
	if string(got) != string(body) {
		t.Errorf("unsupported type should pass the reader through unchanged")
	}
}
