package imaging_test

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/larueli/biblisann/internal/imaging"
)

func TestPhoto(t *testing.T) {
	encoded := func(w, h int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	// The long edge is bounded, whichever it is; a small photo keeps its size.
	for _, tc := range []struct{ w, h, wantW, wantH int }{
		{2400, 1200, 2048, 1024}, {1200, 2400, 1024, 2048}, {600, 400, 600, 400},
	} {
		out, err := imaging.Photo(encoded(tc.w, tc.h))
		if err != nil {
			t.Fatal(err)
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
		if err != nil || format != "jpeg" || cfg.Width != tc.wantW || cfg.Height != tc.wantH {
			t.Errorf("%dx%d: %v %s %dx%d", tc.w, tc.h, err, format, cfg.Width, cfg.Height)
		}
	}
	for _, bad := range [][]byte{nil, []byte("not an image"), encoded(4000, 2000)} {
		if _, err := imaging.Photo(bad); err == nil {
			t.Errorf("accepted %d bytes", len(bad))
		}
	}
}
