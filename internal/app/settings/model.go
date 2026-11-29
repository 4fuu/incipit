package settings

import (
	"github.com/caelyreth/incipit/internal/app/fonts"
	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
)

// Category is one top-level settings page.
type Category uint8

const (
	Appearance Category = iota + 1
	Editor
	Plugins
	Updates
	Keymap
)

// AllCategories is display order.
var AllCategories = [...]Category{Appearance, Editor, Plugins, Updates, Keymap}

// Key names the category where the field's query does, $in:Keymap, and
// in its sections' identities, in every language.
func (c Category) Key() string {
	switch c {
	case Editor:
		return "Editor"
	case Plugins:
		return "Plugins"
	case Updates:
		return "Updates"
	case Keymap:
		return "Keymap"
	default:
		return "Appearance"
	}
}

// Title names the category in the language the app shows.
func (c Category) Title() string {
	switch c {
	case Editor:
		return locales.CategoryEditor()
	case Plugins:
		return locales.CategoryPlugins()
	case Updates:
		return locales.CategoryUpdates()
	case Keymap:
		return locales.CategoryKeymap()
	default:
		return locales.CategoryAppearance()
	}
}

// Description says what the category holds, in the language the app
// shows.
func (c Category) Description() string {
	switch c {
	case Editor:
		return locales.CategoryEditorDescription()
	case Plugins:
		return locales.CategoryPluginsDescription()
	case Updates:
		return locales.CategoryUpdatesDescription()
	case Keymap:
		return locales.CategoryKeymapDescription()
	default:
		return locales.CategoryAppearanceDescription()
	}
}

// Presentation is one app-wide writing-mode switch.
type Presentation uint8

const (
	PresentationMotion Presentation = iota + 1
	PresentationTypewriter
)

// ToggleSetting is one declarative switch row.
type ToggleSetting struct {
	Mode        Presentation
	Label       string
	Description string
	Value       bool
	Selector    string
}

// Shortcut is one command's key and whether the key is the person's choice.
// Group titles the command's scope, which is how the Keymap groups it.
type Shortcut struct {
	Command keymap.CommandID
	Label   string
	Scope   keymap.Scope
	Group   string
	// Policy is the editor policy declaring an editing command.
	Policy     string
	Bindings   []keymap.Chord
	Overridden bool
}

// Data is the complete declarative snapshot consumed by any settings view.
type Data struct {
	Shortcuts []Shortcut
	Policies  []Policy
	// PolicyValues are the person's policy values, which the showcases
	// play under.
	PolicyValues     policy.Values
	Appearance       []ToggleSetting
	AppearanceValues AppearanceSettings
	Plugins          PluginsData
}

// Shortcut returns command's entry.
func (d Data) Shortcut(command keymap.CommandID) (Shortcut, bool) {
	for _, shortcut := range d.Shortcuts {
		if shortcut.Command == command {
			return shortcut, true
		}
	}
	return Shortcut{}, false
}

// Owner returns the shortcut whose command holds chord.
func (d Data) Owner(chord keymap.Chord) (Shortcut, bool) {
	for _, shortcut := range d.Shortcuts {
		for _, binding := range shortcut.Bindings {
			if binding == chord {
				return shortcut, true
			}
		}
	}
	return Shortcut{}, false
}

// ChangeKind identifies one typed settings mutation.
type ChangeKind uint8

const (
	ChangePresentation ChangeKind = iota + 1
	ChangeBinding
	ChangeUnbind
	ChangeResetBinding
	ChangeAppearance
	ChangePolicy
	ChangePluginsEnabled
	ChangePluginEnabled
	ChangePluginRemove
	ChangePluginInstall
	ChangePluginBrowse
	ChangePluginLoad
	// ChangePluginCancel dismisses a pending plugin approval.
	ChangePluginCancel
	// ChangePluginOpen shows one installed plugin's panel, and
	// ChangePluginClose returns to the list.
	ChangePluginOpen
	ChangePluginClose
	// ChangePluginAccessOpen shows the selected plugin's access subpage,
	// and ChangePluginAccessClose returns to its panel.
	ChangePluginAccessOpen
	ChangePluginAccessClose
	// ChangePluginFetched carries a browse-and-discover fetch's result
	// back from the work that ran off the UI thread, and
	// ChangePluginInstalled carries a finished install back the same way.
	ChangePluginFetched
	ChangePluginInstalled
	// ChangePluginReadme carries a detail page's README back from the
	// work that fetched it.
	ChangePluginReadme
	// ChangePluginSort orders the unified plugin list, and
	// ChangePluginInstalledOnly narrows it to installed plugins.
	ChangePluginSort
	ChangePluginInstalledOnly
	// ChangePluginOptionsOpen shows the selected plugin's options
	// subpage, and ChangePluginOptionsClose returns to its detail page.
	ChangePluginOptionsOpen
	ChangePluginOptionsClose
	// ChangePluginDeveloperOpen shows the folder-load subpage, and
	// ChangePluginDeveloperClose returns to the plugin list.
	ChangePluginDeveloperOpen
	ChangePluginDeveloperClose
	// ChangePluginRun runs one of an installed plugin's services now.
	ChangePluginRun
)

// Change is a complete settings mutation. Only fields selected by Kind are read.
type Change struct {
	Kind         ChangeKind
	Presentation Presentation
	Value        bool
	Command      keymap.CommandID
	Binding      keymap.Chord
	// Displaced is the command that held Binding and gives it up in the same
	// change, so reassigning a taken shortcut is one atomic edit.
	Displaced  keymap.CommandID
	Appearance AppearanceChange
	// Option and OptionValue are a policy option and its new value.
	Option      string
	OptionValue any
	// PluginID, PluginInstall and PluginPath select what a plugin change
	// acts on. PluginConfirmed marks an install or load the page has shown
	// the capabilities of and the person approved.
	PluginID        string
	PluginService   string
	PluginInstall   *PluginInstall
	PluginPath      string
	PluginConfirmed bool
	// PluginFetch and PluginInstalled are the results plugin work that ran
	// off the UI thread reports back through State.Deliver.
	PluginFetch     *PluginFetch
	PluginInstalled *PluginInstallResult
	// PluginReadme is a detail page's fetched README, and PluginSort and
	// PluginInstalledOnly are the unified list's order and filter.
	PluginReadme        *PluginReadme
	PluginSort          PluginSort
	PluginInstalledOnly bool
}

// PluginReadme is a README fetched for the selected plugin. Run is the
// selection it was fetched for, so a result that arrives after another
// plugin was opened is dropped.
type PluginReadme struct {
	Run  uint64
	Key  string
	Text string
	Err  error
}

// PluginFetch is a browse-and-discover fetch's result: the entries each
// source returned and the failures that stood in their way. Run is the
// work the fetch started for, so a result from cancelled work is dropped.
type PluginFetch struct {
	Run         uint64
	Entries     []plugins.Entry
	BrowseErr   error
	Discovered  []plugins.Entry
	DiscoverErr error
}

// PluginInstallResult is a finished install: the release it ran, and its
// failure when it did not land.
type PluginInstallResult struct {
	Run     uint64
	Install PluginInstall
	Err     error
}

// PluginInstall is one registry release an install change installs.
type PluginInstall struct {
	Entry   plugins.Entry
	Version plugins.Version
}

// SetPresentation turns one writing mode on or off.
func SetPresentation(mode Presentation, value bool) Change {
	return Change{Kind: ChangePresentation, Presentation: mode, Value: value}
}

// Remap gives command binding.
func Remap(command keymap.CommandID, binding keymap.Chord) Change {
	return Change{Kind: ChangeBinding, Command: command, Binding: binding}
}

// RemapReplacing assigns binding to command and unbinds displaced, the
// command that held it, in the same change.
func RemapReplacing(command keymap.CommandID, binding keymap.Chord, displaced keymap.CommandID) Change {
	return Change{Kind: ChangeBinding, Command: command, Binding: binding, Displaced: displaced}
}

// Unbind takes command's key away.
func Unbind(command keymap.CommandID) Change {
	return Change{Kind: ChangeUnbind, Command: command}
}

// ResetBinding gives command its default key again.
func ResetBinding(command keymap.CommandID) Change {
	return Change{Kind: ChangeResetBinding, Command: command}
}

// AppearanceKind identifies one app-wide appearance mutation.
type AppearanceKind uint8

const (
	SetTheme AppearanceKind = iota + 1
	SetUIFontSize
	SetProseFontSize
	SetLineSpacing
	SetTypeface
	SetProseFont
	SetCJKForms
	SetDrawnMenus
)

// AppearanceChange is one neutral theme or text-size request. The accent
// is no setting: it follows the group of the sheet open.
type AppearanceChange struct {
	Kind     AppearanceKind
	Theme    uint8
	FontSize float32
	Spacing  float32
	// Typeface is SetTypeface's style, Font SetProseFont's chosen family
	// ("" for the system generic font matching Typeface), and Forms
	// SetCJKForms' language (internal/app/fonts), empty for the system's fonts.
	Typeface fonts.Style
	Font     string
	Forms    string
	// Drawn is SetDrawnMenus' choice: the app's own menus on macOS.
	Drawn bool
}

func NewAppearanceChange(change AppearanceChange) Change {
	return Change{Kind: ChangeAppearance, Appearance: change}
}
