package settings

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/locales"
)

// The Plugins page is the host's window: the master switch on its
// configuration, the plugins installed, the registry's entries, and the
// folders a developer loads from. A failure is kept as the page's notice,
// which the page draws where the change was asked for, rather than
// returned, so the page still redraws with what happened.

// ErrPluginsUnavailable rejects a plugin change where this build has no
// plugin host.
var ErrPluginsUnavailable = errors.New("settings: plugins are unavailable")

// pluginTimeout bounds a registry fetch, a download or a build.
const pluginTimeout = 2 * time.Minute

// PluginNotice is a failure the Plugins page reports. Kind names the
// action that failed, so the page draws it under that action's rows.
type PluginNotice struct {
	Kind   PluginNoticeKind
	Title  string
	Detail string
}

// PluginNoticeKind is the plugin action a notice came from.
type PluginNoticeKind uint8

const (
	PluginNoticeSettings PluginNoticeKind = iota + 1
	PluginNoticeInstall
	PluginNoticeRemove
	PluginNoticeEnable
	PluginNoticeBrowse
	PluginNoticeLoad
)

// PluginListing is one registry entry with the version this build can
// install: the newest compatible release, or the newest compatible
// withdrawn one when every compatible release was withdrawn.
type PluginListing struct {
	Entry     plugins.Entry
	Version   plugins.Version
	Installed bool
}

// PluginsData is the Plugins page's declarative snapshot.
type PluginsData struct {
	// Available is false when the build has no plugin host.
	Available bool
	Enabled   bool
	Sources   int
	Installed []plugins.Installed
	Browse    []PluginListing
	// Browsed is whether a fetch has run, so an empty list reads as "none
	// found" rather than "not looked for".
	Browsed bool
	Notice  *PluginNotice
}

// SetPluginsEnabled turns the plugin host on or off.
func SetPluginsEnabled(on bool) Change {
	return Change{Kind: ChangePluginsEnabled, Value: on}
}

// SetPluginEnabled turns one installed plugin on or off.
func SetPluginEnabled(id string, on bool) Change {
	return Change{Kind: ChangePluginEnabled, PluginID: id, Value: on}
}

// RemovePlugin removes an installed plugin.
func RemovePlugin(id string) Change {
	return Change{Kind: ChangePluginRemove, PluginID: id}
}

// InstallPlugin installs one release of a registry entry.
func InstallPlugin(entry plugins.Entry, version plugins.Version) Change {
	return Change{Kind: ChangePluginInstall, PluginInstall: &PluginInstall{Entry: entry, Version: version}}
}

// BrowsePlugins fetches every configured source.
func BrowsePlugins() Change {
	return Change{Kind: ChangePluginBrowse}
}

// LoadPluginDir installs or reloads a plugin from a local folder.
func LoadPluginDir(path string) Change {
	return Change{Kind: ChangePluginLoad, PluginPath: path}
}

func (s *State) applyPlugins(change Change) (Outcome, error) {
	if s.Plugins == nil {
		return Outcome{}, ErrPluginsUnavailable
	}
	switch change.Kind {
	case ChangePluginsEnabled:
		config := s.Plugins.Config()
		if config.Enabled == change.Value {
			s.pluginNotice = nil
			return Outcome{Applied: true}, nil
		}
		config.Enabled = change.Value
		if err := s.Plugins.SetConfig(config); err != nil {
			s.noticePlugin(PluginNoticeSettings, locales.PluginsSettingsFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginEnabled:
		if change.PluginID == "" {
			return Outcome{}, ErrInvalidChange
		}
		if err := s.Plugins.SetEnabled(change.PluginID, change.Value); err != nil {
			s.noticePlugin(PluginNoticeEnable, locales.PluginsEnableFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginRemove:
		if change.PluginID == "" {
			return Outcome{}, ErrInvalidChange
		}
		if err := s.Plugins.Remove(change.PluginID); err != nil {
			s.noticePlugin(PluginNoticeRemove, locales.PluginsRemoveFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginInstall:
		install := change.PluginInstall
		if install == nil || install.Entry.ID == "" || install.Version.Version == "" {
			return Outcome{}, ErrInvalidChange
		}
		ctx, cancel := pluginContext()
		defer cancel()
		if _, err := s.Plugins.Install(ctx, install.Entry, install.Version); err != nil {
			s.noticePlugin(PluginNoticeInstall, locales.PluginsInstallFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginBrowse:
		ctx, cancel := pluginContext()
		defer cancel()
		entries, err := s.Plugins.Browse(ctx)
		s.pluginBrowsed = true
		if err != nil {
			s.pluginBrowse = nil
			s.noticePlugin(PluginNoticeBrowse, locales.PluginsBrowseFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginBrowse = entries
		s.pluginNotice = nil
		return Outcome{Applied: true}, nil
	case ChangePluginLoad:
		path := strings.TrimSpace(change.PluginPath)
		if path == "" {
			return Outcome{}, ErrInvalidChange
		}
		if _, err := s.Plugins.LoadDir(path); err != nil {
			s.noticePlugin(PluginNoticeLoad, locales.PluginsLoadFailed(), err)
			return Outcome{Applied: true}, nil
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	}
	return Outcome{}, ErrInvalidChange
}

func (s *State) noticePlugin(kind PluginNoticeKind, title string, err error) {
	notice := &PluginNotice{Kind: kind, Title: title}
	if err != nil {
		notice.Detail = err.Error()
	}
	s.pluginNotice = notice
}

func pluginContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), pluginTimeout)
}

// pluginsData builds the page's snapshot from the host: its configuration,
// the plugins on disk, and the last registry fetch.
func (s State) pluginsData() PluginsData {
	if s.Plugins == nil {
		return PluginsData{}
	}
	config := s.Plugins.Config()
	installed := append([]plugins.Installed(nil), s.Plugins.List()...)
	sort.SliceStable(installed, func(i, j int) bool {
		left, right := installed[i].Manifest, installed[j].Manifest
		if left.Name != right.Name {
			return left.Name < right.Name
		}
		return left.ID < right.ID
	})
	ids := make(map[string]bool, len(installed))
	for _, item := range installed {
		ids[item.Manifest.ID] = true
	}
	browse := make([]PluginListing, 0, len(s.pluginBrowse))
	for _, entry := range s.pluginBrowse {
		version, ok := latestCompatible(entry)
		if !ok {
			continue
		}
		browse = append(browse, PluginListing{Entry: entry, Version: version, Installed: ids[entry.ID]})
	}
	sort.SliceStable(browse, func(i, j int) bool {
		if browse[i].Entry.Name != browse[j].Entry.Name {
			return browse[i].Entry.Name < browse[j].Entry.Name
		}
		return browse[i].Entry.ID < browse[j].Entry.ID
	})
	return PluginsData{
		Available: true,
		Enabled:   config.Enabled,
		Sources:   len(config.Sources),
		Installed: installed,
		Browse:    browse,
		Browsed:   s.pluginBrowsed,
		Notice:    s.pluginNotice,
	}
}

// latestCompatible is the newest release this build can run: its API is
// the bridge's. A withdrawn release is returned only when no other
// compatible release exists, so the page can show it as withdrawn.
func latestCompatible(entry plugins.Entry) (plugins.Version, bool) {
	var best, withdrawn plugins.Version
	var haveBest, haveWithdrawn bool
	for _, version := range entry.Versions {
		if version.API != jsplugin.API {
			continue
		}
		if version.Yanked {
			if !haveWithdrawn || compareVersions(version.Version, withdrawn.Version) > 0 {
				withdrawn, haveWithdrawn = version, true
			}
			continue
		}
		if !haveBest || compareVersions(version.Version, best.Version) > 0 {
			best, haveBest = version, true
		}
	}
	if haveBest {
		return best, true
	}
	return withdrawn, haveWithdrawn
}

// compareVersions orders dotted versions, a release after its
// pre-releases, and non-numeric parts as text.
func compareVersions(left, right string) int {
	leftCore, leftPre, _ := strings.Cut(left, "-")
	rightCore, rightPre, _ := strings.Cut(right, "-")
	if order := compareDotted(leftCore, rightCore); order != 0 {
		return order
	}
	switch {
	case leftPre == "" && rightPre == "":
		return 0
	case leftPre == "":
		return 1
	case rightPre == "":
		return -1
	default:
		return strings.Compare(leftPre, rightPre)
	}
}

func compareDotted(left, right string) int {
	leftParts, rightParts := strings.Split(left, "."), strings.Split(right, ".")
	for i := 0; i < max(len(leftParts), len(rightParts)); i++ {
		var leftPart, rightPart string
		if i < len(leftParts) {
			leftPart = leftParts[i]
		}
		if i < len(rightParts) {
			rightPart = rightParts[i]
		}
		leftNumber, leftErr := strconv.Atoi(leftPart)
		rightNumber, rightErr := strconv.Atoi(rightPart)
		if leftErr == nil && rightErr == nil {
			if leftNumber != rightNumber {
				if leftNumber < rightNumber {
					return -1
				}
				return 1
			}
			continue
		}
		if order := strings.Compare(leftPart, rightPart); order != 0 {
			return order
		}
	}
	return 0
}
