package api

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stashapp/stash/pkg/plugin"
)

// The UI loads every enabled plugin's script and style on each page load
// (about 90 URLs here). A versioned URL lets utils.ServeStaticContent mark the
// response immutable, so a new tab takes them from the browser cache instead
// of revalidating each one; the version must change with the files.

func writePluginFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func servedPluginURL(t *testing.T, urls []string) *url.URL {
	t.Helper()
	if len(urls) == 0 {
		t.Fatal("plugin has no served URL")
	}
	u, err := url.Parse(urls[len(urls)-1])
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPluginScriptURLIsVersionedByItsFiles(t *testing.T) {
	dir := t.TempDir()
	js := filepath.Join(dir, "plugin.js")
	writePluginFile(t, js, "one")
	b := pluginURLBuilder{
		BaseURL: "http://stash",
		Plugin:  &plugin.Plugin{ID: "p", UI: plugin.PluginUI{Javascript: []string{js}}},
	}

	first := servedPluginURL(t, b.javascript())
	if first.Path != "/plugin/p/javascript" {
		t.Fatalf("script path = %q", first.Path)
	}
	if first.Query().Get("t") == "" {
		t.Fatalf("script URL %q carries no version, so the browser revalidates it on every page load", first)
	}
	if again := servedPluginURL(t, b.javascript()); again.String() != first.String() {
		t.Fatalf("unchanged files gave a new URL: %q then %q", first, again)
	}

	writePluginFile(t, js, "changed")
	if changed := servedPluginURL(t, b.javascript()); changed.String() == first.String() {
		t.Fatalf("script URL %q stayed the same after its file changed: browsers would keep the old script", changed)
	}
}

func TestPluginStyleURLIsVersionedByItsFiles(t *testing.T) {
	dir := t.TempDir()
	css := filepath.Join(dir, "plugin.css")
	writePluginFile(t, css, "a{}")
	b := pluginURLBuilder{
		BaseURL: "http://stash",
		Plugin:  &plugin.Plugin{ID: "p", UI: plugin.PluginUI{CSS: []string{css}}},
	}

	first := servedPluginURL(t, b.css())
	if first.Path != "/plugin/p/css" || first.Query().Get("t") == "" {
		t.Fatalf("style URL %q is not a versioned /plugin/p/css", first)
	}

	writePluginFile(t, css, "a{color:red}")
	if changed := servedPluginURL(t, b.css()); changed.String() == first.String() {
		t.Fatalf("style URL %q stayed the same after its file changed", changed)
	}
}

// An edit that keeps the file's size (one character swapped) and a copy that
// keeps its modification time (a deploy that preserves timestamps) must each
// give the script a new URL, or browsers keep the old cached copy.
func TestPluginScriptURLFollowsEditsThatKeepSizeOrTime(t *testing.T) {
	stamp := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name, before, after   string
		beforeTime, afterTime time.Time
	}{
		{"same size, later time", "one", "two", stamp, stamp.Add(time.Minute)},
		{"same time, other size", "one", "three", stamp, stamp},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			js := filepath.Join(t.TempDir(), "plugin.js")
			b := pluginURLBuilder{BaseURL: "http://stash", Plugin: &plugin.Plugin{ID: "p", UI: plugin.PluginUI{Javascript: []string{js}}}}

			writePluginFile(t, js, c.before)
			if err := os.Chtimes(js, c.beforeTime, c.beforeTime); err != nil {
				t.Fatal(err)
			}
			first := servedPluginURL(t, b.javascript()).String()

			writePluginFile(t, js, c.after)
			if err := os.Chtimes(js, c.afterTime, c.afterTime); err != nil {
				t.Fatal(err)
			}
			if again := servedPluginURL(t, b.javascript()).String(); again == first {
				t.Fatalf("script URL %q stayed the same after the file changed", again)
			}
		})
	}
}
