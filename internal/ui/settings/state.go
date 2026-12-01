// Package settings draws the app's settings, from declarative settings
// data, as sections the field shows as cards (view.go). Validation stays
// in the application layer.
package settings

import (
	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	appupdater "github.com/caelyreth/incipit/internal/app/updater"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type State struct {
	// Query is the words the sections are found by, as last drawn.
	Query string
	// Key is the shortcut the query's $key names, spelled as the Keymap
	// spells it: the actions it finds are those it runs.
	Key   string
	Data  appsettings.Data
	Theme theme.Settings
	// Appearance is the theme mode chosen, System among them, which Theme shows
	// resolved.
	Appearance appsettings.ThemeChoice
	Apply      func(appsettings.Change)
	// PluginRun reports the last manual attempt for a service, or nil before it runs.
	PluginRun       func(id, handler string) *PluginServiceRun
	PluginLog       func(id string) string
	ExportPluginLog func(id string)
	Notify          func(message string)
	// Themes are all available color schemes (built-in and custom) and any
	// load issues found in the custom themes folder.
	Themes           []themes.Entry
	ThemeIssues      []themes.LoadIssue
	ImportTheme      func()
	OpenThemesFolder func()
	ExportTheme      func(id string)
	RemoveTheme      func(id string)

	// Recording hears when a shortcut recording starts and ends, so the
	// host can stand its menu's keys down meanwhile. Reserved names what
	// keeps a key for itself, as a menu item of the system's, which no
	// action can be given.
	Recording func(bool)
	Reserved  func(keymap.Chord) (string, bool)
	// Find searches the settings for words, as a card that names another
	// asks to show it.
	Find    func(words string)
	Animate bool
	// Fonts are the downloadable faces for Latin, Chinese and Japanese, and
	// Font does what the Typeface section asks of one. SystemFonts lists the
	// available font families (app-registered and system-installed) for the
	// prose font picker.
	Fonts       []FontRow
	Font        func(id string, act FontAct)
	SystemFonts []ui.FontFamily

	// Languages are those the app is written in, its own first; Language
	// is the one chosen, "" while the app follows the system's, and
	// SetLanguage chooses one, "" for the system's.
	Languages   []string
	Language    string
	SetLanguage func(tag string)

	// Updates holds the current updater state and callbacks wired to the
	// background updater service.
	Updates                appupdater.Snapshot
	UpdateCheck            func()
	UpdateDownload         func()
	UpdateCancel           func()
	UpdateSkip             func()
	UpdateRestart          func()
	UpdateSetAutoChecks    func(bool)
	UpdateSetAutoDownloads func(bool)
	UpdateSetChannel       func(string)
	UpdateOpenURL          func(string)

	// Notebook holds the active notebook location, verified backups, and
	// user actions for revealing, relocating, or restoring a backup.
	NotebookRoot       string
	PendingRoot        string
	Backups            []BackupOption
	RevealNotebook     func()
	ChangeNotebook     func()
	RestoreBackup      func(BackupOption)
	ChoosePluginFolder func(current string, selected func(string))

	// In any section, the command whose shortcut is being recorded and the
	// row or sentence it was started from, and a recorded shortcut another
	// command already holds, awaiting a decision there.
	keyEditing  keymap.CommandID
	keyHost     string
	keyReturn   string
	keyQuiet    string
	keyConflict *keyConflict
	// pluginPath is the folder the Plugins page's developer card loads.
	pluginPath         string
	pluginMarket       bool
	pluginMarketOpened bool
	pluginSearch       string
	pluginDetail       string
	pluginUninstall    bool
	pluginLogOpen      bool
	pluginLogScroll    ui.ScrollState
	// textDrafts are free-form option values being edited, by option key;
	// a draft is applied by its Save button or Enter.
	textDrafts map[string]string
	// recorders is what each open or closing recorder shows, by host.
	recorders map[string]recorderView
	// reported is the recording last told to Recording.
	reported    bool
	fontPicker  fontPickerState
	themePicker themePickerState
	backupsOpen bool
}

// BackupOption describes one verified notebook backup selectable in Settings.
type BackupOption struct {
	Path string
	Date string
	Size string
}

type keyConflict struct {
	Command keymap.CommandID
	Target  keymap.Chord
	Owner   appsettings.Shortcut
	// Reserved marks a key the system keeps, which no action can take.
	Reserved bool
}

func New() *State {
	return &State{Theme: theme.DefaultSettings(), Animate: true}
}

func (s *State) apply(change appsettings.Change) {
	if s.Apply != nil {
		s.Apply(change)
	}
}

func (s *State) motion(c *ui.Context) bool {
	return s != nil && components.MotionEnabled(c, s.Animate)
}
