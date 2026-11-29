package phrases

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/i18n"
)

// A plugin's words live beside the app's catalog, under the key prefix
// its bridge namespaces ("js.<plugin id>"). Settings, the keymap and the
// palette read them through Text as they read the app's own.

type pluginCatalog struct {
	words map[string]map[string]string
	order []string
}

var pluginCatalogs = struct {
	sync.RWMutex
	byPrefix map[string]pluginCatalog
}{byPrefix: map[string]pluginCatalog{}}

// RegisterPlugin gives a plugin's keys words: locale tag to key to text,
// with the locales in the plugin's declared order, the first its default.
// Keys carry the prefix whole. A plugin must declare at least one locale.
func RegisterPlugin(prefix string, words map[string]map[string]string, order []string) {
	pluginCatalogs.Lock()
	defer pluginCatalogs.Unlock()
	pluginCatalogs.byPrefix[prefix] = pluginCatalog{words: words, order: order}
}

// UnregisterPlugin drops a plugin's words, as removing it does.
func UnregisterPlugin(prefix string) {
	pluginCatalogs.Lock()
	defer pluginCatalogs.Unlock()
	delete(pluginCatalogs.byPrefix, prefix)
}

// pluginText resolves key in a registered plugin catalog: the app's
// locale exact, then its language part, then the plugin's default.
func pluginText(key string) (string, bool) {
	pluginCatalogs.RLock()
	defer pluginCatalogs.RUnlock()
	var cat pluginCatalog
	prefixLen := 0
	for prefix, c := range pluginCatalogs.byPrefix {
		if strings.HasPrefix(key, prefix+".") && len(prefix) > prefixLen {
			cat, prefixLen = c, len(prefix)
		}
	}
	if prefixLen == 0 {
		return "", false
	}
	locale := i18n.Locale()
	if text, ok := cat.words[locale][key]; ok {
		return text, true
	}
	language := strings.SplitN(locale, "-", 2)[0]
	for _, tag := range cat.order {
		if strings.SplitN(tag, "-", 2)[0] == language {
			if text, ok := cat.words[tag][key]; ok {
				return text, true
			}
		}
	}
	if len(cat.order) > 0 {
		if text, ok := cat.words[cat.order[0]][key]; ok {
			return text, true
		}
	}
	return "", false
}
