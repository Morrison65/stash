package utils

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const testChecksum = "0123456789abcdef0123456789abcdef"

func withBlobFile(t *testing.T, data []byte) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, testChecksum)
	if data != nil {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := BlobFile
	BlobFile = func(checksum string) (string, string) {
		if checksum != testChecksum || data == nil {
			return "", ""
		}
		return p, "/_blobs/01/23/" + checksum
	}
	t.Cleanup(func() { BlobFile = old })
}

func TestServeImageByChecksumNotModified(t *testing.T) {
	withBlobFile(t, nil)

	for _, header := range []string{
		`"` + testChecksum + `"`,
		`W/"` + testChecksum + `"`,
		`"other", "` + testChecksum + `"`,
	} {
		r := httptest.NewRequest(http.MethodGet, "/performer/1/image?t=1", nil)
		r.Header.Set("If-None-Match", header)
		w := httptest.NewRecorder()

		if !ServeImageByChecksum(w, r, testChecksum) {
			t.Fatalf("%s: not handled", header)
		}
		if w.Code != http.StatusNotModified {
			t.Errorf("%s: status %d, want 304", header, w.Code)
		}
		if got := w.Header().Get("Cache-Control"); got != "private, max-age=31536000, immutable" {
			t.Errorf("%s: Cache-Control %q", header, got)
		}
		if w.Body.Len() != 0 {
			t.Errorf("%s: body not empty", header)
		}
	}
}

func TestServeImageByChecksumAccel(t *testing.T) {
	withBlobFile(t, pngImage)

	r := httptest.NewRequest(http.MethodGet, "/performer/1/image", nil)
	r.Header.Set(AccelProxyHeader, "1")
	w := httptest.NewRecorder()

	if !ServeImageByChecksum(w, r, testChecksum) {
		t.Fatal("not handled")
	}
	if w.Code != http.StatusOK {
		t.Errorf("status %d", w.Code)
	}
	h := w.Header()
	if got := h.Get("X-Accel-Redirect"); got != "/_blobs/01/23/"+testChecksum {
		t.Errorf("X-Accel-Redirect %q", got)
	}
	if got := h.Get("Content-Type"); got != "image/png" {
		t.Errorf("Content-Type %q", got)
	}
	if got := h.Get("Content-Security-Policy"); got != ImageSecurityPolicy {
		t.Errorf("Content-Security-Policy %q", got)
	}
	if got := h.Get("ETag"); got != `"`+testChecksum+`"` {
		t.Errorf("ETag %q", got)
	}
	if got := h.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control %q", got)
	}
	if w.Body.Len() != 0 {
		t.Error("the image must not be sent by the API")
	}
}

func TestServeImageByChecksumFallsBack(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		checksum string
		setup    bool
		direct   bool
	}{
		{name: "no checksum", checksum: "", setup: true, data: pngImage},
		{name: "not on disk", checksum: testChecksum, setup: true, data: nil},
		{name: "svg needs ServeImage", checksum: testChecksum, setup: true,
			data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><circle r="1"/></svg>`)},
		{name: "html is never redirected", checksum: testChecksum, setup: true,
			data: []byte(`<html><script>alert(1)</script></html>`)},
		{name: "no gateway", checksum: testChecksum, setup: false},
		// a plugin calling the API directly must get the image, not an
		// empty body with X-Accel-Redirect
		{name: "direct request", checksum: testChecksum, setup: true, data: pngImage, direct: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.setup {
				withBlobFile(t, tt.data)
			} else {
				old := BlobFile
				BlobFile = nil
				t.Cleanup(func() { BlobFile = old })
			}

			r := httptest.NewRequest(http.MethodGet, "/performer/1/image", nil)
			if !tt.direct {
				r.Header.Set(AccelProxyHeader, "1")
			}
			w := httptest.NewRecorder()
			if ServeImageByChecksum(w, r, tt.checksum) {
				t.Fatal("handled, want fallback")
			}
			if len(w.Header()) != 0 {
				t.Errorf("headers written before fallback: %v", w.Header())
			}
		})
	}
}

// The API's ETag for an image is the MD5 of its data (GenerateETag), which is
// also the blob checksum: a cached response from either path revalidates.
func TestServeImageETagIsBlobChecksum(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/performer/1/image", nil)
	w := httptest.NewRecorder()
	ServeImage(w, r, pngImage)

	if got, want := w.Header().Get("ETag"), GenerateETag(pngImage); got != want {
		t.Fatalf("ETag %q, want %q", got, want)
	}
}
