package manager

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stashapp/stash/pkg/ffmpeg"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/remotefs"
	"github.com/stashapp/stash/pkg/sqlite/blob"
	"github.com/stashapp/stash/pkg/utils"
)

// Environment variables configuring the connection to stash-fsd, the
// Windows service that owns the media library. These are system settings of
// the container deployment and are not part of the user-editable config.
const (
	envFsdAddress   = "STASH_FSD_ADDRESS"    // host:port of the gRPC listener
	envFsdSecret    = "STASH_FSD_SECRET"     // shared bearer token
	envFsdTLS       = "STASH_FSD_TLS"        // "true" to use TLS
	envFsdTLSVerify = "STASH_FSD_TLS_VERIFY" // "false" to accept self-signed certs
	// Path prefix of the gateway's internal location that proxies to the
	// stash-fsd HTTP listener (e.g. "/_fsd"). When set, library files are
	// served by the gateway via X-Accel-Redirect instead of through Go.
	envFsdAccelPrefix = "STASH_FSD_ACCEL_PREFIX"
	// Comma-separated path prefixes that are served by stash-fsd in addition
	// to Windows paths. Only needed when running the Go reference server
	// (pkg/remotefs/localserver) against a Linux media folder.
	envFsdPrefixes = "STASH_FSD_REMOTE_PREFIXES"
)

// initRemoteLibrary connects to stash-fsd if configured and routes media
// library access (file system, hashing, ffprobe/ffmpeg) through it. Without
// configuration the local file system and ffmpeg are used as before.
func initRemoteLibrary() (*remotefs.Client, error) {
	addr := os.Getenv(envFsdAddress)
	if addr == "" {
		logger.Info("stash-fsd not configured: using the local file system for the media library")
		return nil, nil
	}

	useTLS, _ := strconv.ParseBool(os.Getenv(envFsdTLS))
	verify := true
	if v := os.Getenv(envFsdTLSVerify); v != "" {
		verify, _ = strconv.ParseBool(v)
	}

	client, err := remotefs.Dial(remotefs.Config{
		Address:               addr,
		Secret:                os.Getenv(envFsdSecret),
		TLS:                   useTLS,
		TLSInsecureSkipVerify: !verify,
	})
	if err != nil {
		return nil, err
	}

	isRemote := file.IsWindowsPath
	if v := os.Getenv(envFsdPrefixes); v != "" {
		var prefixes []string
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				prefixes = append(prefixes, strings.TrimSuffix(p, "/"))
			}
		}
		isRemote = func(path string) bool {
			if file.IsWindowsPath(path) {
				return true
			}
			for _, p := range prefixes {
				if path == p || strings.HasPrefix(path, p+"/") {
					return true
				}
			}
			return false
		}
	}

	if prefix := strings.TrimSuffix(os.Getenv(envFsdAccelPrefix), "/"); prefix != "" {
		accel = &accelConfig{
			prefix:   prefix,
			secret:   os.Getenv(envFsdSecret),
			isRemote: isRemote,
		}
		logger.Infof("Library files are served by the gateway via %s", prefix)
	}

	file.SetLibrary(&file.RoutingFS{
		Remote:   remotefs.NewFS(client),
		Local:    &file.OsFS{},
		IsRemote: isRemote,
	})

	ffmpeg.SetRemote(&remotefs.FFmpegRunner{C: client}, isRemote)
	ffmpeg.OpenMediaFile = func(path string) (io.ReadCloser, error) {
		return file.Library().Open(path)
	}

	// Connectivity is checked but not required at startup: the Windows host
	// may come up after the containers. Calls fail until it is reachable.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if caps, err := client.Ping(ctx); err != nil {
		logger.Warnf("stash-fsd at %s is not reachable yet: %v", addr, err)
	} else {
		logger.Infof("Connected to stash-fsd %s at %s (ffmpeg %s, roots %v)",
			caps.ServiceVersion, addr, caps.FfmpegVersion, caps.Roots)
	}

	return client, nil
}

// accelConfig enables serving library files through the gateway.
type accelConfig struct {
	prefix   string
	secret   string
	isRemote func(string) bool
}

var accel *accelConfig

// accelURLLifetime bounds how long a signed raw URL is valid. Players issue
// new range requests through the API, which re-signs each time, so this only
// has to cover a single request.
const accelURLLifetime = 6 * time.Hour

// ServeLibraryFileAccel asks the gateway to serve a library file straight
// from stash-fsd (X-Accel-Redirect to a signed raw URL), so video bytes never
// pass through the API process. zipEntry selects an entry inside the zip file
// at path. It returns false if acceleration is not configured or path is not
// a library path, or r did not come through the gateway; the caller then
// serves the file itself.
func ServeLibraryFileAccel(w http.ResponseWriter, r *http.Request, path string, zipEntry string) bool {
	if accel == nil || !utils.ViaAccelProxy(r) || !accel.isRemote(path) {
		return false
	}

	name := path
	if zipEntry != "" {
		name = zipEntry
	}
	if ct := mime.TypeByExtension(filepath.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}

	raw := remotefs.SignRawURL(accel.secret, path, zipEntry, time.Now().Add(accelURLLifetime))
	w.Header().Set("X-Accel-Redirect", accel.prefix+raw)
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return true
}

// envGeneratedAccelPrefix is the path prefix of the gateway's internal
// location that serves the generated volume (e.g. "/_generated"). When set,
// generated files (previews, sprites, screenshots, VTTs) are served by nginx.
const envGeneratedAccelPrefix = "STASH_GENERATED_ACCEL_PREFIX"

// initGeneratedAccel lets the gateway serve files from the generated
// directory directly. generatedPath is the directory as the API sees it; the
// gateway mounts the same volume.
func initGeneratedAccel(generatedPath string) {
	prefix := strings.TrimSuffix(os.Getenv(envGeneratedAccelPrefix), "/")
	if prefix == "" || generatedPath == "" {
		utils.StaticFileAccel = nil
		return
	}

	root := filepath.Clean(generatedPath)
	utils.StaticFileAccel = func(w http.ResponseWriter, r *http.Request, p string) bool {
		rel, err := filepath.Rel(root, filepath.Clean(p))
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			return false
		}

		if ct := generatedContentType(p); ct != "" {
			w.Header().Set("Content-Type", ct)
		}

		u := url.URL{Path: prefix + "/" + filepath.ToSlash(rel)}
		w.Header().Set("X-Accel-Redirect", u.EscapedPath())
		w.WriteHeader(http.StatusOK)
		return true
	}
	logger.Infof("Generated files are served by the gateway via %s", prefix)
}

// envBlobsAccelPrefix is the path prefix of the gateway's internal location
// that serves the blobs volume (e.g. "/_blobs"). When set, stored images
// (performer pictures) are served by nginx instead of being read into Go.
const envBlobsAccelPrefix = "STASH_BLOBS_ACCEL_PREFIX"

// initBlobsAccel lets the gateway serve filesystem blobs directly. blobsPath
// is the blobs directory as the API sees it; the gateway mounts the same
// volume. A blob that is not on disk (database storage) is served by Go.
func initBlobsAccel(blobsPath string) {
	prefix := strings.TrimSuffix(os.Getenv(envBlobsAccelPrefix), "/")
	if prefix == "" || blobsPath == "" {
		utils.BlobFile = nil
		return
	}

	root := filepath.Clean(blobsPath)
	utils.BlobFile = func(checksum string) (string, string) {
		if !isHexChecksum(checksum) {
			return "", ""
		}
		p := blob.FilePath(root, checksum)
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			return "", ""
		}
		return p, prefix + "/" + filepath.ToSlash(blob.FilePath("", checksum))
	}
	logger.Infof("Stored images are served by the gateway via %s", prefix)
}

func isHexChecksum(s string) bool {
	if len(s) < 8 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func generatedContentType(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".vtt":
		return "text/vtt; charset=utf-8"
	case ".webp":
		return "image/webp"
	default:
		return mime.TypeByExtension(filepath.Ext(p))
	}
}
