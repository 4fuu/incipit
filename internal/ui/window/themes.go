package window

import (
	"log"
	"os"
	"path/filepath"
	"slices"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo"
)

// themeState holds built-in and custom color schemes loaded from <userData>/themes.
type themeState struct {
	store   *themes.Store
	entries []themes.Entry
	issues  []themes.LoadIssue
}

func openThemes(dir string) *themeState {
	ts := &themeState{}
	if dir != "" {
		ts.store = &themes.Store{Dir: dir}
	}
	ts.entries, ts.issues = ts.store.LoadAll()
	return ts
}

func (ts *themeState) reload() bool {
	entries, issues := ts.store.LoadAll()
	sameEntries := slices.EqualFunc(ts.entries, entries, func(a, b themes.Entry) bool {
		return a.Builtin == b.Builtin && a.Path == b.Path && a.Palette == b.Palette
	})
	sameIssues := slices.EqualFunc(ts.issues, issues, func(a, b themes.LoadIssue) bool {
		return a.Path == b.Path && a.Name == b.Name && a.Err.Error() == b.Err.Error()
	})
	if sameEntries && sameIssues {
		return false
	}
	ts.entries, ts.issues = entries, issues
	return true
}

func (ts *themeState) find(id string) (themes.Entry, bool) {
	for _, e := range ts.entries {
		if e.Spec.ID == id {
			return e, true
		}
	}
	return themes.Entry{}, false
}

func (a *AppState) useThemes(ts *themeState) {
	a.themes = ts
	a.showAppearance()
	a.refreshSettingsData()
}

func (a *AppState) activeTheme() themes.ResolvedPalette {
	values := a.Product.Appearance
	dark := values.Appearance.Resolved(a.systemDark) != appsettings.Daybreak
	return themes.Resolve(a.themes.entries, values.ResolvedThemeID(a.systemDark), dark).Palette
}

func (a *AppState) reloadThemes() {
	if !a.themes.reload() {
		return
	}
	a.showAppearance()
	a.refreshSettingsData()
}

func (a *AppState) bindThemeSettings() {
	a.Settings.Themes = a.themes.entries
	a.Settings.ThemeIssues = a.themes.issues
	a.Settings.ExportTheme = a.exportThemeDialog
	if a.themes.store != nil {
		a.Settings.ImportTheme = a.importThemeDialog
		a.Settings.OpenThemesFolder = a.openThemesFolder
		a.Settings.RemoveTheme = a.removeThemeDialog
	} else {
		a.Settings.ImportTheme = nil
		a.Settings.OpenThemesFolder = nil
		a.Settings.RemoveTheme = nil
	}
}

func (a *AppState) openThemesFolder() {
	dir := a.themes.store.Dir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.fail(locales.ThemeFolderUnavailable(), err)
		return
	}
	if err := mygo.Shell.OpenPath(dir); err != nil {
		a.fail(locales.ThemeFolderUnavailable(), err)
	}
}

func (a *AppState) importThemeDialog() {
	win := a.mainWindow
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    locales.ImportThemeTitle(),
			Multiple: true,
			Filters:  []mygo.FileFilter{{Name: locales.ThemeFiles(), Extensions: []string{"json"}}},
		})
		if err != nil {
			a.fail(locales.CouldntOpenDialog(), err)
			return
		}
		for _, p := range paths {
			data, readErr := os.ReadFile(p)
			if readErr != nil {
				a.fail(locales.ThemeImportFailedTitle(), readErr)
				continue
			}
			a.importThemeData(data, filepath.Base(p))
		}
	}()
}

// importThemeData validates and installs a theme JSON payload into the user's
// themes folder, prompting on custom ID conflicts. Shared by the file picker
// and future global drag-and-drop import flows.
func (a *AppState) importThemeData(data []byte, filename string) {
	store := a.themes.store
	plan, err := store.InspectImport(data, filename)
	if err != nil {
		a.fail(locales.ThemeImportFailedTitle(), err)
		return
	}
	overwrite := false
	if plan.Conflict {
		res, dialogErr := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             a.mainWindow,
			Type:               mygo.MessageWarning,
			Title:              locales.ThemeOverwriteTitle(),
			Message:            locales.ThemeOverwriteMessage(plan.Entry.Spec.ID, plan.Entry.Spec.Name),
			Buttons:            []string{locales.Cancel(), locales.ThemeOverwriteAction()},
			DefaultButton:      0,
			CancelButton:       0,
			DestructiveButtons: []int{1},
		})
		if dialogErr != nil {
			a.fail(locales.CouldntOpenDialog(), dialogErr)
			return
		}
		if res.Button != 1 {
			return
		}
		overwrite = true
	}
	entry, err := store.CommitImport(plan, overwrite)
	if err != nil {
		a.fail(locales.ThemeImportFailedTitle(), err)
		return
	}
	a.onUI(func() {
		a.reloadThemes()
		kind := appsettings.SetLightTheme
		if entry.Palette.Dark {
			kind = appsettings.SetDarkTheme
		}
		a.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
			Kind:    kind,
			ThemeID: entry.Spec.ID,
		}))
		a.Notices.Post(Notice{
			Kind:  NoticeInfo,
			Title: locales.ThemeImportedTitle(entry.Spec.Name),
		})
	})
}

func (a *AppState) exportThemeDialog(id string) {
	entry, ok := a.themes.find(id)
	if !ok {
		return
	}
	data, err := themes.Export(entry)
	if err != nil {
		a.fail(locales.ThemeExportFailedTitle(), err)
		return
	}
	win := a.mainWindow
	defaultName := entry.Spec.ID + themes.FileExtension
	go func() {
		path, dialogErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       locales.ExportThemeTitle(),
			DefaultPath: defaultName,
			Filters:     []mygo.FileFilter{{Name: locales.ThemeFiles(), Extensions: []string{"json"}}},
		})
		if dialogErr != nil {
			a.fail(locales.CouldntOpenDialog(), dialogErr)
			return
		}
		if path == "" {
			return
		}
		if writeErr := os.WriteFile(path, data, 0o644); writeErr != nil {
			a.fail(locales.ThemeExportFailedTitle(), writeErr)
			return
		}
		a.onUI(func() {
			a.Notices.Post(Notice{
				Kind:  NoticeInfo,
				Title: locales.ThemeExportedTitle(entry.Spec.Name),
			})
		})
	}()
}

func (a *AppState) removeThemeDialog(id string) {
	entry, ok := a.themes.find(id)
	if !ok || entry.Builtin {
		return
	}
	store := a.themes.store
	win := a.mainWindow
	go func() {
		res, dialogErr := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:             win,
			Type:               mygo.MessageWarning,
			Title:              locales.ThemeRemoveTitle(),
			Message:            locales.ThemeRemoveMessage(entry.Spec.Name),
			Buttons:            []string{locales.Cancel(), locales.Remove()},
			DefaultButton:      0,
			CancelButton:       0,
			DestructiveButtons: []int{1},
		})
		if dialogErr != nil {
			a.fail(locales.CouldntOpenDialog(), dialogErr)
			return
		}
		if res.Button != 1 {
			return
		}
		if err := store.Remove(id); err != nil {
			log.Printf("removing theme %s: %v", id, err)
			a.fail(locales.ThemeRemoveFailedTitle(), err)
			return
		}
		a.onUI(func() {
			a.reloadThemes()
		})
	}()
}
