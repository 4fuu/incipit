package plugins

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const localesDir = "locales"

// A locale file is small: a plugin's label keys and their words. The cap
// keeps a hostile or broken file from filling memory.
var maxLocaleBytes int64 = 1 << 20

var localeTagPattern = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)

// pluginPrefix is the namespace the bridge gives a plugin's label keys.
func pluginPrefix(id string) string {
	return "js." + id
}

// readLocales loads the words of every locale the manifest declares,
// checking the tags and that the files hold the plugin's own keys as a
// flat object of strings.
func readLocales(dir string, manifest Manifest) (map[string]map[string]string, error) {
	if len(manifest.Locales) == 0 {
		return nil, fmt.Errorf("%s: a plugin must declare at least one locale", manifestName)
	}
	prefix := pluginPrefix(manifest.ID) + "."
	words := make(map[string]map[string]string, len(manifest.Locales))
	for _, tag := range manifest.Locales {
		if !localeTagPattern.MatchString(tag) {
			return nil, fmt.Errorf("%s: invalid locale %q", manifestName, tag)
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
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, fmt.Errorf("key %q is not a string", key)
		}
		if !strings.HasPrefix(key, prefix) {
			return nil, fmt.Errorf("key %q is not under %q", key, prefix)
		}
		words[key] = text
	}
	return words, nil
}
