package settings

import (
	"errors"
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
	// pluginBrowse is the last registry fetch, pluginDiscovered the last
	// GitHub scan, pluginBrowsed whether one ran, and pluginNotice the last
	// failure the page reports.
	pluginBrowse     []plugins.Entry
	pluginDiscovered []plugins.Entry
	pluginBrowsed    bool
	pluginNotice     *PluginNotice
	// pluginDiscoverNotice is the last GitHub scan's failure, kept apart
	// from the page's other notices so the community tier can report it.
	pluginDiscoverNotice *PluginNotice
	// pluginApproval is the install or developer load waiting for the
	// person to approve the capabilities it asks.
	pluginApproval *PluginApproval
	// pluginSelected is the installed plugin whose panel the page shows.
	pluginSelected string
	// pluginAccess shows the selected plugin's access subpage.
	pluginAccess bool
	// pluginDecls caches the installed versions whose services keep running
	// while the window is hidden, so a panel does not rebuild them each
	// frame.
	pluginDecls *pluginDeclCache
}

// DefaultState matches Incipit's initial settings.
func DefaultState() State {
	prog := mustCompile(nil)
	return State{
		Presentation: DefaultPresentation(),
		Appearance:   DefaultAppearance(),
		Keymap:       keymap.Default(keymap.Declared(prog.Catalog())),
		Program:      prog,
		pluginDecls:  newPluginDeclCache(),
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
		ChangePluginOpen, ChangePluginClose, ChangePluginAccessOpen, ChangePluginAccessClose:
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
