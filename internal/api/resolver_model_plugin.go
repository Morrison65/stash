package api

import (
	"context"
	"hash/fnv"
	"os"
	"strconv"

	"github.com/stashapp/stash/pkg/plugin"
)

type pluginURLBuilder struct {
	BaseURL string
	Plugin  *plugin.Plugin
}

func (b pluginURLBuilder) javascript() []string {
	ui := b.Plugin.UI
	if len(ui.Javascript) == 0 && len(ui.ExternalScript) == 0 {
		return nil
	}

	var ret []string

	ret = append(ret, ui.ExternalScript...)
	ret = append(ret, b.BaseURL+"/plugin/"+b.Plugin.ID+"/javascript?t="+assetVersion(ui.Javascript))

	return ret
}

func (b pluginURLBuilder) css() []string {
	ui := b.Plugin.UI
	if len(ui.CSS) == 0 && len(ui.ExternalCSS) == 0 {
		return nil
	}

	var ret []string

	ret = append(ret, b.Plugin.UI.ExternalCSS...)
	ret = append(ret, b.BaseURL+"/plugin/"+b.Plugin.ID+"/css?t="+assetVersion(ui.CSS))
	return ret
}

// assetVersion names the current state of a plugin's files (path, size and
// modification time of each), so the URL changes whenever a file does. With
// the version in its "t" parameter the response may be cached as immutable
// (utils.ServeStaticContent) instead of being revalidated on every page load.
func assetVersion(files []string) string {
	h := fnv.New64a()
	for _, f := range files {
		h.Write([]byte(f))
		if info, err := os.Stat(f); err == nil {
			h.Write([]byte(strconv.FormatInt(info.Size(), 10) + ":" + strconv.FormatInt(info.ModTime().UnixNano(), 10)))
		} else {
			h.Write([]byte("missing"))
		}
		h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

func (b *pluginURLBuilder) paths() *PluginPaths {
	return &PluginPaths{
		Javascript: b.javascript(),
		CSS:        b.css(),
	}
}

func (r *pluginResolver) Paths(ctx context.Context, obj *plugin.Plugin) (*PluginPaths, error) {
	baseURL, _ := ctx.Value(BaseURLCtxKey).(string)

	b := pluginURLBuilder{
		BaseURL: baseURL,
		Plugin:  obj,
	}

	return b.paths(), nil
}

func (r *pluginResolver) Requires(ctx context.Context, obj *plugin.Plugin) ([]string, error) {
	return obj.UI.Requires, nil
}
