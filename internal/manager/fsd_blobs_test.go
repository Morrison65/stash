package manager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stashapp/stash/pkg/utils"
)

func TestInitBlobsAccel(t *testing.T) {
	const checksum = "abcdef0123456789abcdef0123456789"
	root := t.TempDir()
	blobPath := filepath.Join(root, "ab", "cd", checksum)
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blobPath, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { utils.BlobFile = nil })

	t.Setenv(envBlobsAccelPrefix, "/_blobs/")
	initBlobsAccel(root)
	if utils.BlobFile == nil {
		t.Fatal("BlobFile not set")
	}

	p, uri := utils.BlobFile(checksum)
	if p != blobPath || uri != "/_blobs/ab/cd/"+checksum {
		t.Errorf("got %q %q", p, uri)
	}

	for _, bad := range []string{
		"0123456789abcdef0123456789abcdef", // not on disk
		"../../etc/passwd",                 // not a checksum
		"ABCDEF0123456789ABCDEF0123456789", // checksums are lower-case
		"",
	} {
		if p, uri := utils.BlobFile(bad); p != "" || uri != "" {
			t.Errorf("%q: got %q %q, want nothing", bad, p, uri)
		}
	}

	t.Setenv(envBlobsAccelPrefix, "")
	initBlobsAccel(root)
	if utils.BlobFile != nil {
		t.Error("BlobFile still set without a prefix")
	}
}
