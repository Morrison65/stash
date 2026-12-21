package plugin

import (
	"strings"
	"testing"
)

func TestLoadMediaSrcFromYAML(t *testing.T) {
	const yml = `
name: test
ui:
  javascript: [test.js]
  csp:
    connect-src: [http://127.0.0.1:7792]
    media-src: [http://127.0.0.1:7792]
`
	c, err := loadPluginFromYAML(strings.NewReader(yml))
	if err != nil {
		t.Fatal(err)
	}

	if got := c.UI.CSP.MediaSrc; len(got) != 1 || got[0] != "http://127.0.0.1:7792" {
		t.Errorf("media-src = %v", got)
	}
}
