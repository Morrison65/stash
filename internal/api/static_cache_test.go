package api

import "testing"

// Hashed build assets are cached for good; icons and the manifest for an hour,
// so every new tab stops revalidating them; the page and the service worker
// are always revalidated.
func TestStaticCacheControl(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/assets/index-CAhKVLo_.js", "public, max-age=31536000, immutable"},
		{"/sw.js", "no-cache"},
		{"/manifest.json", "public, max-age=3600, stale-while-revalidate=86400"},
		{"/stash_icon.svg", "public, max-age=3600, stale-while-revalidate=86400"},
		{"/favicon.ico", "public, max-age=3600, stale-while-revalidate=86400"},
	}
	for _, tc := range cases {
		if got := staticCacheControl(tc.path); got != tc.want {
			t.Errorf("staticCacheControl(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}
