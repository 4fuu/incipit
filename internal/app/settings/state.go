package settings

import (
	"context"
	"errors"
	"log"
	"maps"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
)

var (
	// ErrInvalidChange rejects a partially populated or unknown typed change.
	ErrInvalidChange = errors.New("settings: invalid change")
	// ErrInvalidAppearance rejects an out-of-range theme choice.
	ErrInvalidAppearance = errors.New("settings: invalid appearance change")
)

// State is every application setting. Encode and Decode keep it beside the
// notebook; the workspace keeps each page's selection separately.
type State struct {
	Presentation PresentationState
	Appearance   AppearanceSettings
	Keymap       *keymap.Keymap
	// Policy are the person's policy values, and Program the program they
	// compile to.
	Policy  policy.Values
	Program *policy.Program
	// Plugins is the host the Plugins page drives. It is nil when this
	// build has no host, and the page then says so and offers nothing.
	Plugins plugins.Service
	// Deliver applies a change through the host's own settings path, on
	// the UI thread: the page's work that reaches the network reports its
	// result back through it. Nil runs that work inline, as tests and
	// headless hosts do.
	Deliver func(Change)
	// pluginBrowse is the last registry fetch, pluginDiscovered the last
	// GitHub scan, pluginBrowsed whether one ran, and pluginNotice the last
	// failure the page reports.
	pluginBrowse     []plugins.Entry
	pluginDiscovered []plugins.Entry
	pluginBrowsed    bool
	pluginNotice     *PluginNotice
	// pluginRun numbers the plugin work in flight, so a result from work
	// since cancelled or replaced changes nothing.
	pluginRun uint64
	// pluginLoading is true while a fetch or an install runs off the UI
	// thread, and pluginCancel stops it.
	pluginLoading bool
	pluginCancel  context.CancelFunc
	// pluginDiscoverNotice is the last GitHub scan's failure, kept apart
	// from the page's other notices so the community tier can report it.
	pluginDiscoverNotice *PluginNotice
	// pluginApproval is the install or developer load waiting for the
	// person to approve the capabilities it asks.
	pluginApproval *PluginApproval
	// pluginMarket is true while the page shows the plugins available to
	// install, the level above a plugin's full page.
	pluginMarket bool
	// pluginSelected is the listing whose full page the page shows.
	pluginSelected string
	// pluginSubpage is the level open below the detail.
	pluginSubpage PluginSubpage
	// pluginRiskAccepted records that the person has approved turning the
	// plugin host on, so only the first enable asks.
	pluginRiskAccepted bool
	// pluginReadme is the selected plugin's README, pluginReadmeFailed
	// whether its fetch failed, and pluginReadmeKey the selection it
	// belongs to; pluginReadmeRun makes a fetch for a selection since
	// replaced stale.
	pluginReadme       string
	pluginReadmeFailed bool
	pluginReadmeKey    string
	pluginReadmeRun    uint64
	// pluginDecls caches the installed versions whose services keep running
	// while the window is hidden, so a panel does not rebuild them each
	// frame.
	pluginDecls *pluginDeclCache
}

// DefaultState matches Incipit's initial settings. A loaded plugin whose
// policy does not compile is left out, and the page says so, so a broken
// plugin never keeps the editor from opening.
func DefaultState() State {
	prog, pluginErr := tryCompile(nil)
	var notice *PluginNotice
	if pluginErr != nil {
		log.Printf("plugins do not compile, starting on built-ins alone: %v", pluginErr)
		notice = &PluginNotice{Kind: PluginNoticeSettings, Title: locales.PluginsLoadFailed(), Detail: pluginErr.Error()}
		prog = compileBuiltins(nil)
	}
	return State{
		Presentation: DefaultPresentation(),
		Appearance:   DefaultAppearance(),
		Keymap:       keymap.Default(keymap.Declared(prog.Catalog())),
		Program:      prog,
		pluginDecls:  newPluginDeclCache(),
		pluginNotice: notice,
	}
}

// keys is the state's keymap, or its program's defaults.
func (s State) keys() *keymap.Keymap {
	if s.Keymap != nil {
		return s.Keymap
	}
	return keymap.Default(keymap.Declared(s.Program.Catalog()))
}

// Outcome reports what a change did. A false Applied value always means
// every piece of state remained unchanged.
type Outcome struct {
	Applied       bool
	KeymapChanged bool
	PolicyChanged bool
}

// Apply validates and commits one change atomically.
func (s *State) Apply(change Change) (Outcome, error) {
	if s == nil {
		return Outcome{}, ErrInvalidChange
	}
	switch change.Kind {
	case ChangePresentation:
		candidate := s.Presentation
		if !candidate.Set(change.Presentation, change.Value) {
			return Outcome{}, ErrInvalidChange
		}
		s.Presentation = candidate
		return Outcome{Applied: true}, nil
	case ChangeAppearance:
		candidate := s.Appearance
		if !candidate.Apply(change.Appearance) {
			return Outcome{}, ErrInvalidAppearance
		}
		s.Appearance = candidate
		return Outcome{Applied: true}, nil
	case ChangeBinding, ChangeUnbind, ChangeResetBinding:
		return s.applyKeymap(change)
	case ChangePolicy:
		return s.applyPolicy(change)
	case ChangePluginsEnabled, ChangePluginEnabled, ChangePluginRemove,
		ChangePluginInstall, ChangePluginBrowse, ChangePluginLoad, ChangePluginCancel,
		ChangePluginFetched, ChangePluginInstalled, ChangePluginReadme,
		ChangePluginOpen, ChangePluginClose, ChangePluginMarketOpen, ChangePluginMarketClose,
		ChangePluginAccessOpen, ChangePluginAccessClose,
		ChangePluginOptionsOpen, ChangePluginOptionsClose:
		return s.applyPlugins(change)
	case ChangePluginRun:
		// The window owns the service runtimes; the settings state only
		// carries the request.
		return Outcome{Applied: true}, nil
	default:
		return Outcome{}, ErrInvalidChange
	}
}

func (s *State) applyKeymap(change Change) (Outcome, error) {
	if change.Command == "" {
		return Outcome{}, ErrInvalidChange
	}
	current := s.keys()
	var (
		next *keymap.Keymap
		err  error
	)
	switch change.Kind {
	case ChangeBinding:
		next, err = current.Remap(change.Command, change.Binding, change.Displaced)
	case ChangeUnbind:
		next, err = current.Unbind(change.Command)
	default:
		next, err = current.Reset(change.Command)
	}
	if err != nil {
		return Outcome{}, err
	}
	s.Keymap = next
	return Outcome{Applied: true, KeymapChanged: !current.Overrides().Equal(next.Overrides())}, nil
}

// Data builds the declarative snapshot of this state.
func (s State) Data() Data {
	keys := s.keys()
	data := Data{
		AppearanceValues: s.Appearance.Normalized(),
		Appearance:       appearanceToggles(s.Presentation),
	}
	commands := keys.Commands()
	data.Shortcuts = make([]Shortcut, 0, len(commands))
	for _, scope := range keymap.Scopes {
		for _, command := range commands {
			if command.Scope != scope {
				continue
			}
			shortcut := Shortcut{
				Command:    command.ID,
				Label:      command.Label(),
				Scope:      scope,
				Group:      scope.Title(),
				Policy:     command.Policy,
				Overridden: keys.Overridden(command.ID),
			}
			if chord, ok := keys.ChordFor(command.ID); ok {
				shortcut.Bindings = []keymap.Chord{chord}
			}
			data.Shortcuts = append(data.Shortcuts, shortcut)
		}
	}
	data.Policies = s.policies(data.Shortcuts)
	data.PolicyValues = maps.Clone(s.Policy)
	data.Plugins = s.pluginsData()
	return data
}

func appearanceToggles(presentation PresentationState) []ToggleSetting {
	return []ToggleSetting{
		{
			Mode:        PresentationMotion,
			Label:       locales.Animations(),
			Description: locales.AnimationsDescription(),
			Value:       presentation.Motion,
			Selector:    "appearance-motion",
		},
		{
			Mode:        PresentationTypewriter,
			Label:       locales.TypewriterMode(),
			Description: locales.TypewriterModeDescription(),
			Value:       presentation.Typewriter,
			Selector:    "appearance-typewriter",
		},
	}
}
