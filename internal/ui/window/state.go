package window

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/app/library"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/storage"
	appupdater "github.com/caelyreth/incipit/internal/app/updater"
	"github.com/caelyreth/incipit/internal/app/workspace"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/caelyreth/incipit/internal/ui/shell"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// AppState owns one main-window notebook and its app-wide settings.
type AppState struct {
	Workspace *workspace.Workspace
	Settings  settings.State
	Product   appsettings.State
	Shell     *shell.State
	// Notices tells the user what happened apart from what they did, as
	// toasts at the window's foot.
	Notices *NoticeCenter
	updater *appupdater.Service
	// sessionsRev moves on whenever a session comes, goes or is summed up
	// anew, and as the shell is refreshed; projected keeps the shell's view
	// of the library while it and the library are unchanged. Sessions come
	// and go through putSession and dropSession.
	sessionsRev uint64
	projected   *projections
	mainWindow  *mygo.Window
	// exporting is the export its window shows, while it is open;
	// exportDir is the folder last exported into this session,
	// exportFrontMatter whether front matter was last asked for, and
	// exportPDF whether PDF was.
	exporting         *exportJob
	exportWindow      *mygo.Window
	exportDir         string
	exportFrontMatter bool
	exportPDF         bool
	// menu is the application menu; recording stands its keys down while
	// the settings record a shortcut (recordingKey) or the pill takes the
	// keys pressed (pressingKey).
	menu       *mygo.Menu
	systemKeys map[*mygo.MenuItem]string
	// menuItems are the menu's items by the command each runs,
	// offerItems the Format menu's for what the rules offer, menuShown
	// what each was last given (syncMenu), menuKeys the keymap their keys
	// are spelled for, and menuOffers what the rules offered, kept to be
	// filled again.
	menuItems  map[keymap.CommandID]*commandItem
	offerItems []offerItem
	menuShown  map[*mygo.MenuItem]menuShown
	menuKeys   *keymap.Keymap
	menuOffers map[vocab.CommandID]engine.Offered
	// fresh are the sheets made this run, which go if closed empty.
	fresh map[workspace.PageID]bool
	// undoItem and redoItem are Edit's Undo and Redo for the field.
	undoItem, redoItem *mygo.MenuItem
	// undoField is whether Undo and Redo were last the field's.
	undoField *bool
	// recording is whether the menu's keys stand down (standKeysDown).
	recording, recordingKey, pressingKey bool
	// colors carries every window through a theme or accent change at once.
	colors theme.Transition
	// systemDark is whether the system's appearance is dark, which the
	// System theme follows, as last read while it was chosen; running is
	// set once the app runs and can ask.
	systemDark, running bool
	closing             atomic.Bool
	quitConfirmed       bool
	quitAsking          bool
	userDataDir         string
	// fonts are the faces for Chinese and Japanese, kept and coming.
	fonts *fontState
	// themes holds built-in and custom user color schemes.
	themes *themeState
	// language is the language the app chose to show (mygo.App.ChosenLocale),
	// "" while it follows the system's, as the app last heard once ready.
	language string
	// sessions are the pages' sessions by identity, which the notebook
	// saves.
	sessions map[workspace.PageID]*sheetSession
	// notebook keeps the pages on disk; nil holds them in memory alone.
	notebook *notebook
	// services runs the enabled plugins' async services; nil until one is
	// enabled.
	services *serviceHost
	// windowHidden is whether the main window shows nothing, as View reads
	// it each frame; background services gate their ticks on it.
	windowHidden atomic.Bool
	// opening marks an editor opened since the last frame drawn whole
	// (markOpening).
	opening bool
	// library files the pages as the field shows them.
	library *library.Library
	// nextKey is the notebook key the next new page takes.
	nextKey storage.PageKey
	// written is the words written each day.
	written written
	// nextView numbers the editors' views.
	nextView uint64
	// chrome is the editor state the footer and formatting toolbar last
	// showed.
	chrome chromeKey
	// settingsDirty waits for the next write of the settings record.
	// settingsLocked is set when a newer schema version was read so
	// defaults or session changes never overwrite future preferences.
	settingsDirty  bool
	settingsLocked bool
	// pendingRoot holds a relocated folder awaiting restart.
	pendingRoot string
	// backupsCached caches verified backups for Settings without blocking
	// every refreshSettingsData pass.
	backupsMu     sync.Mutex
	backupsWg     sync.WaitGroup
	backupsCached []settings.BackupOption
	backupsRoot   string
	backupsSeq    uint64
	settingsShown bool
	// shownPictures decodes the notebook's pictures for every page, and
	// cardPictures them small for the cards in the field.
	shownPictures, cardPictures *page.Pictures
	// finder keeps the search index in step and answers searches.
	finder *finder
	// sought is the column a sheet's find last ran in, while seeking.
	sought  workspace.ColumnID
	seeking bool
	// shortcutMap caches globalShortcut resolution while Product.Keymap is unchanged.
	shortcutMap *keymap.Keymap
	shortcuts   []globalShortcut
}

// NewAppState is a notebook held in memory alone, as tests use.
func NewAppState() (*AppState, error) {
	return newAppState(nil)
}

// OpenAppState opens the notebook a store holds, and saves it there as it
// changes.
func OpenAppState(store *storage.Store) (*AppState, error) {
	return newAppState(store)
}

func newAppState(store *storage.Store) (*AppState, error) {
	app := &AppState{
		Notices:  &NoticeCenter{},
		sessions: map[workspace.PageID]*sheetSession{},
		nextKey:  1,
		Product:  appsettings.DefaultState(),
		fonts:    openFonts(""),
		themes:   openThemes(""),
	}
	app.updater = app.newUpdaterService("")
	sessions, layout, err := app.openNotebook(store)
	if err != nil {
		return nil, err
	}
	pages, err := workspace.Restore(sessions, layout, app.createPage)
	if err != nil {
		return nil, err
	}
	app.Workspace = pages
	if err := app.openFinder(store); err != nil {
		return nil, err
	}
	app.Settings = *settings.New()
	app.Shell = shell.New()
	app.Shell.Colors = &app.colors
	if err := app.loadSettings(store); err != nil {
		return nil, err
	}
	// Plugin work that reaches the network reports back through the
	// window's own apply path, on the UI thread.
	app.Product.Deliver = app.deliverSettings
	app.Shell.Settings = app.appearanceSettings()
	app.Shell.Appearance = app.Product.Presentation
	app.BindShell()
	return app, nil
}

// loadSettings restores the saved appearance, writing modes, keymap and
// policy values. A record that cannot be read or compiled is replaced by
// the defaults; the pages are untouched.
func (a *AppState) loadSettings(store *storage.Store) error {
	if store == nil {
		return nil
	}
	data, err := store.LoadSettings()
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	if err := a.Product.Decode(data); err != nil {
		a.Product = appsettings.DefaultState()
		if errors.Is(err, appsettings.ErrNewerVersion) {
			a.settingsLocked = true
			a.Notices.Post(Notice{
				ID:          "settings.load",
				Kind:        NoticeWarning,
				Sticky:      true,
				Title:       locales.SettingsVersionNewer(),
				Description: locales.SettingsVersionNewerDescription(),
			})
			return nil
		}
		a.settingsDirty = true
		a.saveSettings()
		a.Notices.Post(Notice{
			ID: "settings.load", Kind: NoticeWarning, Title: locales.SettingsReset(),
			Description: locales.SettingsResetDescription(),
		})
	}
	return nil
}

func (a *AppState) BindShell() {
	a.Shell.Sheet = a.sheetView
	a.Shell.SelectColumn = func(name string) {
		col, ok := columnOf(name)
		if !ok {
			return
		}
		if err := a.Workspace.Focus(col); err != nil {
			a.fail(locales.CouldntGoToSheet(), err)
			return
		}
		a.selectMounted()
	}
	a.Shell.Library = a
	a.Shell.Thumbnail = a.thumbnail
	a.Shell.CloseColumnID = a.closeColumn
	a.Shell.SplitColumnID = a.splitColumn
	a.Shell.Commands = a.commandCatalog
	a.Shell.Binding = func(id string) string { return bindingLabel(a.Product.Keymap, keymap.CommandID(id)) }
	a.Shell.Wrote = func() time.Time {
		var last time.Time
		for _, session := range a.sessions {
			for _, el := range session.columns {
				if at := el.Editor.Wrote(); at.After(last) {
					last = at
				}
			}
		}
		return last
	}
	a.Shell.KeyOf = func(id string) (ui.Modifiers, ui.Key, bool) {
		chord, ok := a.Product.Keymap.ChordFor(keymap.CommandID(id))
		if !ok {
			return 0, 0, false
		}
		return keymap.Native(chord, keymap.PlatformCurrent)
	}
	a.Shell.RunCommand = func(id string) {
		if err := a.routeCommand(keymap.CommandID(id)); err != nil {
			a.fail(locales.CouldntRunCommand(), err)
		}
	}
	a.Shell.AppSettings = fieldSettings{a}
	a.Settings.Find = a.Shell.FindSettings
	a.Settings.ChoosePluginFolder = a.choosePluginFolder
	a.refreshSettingsData()
	a.Shell.Find = a.findQuery
	a.Shell.FindStep = a.findStep
	a.Shell.EndFind = a.endFind
	a.Shell.GoToOutline = func(node uint64) {
		if el := a.frontEditor(); el != nil {
			el.ScrollToUnit(doc.ID(node))
		}
	}
	a.Shell.Typewriter = func(on bool) {
		a.setPresentation(appsettings.PresentationTypewriter, on)
	}
	a.Shell.Tools = func() []components.ToolGroup {
		if el := a.frontEditor(); el != nil {
			return el.Tools(vocab.SurfaceDock)
		}
		return nil
	}
	a.Shell.RunTool = func(id string) {
		if el := a.frontEditor(); el != nil {
			el.RunTool(id)
			a.refreshEditorChrome()
		}
	}
	a.refreshShell()
}

// sheetView is an open column's page where the shell sets it: its editor
// in the column, set as frame says. A column whose page takes the
// keyboard comes to the front, as clicking into a sheet open beside
// others on the desk does.
func (a *AppState) sheetView(c *ui.Context, open shell.Page, frame shell.SheetFrame) {
	session, ok := a.sessionOf(open.ID)
	col, isColumn := columnOf(open.Column)
	if !ok || !isColumn {
		return
	}
	semantic, moving := a.sheetTheme(session, open.ID, c.Now())
	if moving {
		c.AnimationFrame()
	}
	box := ui.Column(c).Key("page-" + open.Column).Role(ui.RoleGroup).Label(locales.Page()).FillHeight().WidthPercent(100)
	box.Children(func() {
		el := a.columnElement(session, col)
		if el == nil {
			return
		}
		el.Theme = semantic
		el.Prose = frame.Prose
		el.Top, el.Bottom, el.Dock = frame.Top, frame.Bottom, frame.Dock
		el.LayoutWidth, el.Inset = frame.LayoutWidth, frame.Inset
		el.Typewriter = a.Product.Presentation.Typewriter
		el.Keys = a.Product.Keymap
		el.UIFontSize = frame.UIFontSize
		// A press on what takes no focus, as a pane's background, leaves
		// the focus nowhere: typing belongs to the page then, its caret
		// shown, unless a field of the shell is taking it.
		if frame.Claim || frame.Focus && !a.Shell.FocusWithin(c) && !a.Shell.Typing() {
			el.Focus()
		}
		ui.Box(c).Key(fmt.Sprintf("editor-%d", el.Editor.View)).WidthPercent(100).Grow(1).Clip().Children(func() {
			el.View(c)
		})
	})
	if front, ok := a.Workspace.Front(); box.FocusWithin() && (!ok || front != col) {
		if err := a.Workspace.Focus(col); err != nil {
			a.fail(locales.CouldntGoToSheet(), err)
			return
		}
		a.selectMounted()
	}
}

func (a *AppState) refreshToolbarState() {
	if a == nil || a.Shell == nil {
		return
	}
	a.Shell.Toolbar = shell.ToolbarState{
		Typewriter:        a.Product.Presentation.Typewriter,
		TypewriterEnabled: true,
		Bindings:          shell.ToolbarBindings{Typewriter: bindingLabel(a.Product.Keymap, keymap.Typewriter)},
	}
}

func (a *AppState) togglePresentation(mode appsettings.Presentation, callback func(bool)) {
	on := !a.Product.Presentation.Get(mode)
	if callback != nil {
		callback(on)
		return
	}
	a.setPresentation(mode, on)
}

func (a *AppState) navigatePage(forward bool) {
	if _, ok := a.Workspace.Navigate(forward); ok {
		a.selectMounted()
	}
}

// findPage is Go to Sheet: on the desk its switcher, which stays there;
// elsewhere the field's search.
func (a *AppState) findPage() {
	if a == nil || a.Shell == nil {
		return
	}
	if !a.Shell.OpenSwitcher() {
		a.Shell.Search()
	}
}

func (a *AppState) selectMounted() {
	a.captureViews()
	a.refreshShell()
	a.syncMenu()
}

// newSheet makes a sheet in the group the library shows, in front.
func (a *AppState) newSheet() { a.NewSheet(a.Shell.CurrentGroup(), shell.Last) }

// closeActive closes the column in front, as the shell closes one: the
// one beside it comes in front.
func (a *AppState) closeActive() {
	if col, ok := a.Workspace.Front(); ok {
		a.Shell.CloseColumn(columnName(col))
	}
}

// splitActive opens the sheet in front again beside it.
func (a *AppState) splitActive() {
	if col, ok := a.Workspace.Front(); ok {
		a.splitColumn(columnName(col))
	}
}

// closeColumn closes a column, and its sheet with its last.
func (a *AppState) closeColumn(name string) {
	col, ok := columnOf(name)
	if !ok {
		return
	}
	page, ok := a.Workspace.ColumnPage(col)
	if !ok {
		return
	}
	a.captureViews()
	if err := a.Workspace.Close(col); err != nil {
		a.fail(locales.CouldntCloseSheet(), err)
		return
	}
	if !slices.Contains(a.Workspace.Opened(), page) {
		// A sheet made this run and closed with nothing in it was never
		// written: it goes, as a new note left empty does, rather than
		// piling up as Untitled.
		discard := a.fresh[page] && a.emptyPage(page)
		delete(a.fresh, page)
		if session, ok := a.sessions[page]; discard && ok && a.library.TrashSheet(library.SheetID(session.key), time.Now()) == nil {
			a.DeleteSheet(sheetName(page))
		}
	}
	a.selectMounted()
}

// splitColumn opens a column's sheet again beside it, where it stands in
// the column, and brings it in front.
func (a *AppState) splitColumn(name string) {
	col, ok := columnOf(name)
	if !ok {
		return
	}
	a.captureViews()
	if _, err := a.Workspace.Split(col); err != nil {
		a.fail(locales.CouldntSplitSheet(), err)
		return
	}
	a.selectMounted()
}

// emptyPage reports whether the page truly holds nothing: zero blocks or
// a single empty paragraph with no inline objects (so fresh image-only or
// formula/code sheets are preserved).
func (a *AppState) emptyPage(page workspace.PageID) bool {
	session, ok := a.sessions[page]
	if !ok {
		return false
	}
	snap := session.text()
	if snap == nil {
		return !session.saved && session.summary.Words == 0 && session.summary.Title == "" && session.summary.Excerpt == ""
	}
	root := snap.Root()
	if root == nil || root.NumSlots() == 0 {
		return true
	}
	children := root.Slot(0).Children()
	if len(children) == 0 {
		return true
	}
	if len(children) > 1 {
		return false
	}
	only := children[0]
	if only == nil || only.Kind() != profile.Paragraph {
		return false
	}
	if only.NumSlots() == 0 {
		return true
	}
	return only.Slot(0).Len() == 0 && strings.TrimSpace(only.Text()) == ""
}

func (a *AppState) refreshShell() {
	a.sessionsRev++
	a.Shell.Open = nil
	for _, col := range a.Workspace.Columns() {
		a.Shell.Open = append(a.Shell.Open, shell.Page{
			ID:     sheetName(col.Page.ID),
			Column: columnName(col.ID),
			Title:  col.Page.Title,
		})
	}
	a.Shell.ActivePage, a.Shell.ActiveColumn = "", ""
	if col, ok := a.Workspace.Front(); ok {
		page, _ := a.Workspace.ColumnPage(col)
		a.Shell.ActivePage, a.Shell.ActiveColumn = sheetName(page), columnName(col)
	}
	a.closeColumns()
	a.refreshEditorChrome()
	a.refreshToolbarState()
}

func (a *AppState) refreshSettingsData() {
	a.Settings.Data = a.Product.Data()
	a.Settings.Theme = a.Shell.Settings
	a.Settings.Appearance = a.Product.Appearance.Appearance
	a.Settings.Animate = a.Product.Presentation.Motion
	a.Settings.Recording = a.setRecording
	a.Settings.Reserved = a.reservedKey
	a.Settings.Fonts, a.Settings.Font = a.fonts.rows(), a.fontAct
	a.Settings.SystemFonts = a.fonts.families()
	a.bindThemeSettings()
	a.bindNotebookSettings()
	a.Settings.Languages, a.Settings.Language, a.Settings.SetLanguage = mygo.App.Languages(), a.language, a.chooseLanguage
	a.bindUpdaterSettings()
	a.Settings.Apply = a.applySettings
	a.Settings.PluginRun = a.pluginServiceRun
	a.Settings.PluginLog = a.pluginLog
	a.Settings.ExportPluginLog = a.exportPluginLog
	a.Settings.Notify = a.Notices.Notify
}

// applySettings runs one settings change and what the window does after
// it: a plugin change recompiles the program and syncs the services, a
// keymap change rebuilds the menu, and the pages redraw from the new data.
func (a *AppState) applySettings(change appsettings.Change) {
	if change.Kind == appsettings.ChangePluginRun {
		a.runPluginService(change.PluginID, change.PluginService)
		return
	}
	outcome, err := a.Product.Apply(change)
	if err != nil {
		a.fail(locales.CouldntChangeSetting(), err)
		return
	}
	if outcome.PolicyChanged {
		if isPluginChange(change.Kind) {
			a.syncPlugins()
		}
		a.applyPolicy()
		a.syncPluginServices()
	}
	if outcome.KeymapChanged {
		a.syncMenu()
		a.refreshToolbarState()
	}
	switch change.Kind {
	case appsettings.ChangeAppearance:
		a.applyAppearance()
	case appsettings.ChangePresentation:
		a.refreshAppearance()
	}
	a.settingsChanged()
	a.refreshSettingsData()
	if outcome.PolicyChanged && isPluginChange(change.Kind) {
		a.Shell.RefreshSettings()
	}
}

// deliverSettings applies the change plugin work finished with, on the UI
// thread, so the page shows its result and the rest of the window follows
// the host.
func (a *AppState) deliverSettings(change appsettings.Change) {
	a.onUI(func() { a.applySettings(change) })
}

// settingsChanged queues the settings record; the saver writes it after
// its settle delay, beside the workspace layout.
func (a *AppState) settingsChanged() {
	if a == nil || a.notebook == nil || a.notebook.closed || a.settingsLocked {
		return
	}
	a.settingsDirty = true
	a.saveSettings()
}

func (a *AppState) saveSettings() {
	if a == nil || !a.settingsDirty || a.settingsLocked || a.notebook == nil || a.notebook.closed {
		return
	}
	data, err := a.Product.Encode()
	if err != nil {
		a.fail(locales.CouldntSaveSettings(), err)
		return
	}
	a.notebook.saver.Settings(data)
	a.settingsDirty = false
}

// applyAppearance moves every window to the chosen theme together: the
// views blend their colors over ThemeTransition, and the native chrome,
// window backgrounds and traffic lights follow the new scheme.
func (a *AppState) applyAppearance() {
	if a.running {
		mygo.Theme.SetSource(themeSource(a.Product.Appearance.Appearance))
	}
	a.readSystem()
	a.showAppearance()
}

// showAppearance moves the windows to the theme the settings resolve to,
// the native appearance left as it is.
func (a *AppState) showAppearance() {
	a.Shell.Settings = a.appearanceSettings()
	target := a.Shell.Settings.Semantic()
	if a.Product.Presentation.Motion {
		a.colors.Retarget(target, time.Now())
	} else {
		a.colors.Jump(target)
	}
	if window := a.mainWindow; window != nil && !window.IsDestroyed() {
		_ = window.SetBackgroundColor(colorHex(target.Surface.Background))
		window.Invalidate()
	}
	a.refreshAppearance()
}

func (a *AppState) refreshAppearance() {
	a.Shell.Appearance = a.Product.Presentation
	a.refreshShell()
}

func (a *AppState) setPresentation(mode appsettings.Presentation, on bool) {
	if a == nil {
		return
	}
	outcome, err := a.Product.Apply(appsettings.SetPresentation(mode, on))
	if err != nil {
		a.fail(locales.CouldntChangeSetting(), err)
		return
	}
	if outcome.Applied {
		a.settingsChanged()
	}
	a.refreshAppearance()
	a.refreshSettingsData()
}

// themeSource is the native appearance of the theme chosen, so traffic
// lights, menus and window chrome agree with the painted theme.
func themeSource(choice appsettings.ThemeChoice) mygo.ThemeSource {
	switch choice {
	case appsettings.Daybreak:
		return mygo.ThemeLight
	case appsettings.System:
		return mygo.ThemeSystem
	}
	return mygo.ThemeDark
}

// followSystem reads the system's appearance and follows it from then on:
// with the System theme the app turns to Starfield or Daybreak as it
// changes. At launch the theme shows at once, before the window does.
func (a *AppState) followSystem() {
	a.running = true
	a.readSystem()
	a.Shell.Settings = a.appearanceSettings()
	a.colors.Jump(a.Shell.Settings.Semantic())
	a.refreshSettingsData()
	// It is told as the system's appearance changes, and as the app sets
	// its own (applyAppearance), which this must not set again.
	mygo.Theme.OnUpdated(func() {
		if a.Product.Appearance.Appearance != appsettings.System {
			return
		}
		dark := mygo.Theme.IsDark()
		if dark == a.systemDark {
			return
		}
		a.systemDark = dark
		a.showAppearance()
		a.refreshSettingsData()
	})
}

// readSystem reads whether the system's appearance is dark while the
// System theme is chosen: only then does the app follow the system's, the
// others forcing their own.
func (a *AppState) readSystem() {
	if a.running && a.Product.Appearance.Appearance == appsettings.System {
		a.systemDark = mygo.Theme.IsDark()
	}
}

// appearanceSettings is the display the settings choose, the prose in the
// faces kept.
func (a *AppState) appearanceSettings() theme.Settings {
	values := a.Product.Appearance
	settings := theme.DefaultSettings().WithPalette(a.activeTheme())
	settings.ProseFamily = a.fonts.family(values.Typeface, values.ProseFont, values.CJKForms)
	settings.UIFontSize = values.UIFontSize
	settings.ProseFontSize = values.ProseFontSize
	settings.LineSpacing = values.LineSpacing
	settings.DrawnMenus = values.DrawnMenus
	return settings
}

// View composes the shell and the notices.
func (a *AppState) View(c *ui.Context) {
	if a == nil || a.Shell == nil {
		return
	}
	a.observeWindowHidden(c.WindowHidden())
	a.refreshEditorChrome()
	semantic, _ := a.colors.At(a.Shell.Settings, c.Now())
	animate := components.MotionEnabled(c, a.Shell.Appearance.Motion)
	inSettings := a.Shell.InSettings() && !a.Shell.OnDesk()
	if inSettings {
		a.syncBackupsToSettings()
		if !a.settingsShown {
			a.settingsShown = true
			if a.themes.store != nil {
				a.reloadThemes()
			}
			if a.notebook != nil && a.notebook.store != nil {
				a.refreshBackupsAsync(a.notebook.store.Root())
			}
		}
	} else {
		a.settingsShown = false
	}
	a.pressedCommands(c)
	a.Shell.View(c)
	a.Settings.PluginDialog(c, semantic)
	// The menu follows the scene in front and what it holds.
	a.syncMenu()
	// An open find follows the page in front.
	a.followFind()
	// What this frame changed names its page and goes to the notebook.
	a.summarize()
	a.save()
	a.reindex()
	// The toasts stand above the foot, and over all else.
	scale := a.Shell.Settings.UIFontSize / theme.DefaultUIFontSize
	a.Notices.View(c, semantic, animate, theme.DefaultLayout.Status*scale)
	a.openingDrawn()
}
