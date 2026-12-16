package utils

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
)

// BlobFile, when set, returns the on-disk path of the filesystem blob with
// the given checksum and the URI under which the reverse proxy serves it
// (X-Accel-Redirect). It returns empty strings when the blob is not on disk.
var BlobFile func(checksum string) (path string, accelURI string)

// ServeImageByChecksum serves a stored image identified by its blob checksum
// without loading it into memory. The checksum is the MD5 of the data, the
// same value ServeImage sends as ETag, so browser caches stay valid across
// both paths. A matching If-None-Match is answered with 304; a raster blob on
// disk is handed to the reverse proxy. It returns false when it did neither:
// the caller then loads the image and calls ServeImage (SVG, blobs stored in
// the database, no reverse proxy configured, a request that did not come
// through the gateway).
func ServeImageByChecksum(w http.ResponseWriter, r *http.Request, checksum string) bool {
	if checksum == "" {
		return false
	}

	etag := `"` + checksum + `"`
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		setStaticContentCacheControl(w, r)
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return true
	}

	if BlobFile == nil || !ViaAccelProxy(r) {
		return false
	}
	path, uri := BlobFile(checksum)
	if uri == "" {
		return false
	}

	contentType, err := sniffFile(path)
	if err != nil || !strings.HasPrefix(contentType, "image/") {
		// text (SVG) and unknown data need ServeImage's handling
		return false
	}

	setImageHeaders(w, contentType)
	setStaticContentCacheControl(w, r)
	w.Header().Set("ETag", etag)
	w.Header().Set("X-Accel-Redirect", uri)
	w.WriteHeader(http.StatusOK)
	return true
}

// etagMatches reports whether an If-None-Match header lists etag, using the
// weak comparison RFC 9110 requires for If-None-Match.
func etagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

// sniffFile detects the content type from the first 512 bytes of a file.
func sniffFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	return http.DetectContentType(head[:n]), nil
}
