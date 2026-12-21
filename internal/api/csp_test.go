package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/plugin"
)

func pageMediaSrc(t *testing.T, plugins []*plugin.Plugin) string {
	t.Helper()
	config.InitializeEmpty()
	w := httptest.NewRecorder()
	setPageSecurityHeaders(w, httptest.NewRequest("GET", "/performers", nil), plugins)
	for _, directive := range strings.Split(w.Header().Get("Content-Security-Policy"), ";") {
		directive = strings.TrimSpace(directive)
		if strings.HasPrefix(directive, "media-src ") {
			return directive
		}
	}
	t.Fatal("page CSP has no media-src directive")
	return ""
}

func videoPlugin(enabled bool) *plugin.Plugin {
	return &plugin.Plugin{
		Enabled: enabled,
		UI:      plugin.PluginUI{CSP: plugin.PluginCSP{MediaSrc: []string{"http://127.0.0.1:7792"}}},
	}
}

func TestEnabledPluginAddsMediaSources(t *testing.T) {
	got := pageMediaSrc(t, []*plugin.Plugin{videoPlugin(true)})
	if want := "media-src blob: 'self' http://127.0.0.1:7792"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDisabledPluginAddsNoMediaSources(t *testing.T) {
	got := pageMediaSrc(t, []*plugin.Plugin{videoPlugin(false)})
	if want := "media-src blob: 'self'"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
