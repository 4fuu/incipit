package plugins

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/i18n"
)

const localesDir = "locales"

// A locale file is small: a plugin's label keys and their words. The cap
// keeps a hostile or broken file from filling memory.
var maxLocaleBytes int64 = 1 << 20

var localeTagPattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)

// shippedLanguages are the languages the app itself ships, read before
// any language pack adds one: a pack may only add languages these lack.
var shippedLanguages = locales.Catalog.Languages()

// pluginPrefix is the namespace the bridge gives a plugin's label keys.
func pluginPrefix(id string) string {
	return "js." + id
}

// readLocales loads the words of every locale the manifest declares,
// checking the tags and that the files hold the plugin's own keys as a
// flat object of strings. A language pack's files hold the app's keys
// instead, for languages the app does not ship yet.
func readLocales(dir string, manifest Manifest) (map[string]map[string]string, error) {
	if len(manifest.Locales) == 0 {
		return nil, fmt.Errorf("%s: a plugin must declare at least one locale", manifestName)
	}
	prefix := pluginPrefix(manifest.ID) + "."
	if manifest.LanguagePack {
		prefix = ""
	}
	words := make(map[string]map[string]string, len(manifest.Locales))
	for _, tag := range manifest.Locales {
		if !localeTagPattern.MatchString(tag) {
			return nil, fmt.Errorf("%s: invalid locale %q", manifestName, tag)
		}
		if manifest.LanguagePack {
			if i18n.Normalize(tag) != tag {
				return nil, fmt.Errorf("%s: locale %q is not a BCP 47 tag in its canonical form", manifestName, tag)
			}
			if slices.Contains(shippedLanguages, tag) {
				return nil, fmt.Errorf("%s: language %q is one the app ships", manifestName, tag)
			}
		}
		catalog, err := readLocale(dir, tag, prefix)
		if err != nil {
			return nil, fmt.Errorf("%s: locale %q: %w", manifestName, tag, err)
		}
		words[tag] = catalog
	}
	return words, nil
}

func readLocale(dir, tag, prefix string) (map[string]string, error) {
	path, err := containedPath(dir, localesDir+"/"+tag+".json")
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxLocaleBytes+1))
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(data)) > maxLocaleBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxLocaleBytes)
	}
	var flat map[string]json.RawMessage
	if err := json.Unmarshal(data, &flat); err != nil {
		return nil, err
	}
	words := make(map[string]string, len(flat))
	for key, raw := range flat {
		if strings.HasPrefix(key, "@") {
			// Metadata keys, as "@@locale", are the catalog's.
			continue
		}
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, fmt.Errorf("key %q is not a string", key)
		}
		if prefix != "" && !strings.HasPrefix(key, prefix) {
			return nil, fmt.Errorf("key %q is not under %q", key, prefix)
		}
		words[key] = text
	}
	return words, nil
}

// registerLanguagePack adds an enabled pack's languages to the app's
// catalog. Catalog.Add only adds languages, so the ones it added stay
// available for the rest of the run, even after the pack is turned off.
func registerLanguagePack(installed Installed) error {
	if _, err := readLocales(installed.Dir, installed.Manifest); err != nil {
		return err
	}
	have := locales.Catalog.Languages()
	missing := false
	for _, tag := range installed.Manifest.Locales {
		if !slices.Contains(have, tag) {
			missing = true
			break
		}
	}
	if !missing {
		return nil
	}
	return locales.Catalog.Add(os.DirFS(filepath.Join(installed.Dir, localesDir)))
}
