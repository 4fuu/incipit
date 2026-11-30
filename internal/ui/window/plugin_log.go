package window

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo"
)

const pluginLogEntries = 200

func (h *serviceHost) appendPluginLog(id, message string) {
	// Bound plugin-written text as well as the number of entries.
	if len(message) > 4096 {
		message = strings.ToValidUTF8(message[:4096], "") + "…"
	}
	entry := time.Now().Format("15:04:05") + "  " + message
	h.mu.Lock()
	if h.closed || h.plugins[id] == nil {
		h.mu.Unlock()
		return
	}
	entries := h.logs[id]
	if len(entries) == pluginLogEntries {
		copy(entries, entries[1:])
		entries[len(entries)-1] = entry
	} else {
		entries = append(entries, entry)
	}
	h.logs[id] = entries
	h.mu.Unlock()
	h.app.Notices.invalidate()
}

func (a *AppState) pluginLog(id string) string {
	if a.services == nil {
		return ""
	}
	a.services.mu.Lock()
	defer a.services.mu.Unlock()
	return strings.Join(a.services.logs[id], "\n")
}

func (a *AppState) exportPluginLog(id string) {
	text := a.pluginLog(id)
	if text == "" {
		return
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: a.mainWindow, Title: locales.PluginsExportLog(), DefaultPath: filepath.Base(id) + ".log",
		Filters: []mygo.FileFilter{{Name: locales.PluginsRunLogs(), Extensions: []string{"log"}}},
	})
	if err == nil && path != "" {
		err = os.WriteFile(path, []byte(text+"\n"), 0o600)
	}
	a.fail(locales.PluginsLogExportFailed(), err)
}
