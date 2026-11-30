package settings

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/phrases"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo"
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
	PluginNoticeDiscover
	PluginNoticeLoad
)

// PluginListing is one plugin the page lists: a market entry, an installed
// plugin, or both, with the release this build can install. A listing whose
// Version is zero is installed only, as a developer folder load or a plugin
// whose publisher offers no compatible release.
type PluginListing struct {
	Entry   plugins.Entry
	Version plugins.Version
	// Installed is true when this publisher's plugin is installed, and
	// Enabled when the installed copy is turned on. Update is true when
	// Version is newer than the installed copy's.
	Installed        bool
	Enabled          bool
	Update           bool
	Verified         bool
	InstalledVersion string
}

// Key names the publisher's plugin, as the page selects it: two sources
// may publish the same id, and each is its own plugin.
func (l PluginListing) Key() string { return pluginListingKey(l.Entry.Origin, l.Entry.ID) }

// Name is the listing's name, its id where it has none.
func (l PluginListing) Name() string { return pluginName(l.Entry.Name, l.Entry.ID) }

// Matches reports whether the settings' words find the listing by its
// name, author or description, as they find a section.
func (l PluginListing) Matches(words string) bool {
	query := strings.ToLower(strings.TrimSpace(words))
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(l.Entry.Name+" "+l.Entry.Author+" "+l.Entry.Description), query)
}

// PluginSubpage is one level below a plugin's detail page: its access or
// its options.
type PluginSubpage uint8

const (
	PluginSubpageNone PluginSubpage = iota
	PluginSubpageAccess
	PluginSubpageOptions
)

// PluginApprovalKind says what a pending plugin approval would do: install
// a registry release, load a developer folder, or turn the plugin host on
// for the first time.
type PluginApprovalKind uint8

const (
	PluginApprovalInstall PluginApprovalKind = iota + 1
	PluginApprovalLoad
	PluginApprovalEnable
)

// PluginApproval is a plugin waiting for the person to approve the
// capabilities it asks: the network hosts it may reach and whether it may
// read the notebook. Entry and Release are the install a confirmation
// runs; Path is the folder a developer load confirms. An enable approval
// carries only its kind: it asks whether to run plugins at all.
type PluginApproval struct {
	Kind    PluginApprovalKind
	ID      string
	Name    string
	Version string
	Entry   plugins.Entry
	Release plugins.Version
	Path    string
	// Update is true when the approval updates an installed plugin.
	// Network and Storage then name only what the release adds to its
	// grant.
	Update  bool
	Network []string
	Storage bool
}

// PluginDetail is one listing's full page: what it is, the release this
// build can install, the README its repository carries, and, when it is
// installed, what it was granted and its own policy's options and
// showcase.
type PluginDetail struct {
	Entry            plugins.Entry
	Release          plugins.Version
	Installed        bool
	InstalledVersion string
	Update           bool
	Verified         bool
	Enabled          bool
	Granted          plugins.Capabilities
	Options          []Option
	Services         []PluginService
	Showcase         *policy.Showcase
	// RunsWhileHidden is true when one of its services keeps running while
	// the window is hidden.
	RunsWhileHidden bool
	// Homepage is the installed manifest's homepage, when it has one.
	Homepage string
	// README is the repository's README, and ReadmeFailed whether the
	// fetch failed rather than finding none.
	README       string
	ReadmeFailed bool
}

// PluginService is one async service a plugin declares, as its panel
// offers it: a label to run it now, and whether it runs while hidden.
type PluginService struct {
	Handler         string
	Label           string
	RunsWhileHidden bool
}

// PluginsData is the Plugins page's declarative snapshot: the management
// cards for installed plugins, the market's available plugins, and the
// market or detail page open over them.
type PluginsData struct {
	// Available is false when the build has no plugin host.
	Available bool
	Enabled   bool
	Sources   int
	Listings  []PluginListing
	// Browse is the market entries among Listings, for callers that read
	// the fetched entries apart from the plugins on disk.
	Browse    []PluginListing
	Installed int
	// DiscoverNotice is the last GitHub scan's failure, or nil.
	DiscoverNotice *PluginNotice
	// Pending is the plugin the page asks the person to approve, or nil.
	Pending *PluginApproval
	// Market is true while the page shows the plugins available to
	// install, above a plugin's full page.
	Market bool
	// Detail is the listing whose full page the page shows, or nil.
	Detail *PluginDetail
	// Subpage is the level open below the list or the detail.
	Subpage PluginSubpage
	// Browsed is whether a fetch has run, so an empty list reads as "none
	// found" rather than "not looked for".
	Browsed bool
	// Loading is true while a fetch or an install runs off the UI thread,
	// so the page can offer to stop it and the rest of the window stays
	// live.
	Loading bool
	// Notice is the last failure the page reports outside a GitHub scan,
	// or nil.
	Notice *PluginNotice
}

// SetPluginsEnabled turns the plugin host on or off directly, as a host
// starting from its own configuration does.
func SetPluginsEnabled(on bool) Change {
	return Change{Kind: ChangePluginsEnabled, Value: on}
}

// EnablePlugins asks to turn the plugin host on from the settings. The
// first enable waits for the person to accept the risk; only the
// confirmation turns it on.
func EnablePlugins() Change {
	return Change{Kind: ChangePluginsEnabled, Value: true, PluginRequested: true}
}

// SetPluginEnabled turns one installed plugin on or off.
func SetPluginEnabled(id string, on bool) Change {
	return Change{Kind: ChangePluginEnabled, PluginID: id, Value: on}
}

// RemovePlugin removes an installed plugin.
func RemovePlugin(id string) Change {
	return Change{Kind: ChangePluginRemove, PluginID: id}
}

// RunPluginService runs one of a plugin's services now.
func RunPluginService(id, service string) Change {
	return Change{Kind: ChangePluginRun, PluginID: id, PluginService: service}
}

// InstallPlugin installs one release of a registry entry. A release asking
// capabilities the installed plugin was not granted waits for approval
// first.
func InstallPlugin(entry plugins.Entry, version plugins.Version) Change {
	return Change{Kind: ChangePluginInstall, PluginInstall: &PluginInstall{Entry: entry, Version: version}}
}

// ConfirmPlugin approves what the page asked and runs the staged install,
// developer load or first enable.
func ConfirmPlugin(approval PluginApproval) Change {
	switch approval.Kind {
	case PluginApprovalInstall:
		return Change{
			Kind:            ChangePluginInstall,
			PluginInstall:   &PluginInstall{Entry: approval.Entry, Version: approval.Release},
			PluginConfirmed: true,
		}
	case PluginApprovalLoad:
		return Change{Kind: ChangePluginLoad, PluginPath: approval.Path, PluginConfirmed: true}
	case PluginApprovalEnable:
		return Change{Kind: ChangePluginsEnabled, Value: true, PluginRequested: true, PluginConfirmed: true}
	}
	return Change{}
}

// CancelPlugin dismisses a pending approval without installing.
func CancelPlugin() Change {
	return Change{Kind: ChangePluginCancel}
}

// OpenPlugin shows one listing's full page, named by PluginListing.Key.
func OpenPlugin(key string) Change {
	return Change{Kind: ChangePluginOpen, PluginID: key}
}

// ClosePlugin returns the Plugins page to its list.
func ClosePlugin() Change {
	return Change{Kind: ChangePluginClose}
}

// OpenPluginMarket shows the plugins available to install.
func OpenPluginMarket() Change {
	return Change{Kind: ChangePluginMarketOpen}
}

// ClosePluginMarket returns to the Plugins category's cards.
func ClosePluginMarket() Change {
	return Change{Kind: ChangePluginMarketClose}
}

// OpenPluginAccess shows the selected plugin's access subpage.
func OpenPluginAccess() Change {
	return Change{Kind: ChangePluginAccessOpen}
}

// ClosePluginAccess returns from the access subpage to the plugin's page.
func ClosePluginAccess() Change {
	return Change{Kind: ChangePluginAccessClose}
}

// OpenPluginOptions shows the selected plugin's options subpage.
func OpenPluginOptions() Change {
	return Change{Kind: ChangePluginOptionsOpen}
}

// ClosePluginOptions returns from the options subpage to the plugin's page.
func ClosePluginOptions() Change {
	return Change{Kind: ChangePluginOptionsClose}
}

// BrowsePlugins fetches every configured source.
func BrowsePlugins() Change {
	return Change{Kind: ChangePluginBrowse}
}

// LoadPluginDir installs or reloads a plugin from a local folder. A folder
// whose manifest asks capabilities waits for approval first.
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
			if !change.Value {
				s.closePluginPage()
			}
			s.pluginNotice = nil
			return Outcome{Applied: true}, nil
		}
		if change.Value {
			if change.PluginRequested && !change.PluginConfirmed && !s.pluginRiskAccepted {
				if s.pluginApproval != nil && s.pluginApproval.Kind == PluginApprovalEnable {
					return Outcome{Applied: true}, nil
				}
				s.pluginApproval = &PluginApproval{Kind: PluginApprovalEnable}
				s.pluginNotice = nil
				return Outcome{Applied: true}, nil
			}
			if change.PluginConfirmed && !s.confirmsEnable() {
				return Outcome{}, nil
			}
		}
		config.Enabled = change.Value
		if err := s.Plugins.SetConfig(config); err != nil {
			s.noticePlugin(PluginNoticeSettings, locales.PluginsSettingsFailed(), err)
			return Outcome{Applied: true}, nil
		}
		if !change.Value {
			s.closePluginPage()
		}
		if change.Value {
			s.pluginRiskAccepted = true
			if s.pluginApproval != nil && s.pluginApproval.Kind == PluginApprovalEnable {
				s.pluginApproval = nil
			}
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
		removed, hadInstalled := s.installedPlugin(change.PluginID)
		if err := s.Plugins.Remove(change.PluginID); err != nil {
			s.noticePlugin(PluginNoticeRemove, locales.PluginsRemoveFailed(), err)
			return Outcome{Applied: true}, nil
		}
		if hadInstalled && s.pluginSelected == pluginListingKey(removed.Origin, removed.Manifest.ID) {
			s.pluginSelected = ""
			s.pluginSubpage = PluginSubpageNone
			s.clearPluginReadme()
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginInstall:
		install := change.PluginInstall
		if install == nil || install.Entry.ID == "" || install.Version.Version == "" {
			return Outcome{}, ErrInvalidChange
		}
		if s.pluginLoading {
			// One piece of network work at a time: the page offers the
			// one running a way to stop it.
			return Outcome{}, nil
		}
		if change.PluginConfirmed {
			if !s.confirmsInstall(install) {
				return Outcome{}, nil
			}
			return s.startInstall(install), nil
		}
		installed, installedNow := s.installedPlugin(install.Entry.ID)
		// An update replaces the copy its own publisher shipped; the same
		// id from another source is an install, and its grant is compared
		// all the same, as the host keeps one grant per id.
		updating := installedNow && installed.Origin == install.Entry.Origin
		added, storage := addedCapabilities(install.Version.Capabilities, installed.Granted)
		if len(added) == 0 && !storage {
			return s.startInstall(install), nil
		}
		entry := install.Entry
		entry.Categories = append([]string(nil), entry.Categories...)
		entry.Versions = append([]plugins.Version(nil), entry.Versions...)
		s.pluginApproval = &PluginApproval{
			Kind:    PluginApprovalInstall,
			ID:      entry.ID,
			Name:    pluginName(entry.Name, entry.ID),
			Version: install.Version.Version,
			Entry:   entry,
			Release: install.Version,
			Update:  updating,
			Network: added,
			Storage: storage,
		}
		s.pluginNotice = nil
		return Outcome{Applied: true}, nil
	case ChangePluginBrowse:
		if s.pluginLoading {
			return Outcome{}, nil
		}
		s.pluginNotice, s.pluginDiscoverNotice = nil, nil
		ctx, run := s.beginPluginWork()
		if s.Deliver == nil {
			entries, browseErr, discovered, discoverErr := s.fetchPlugins(ctx)
			s.endPluginWork()
			return s.finishFetch(entries, browseErr, discovered, discoverErr), nil
		}
		go func() {
			entries, browseErr, discovered, discoverErr := s.fetchPlugins(ctx)
			s.Deliver(Change{
				Kind: ChangePluginFetched,
				PluginFetch: &PluginFetch{
					Run: run, Entries: entries, BrowseErr: browseErr,
					Discovered: discovered, DiscoverErr: discoverErr,
				},
			})
		}()
		return Outcome{Applied: true}, nil
	case ChangePluginFetched:
		fetch := change.PluginFetch
		if fetch == nil || fetch.Run != s.pluginRun || !s.pluginLoading {
			return Outcome{}, nil
		}
		s.endPluginWork()
		return s.finishFetch(fetch.Entries, fetch.BrowseErr, fetch.Discovered, fetch.DiscoverErr), nil
	case ChangePluginInstalled:
		result := change.PluginInstalled
		if result == nil || result.Run != s.pluginRun || !s.pluginLoading {
			return Outcome{}, nil
		}
		s.endPluginWork()
		return s.finishInstall(result.Err), nil
	case ChangePluginLoad:
		path := strings.TrimSpace(change.PluginPath)
		if path == "" {
			return Outcome{}, ErrInvalidChange
		}
		if change.PluginConfirmed {
			if !s.confirmsLoad(path) {
				return Outcome{}, nil
			}
			return s.loadPlugin(path)
		}
		manifest, err := s.Plugins.PreviewDir(path)
		if err != nil {
			s.noticePlugin(PluginNoticeLoad, locales.PluginsLoadFailed(), err)
			return Outcome{Applied: true}, nil
		}
		installed, _ := s.installedPlugin(manifest.ID)
		added, storage := addedCapabilities(manifest.Capabilities, installed.Granted)
		if len(added) == 0 && !storage {
			return s.loadPlugin(path)
		}
		s.pluginApproval = &PluginApproval{
			Kind:    PluginApprovalLoad,
			ID:      manifest.ID,
			Name:    pluginName(manifest.Name, manifest.ID),
			Version: manifest.Version,
			Path:    path,
			Network: append([]string(nil), manifest.Capabilities.Network...),
			Storage: manifest.Capabilities.Storage,
		}
		s.pluginNotice = nil
		return Outcome{Applied: true}, nil
	case ChangePluginCancel:
		if s.pluginLoading {
			s.cancelPluginWork()
			return Outcome{Applied: true}, nil
		}
		if s.pluginApproval == nil {
			return Outcome{}, nil
		}
		s.pluginApproval = nil
		return Outcome{Applied: true}, nil
	case ChangePluginOpen:
		if change.PluginID == "" {
			return Outcome{}, ErrInvalidChange
		}
		listing, ok := s.pluginListing(change.PluginID)
		if !ok {
			return Outcome{}, nil
		}
		if s.pluginSelected == change.PluginID {
			return Outcome{Applied: true}, nil
		}
		s.pluginSelected = change.PluginID
		s.pluginSubpage = PluginSubpageNone
		s.loadPluginReadme(listing)
		return Outcome{Applied: true}, nil
	case ChangePluginClose:
		if s.pluginSelected == "" {
			return Outcome{}, nil
		}
		s.pluginSelected = ""
		s.pluginSubpage = PluginSubpageNone
		s.clearPluginReadme()
		return Outcome{Applied: true}, nil
	case ChangePluginMarketOpen:
		if s.pluginMarket && s.pluginSelected == "" && s.pluginSubpage == PluginSubpageNone {
			return Outcome{Applied: true}, nil
		}
		s.closePluginPage()
		s.pluginMarket = true
		return Outcome{Applied: true}, nil
	case ChangePluginMarketClose:
		if !s.pluginMarket {
			return Outcome{}, nil
		}
		s.closePluginPage()
		return Outcome{Applied: true}, nil
	case ChangePluginAccessOpen:
		if s.pluginSelected == "" || s.pluginSubpage == PluginSubpageAccess {
			return Outcome{Applied: true}, nil
		}
		s.pluginSubpage = PluginSubpageAccess
		return Outcome{Applied: true}, nil
	case ChangePluginAccessClose:
		if s.pluginSubpage != PluginSubpageAccess {
			return Outcome{}, nil
		}
		s.pluginSubpage = PluginSubpageNone
		return Outcome{Applied: true}, nil
	case ChangePluginOptionsOpen:
		if s.pluginSelected == "" || s.pluginSubpage == PluginSubpageOptions {
			return Outcome{Applied: true}, nil
		}
		if detail := s.selectedPluginDetail(); detail == nil || len(detail.Options) == 0 {
			return Outcome{}, nil
		}
		s.pluginSubpage = PluginSubpageOptions
		return Outcome{Applied: true}, nil
	case ChangePluginOptionsClose:
		if s.pluginSubpage != PluginSubpageOptions {
			return Outcome{}, nil
		}
		s.pluginSubpage = PluginSubpageNone
		return Outcome{Applied: true}, nil
	case ChangePluginReadme:
		readme := change.PluginReadme
		if readme == nil || readme.Run != s.pluginReadmeRun || readme.Key != s.pluginReadmeKey {
			return Outcome{}, nil
		}
		s.pluginReadme = readme.Text
		s.pluginReadmeFailed = readme.Err != nil
		return Outcome{Applied: true}, nil
	}
	return Outcome{}, ErrInvalidChange
}

// beginPluginWork marks plugin work running and returns the context that
// stops it with the run it belongs to, so its result can tell whether it
// is still wanted.
func (s *State) beginPluginWork() (context.Context, uint64) {
	ctx, cancel := pluginContext()
	s.pluginRun++
	s.pluginLoading = true
	s.pluginCancel = cancel
	return ctx, s.pluginRun
}

// endPluginWork clears the work in flight once its result has landed.
func (s *State) endPluginWork() {
	if s.pluginCancel != nil {
		s.pluginCancel()
	}
	s.pluginLoading = false
	s.pluginCancel = nil
}

// cancelPluginWork stops the work in flight. Its result, arriving after,
// belongs to a run that is no longer current and changes nothing.
func (s *State) cancelPluginWork() {
	s.pluginRun++
	s.endPluginWork()
}

// fetchPlugins reads the registry and the GitHub scan, as one fetch. It
// runs off the UI thread and touches only the host.
func (s *State) fetchPlugins(ctx context.Context) (entries []plugins.Entry, browseErr error, discovered []plugins.Entry, discoverErr error) {
	entries, browseErr = s.Plugins.Browse(ctx)
	discovered, discoverErr = s.Plugins.Discover(ctx)
	return entries, browseErr, discovered, discoverErr
}

// finishFetch puts a fetch's result on the page, each source's failure
// beside the source it came from.
func (s *State) finishFetch(entries []plugins.Entry, browseErr error, discovered []plugins.Entry, discoverErr error) Outcome {
	s.pluginBrowsed = true
	if browseErr != nil {
		s.pluginBrowse = nil
		s.noticePlugin(PluginNoticeBrowse, locales.PluginsBrowseFailed(), browseErr)
	} else {
		s.pluginBrowse = entries
	}
	if discoverErr != nil {
		s.pluginDiscovered = nil
		s.noticeDiscover(discoverErr)
	} else {
		s.pluginDiscovered = discovered
		s.pluginDiscoverNotice = nil
	}
	return Outcome{Applied: true}
}

// startInstall installs a release the person has approved, or one that
// asks nothing they were not granted, off the UI thread where the host
// delivers results.
func (s *State) startInstall(install *PluginInstall) Outcome {
	ctx, run := s.beginPluginWork()
	if s.Deliver == nil {
		err := s.installNow(ctx, install)
		s.endPluginWork()
		return s.finishInstall(err)
	}
	go func() {
		err := s.installNow(ctx, install)
		s.Deliver(Change{
			Kind:            ChangePluginInstalled,
			PluginInstalled: &PluginInstallResult{Run: run, Install: *install, Err: err},
		})
	}()
	return Outcome{Applied: true}
}

func (s *State) installNow(ctx context.Context, install *PluginInstall) error {
	_, err := s.Plugins.Install(ctx, install.Entry, install.Version)
	return err
}

// finishInstall puts a finished install on the page: its failure as the
// page's notice, or the plugin installed and its approval spent.
func (s *State) finishInstall(err error) Outcome {
	if err != nil {
		s.noticePlugin(PluginNoticeInstall, locales.PluginsInstallFailed(), err)
		return Outcome{Applied: true}
	}
	s.pluginNotice = nil
	s.pluginApproval = nil
	return Outcome{Applied: true, PolicyChanged: true}
}

// loadPlugin installs a folder the person has approved, or one that asks
// nothing they were not granted.
func (s *State) loadPlugin(path string) (Outcome, error) {
	if _, err := s.Plugins.LoadDir(path); err != nil {
		s.noticePlugin(PluginNoticeLoad, locales.PluginsLoadFailed(), err)
		return Outcome{Applied: true}, nil
	}
	s.pluginNotice = nil
	s.pluginApproval = nil
	return Outcome{Applied: true, PolicyChanged: true}, nil
}

// confirmsInstall reports whether install is the approval the page shows.
// The confirmation is bound to what the page showed: the publisher source,
// the release, its package digest and the capabilities it asks, so an
// approval that changed under it, or a confirmation carried to another
// release, changes nothing.
func (s State) confirmsInstall(install *PluginInstall) bool {
	approval := s.pluginApproval
	if approval == nil || approval.Kind != PluginApprovalInstall {
		return false
	}
	return approval.ID == install.Entry.ID &&
		approval.Entry.Origin == install.Entry.Origin &&
		approval.Release.Version == install.Version.Version &&
		approval.Release.SHA256 == install.Version.SHA256 &&
		sameCapabilities(approval.Release.Capabilities, install.Version.Capabilities)
}

// sameCapabilities reports whether two releases ask the same capabilities,
// in whatever order they name the hosts.
func sameCapabilities(left, right plugins.Capabilities) bool {
	if left.Storage != right.Storage {
		return false
	}
	a := append([]string(nil), left.Network...)
	b := append([]string(nil), right.Network...)
	sort.Strings(a)
	sort.Strings(b)
	return slices.Equal(a, b)
}

// confirmsLoad reports whether path is the approval the page shows.
func (s State) confirmsLoad(path string) bool {
	approval := s.pluginApproval
	return approval != nil && approval.Kind == PluginApprovalLoad && approval.Path == path
}

// confirmsEnable reports whether the page asks the person to turn plugins
// on, so a confirmation carried from another approval enables nothing.
func (s State) confirmsEnable() bool {
	return s.pluginApproval != nil && s.pluginApproval.Kind == PluginApprovalEnable
}

// installedPlugin is the installed plugin with id, when there is one.
func (s State) installedPlugin(id string) (plugins.Installed, bool) {
	if s.Plugins == nil {
		return plugins.Installed{}, false
	}
	for _, item := range s.Plugins.List() {
		if item.Manifest.ID == id {
			return item, true
		}
	}
	return plugins.Installed{}, false
}

// addedCapabilities names what asked adds to granted: the hosts it reaches
// beyond the grant, and whether it newly asks for storage.
func addedCapabilities(asked, granted plugins.Capabilities) ([]string, bool) {
	var added []string
	for _, host := range asked.Network {
		if !hostWithin(host, granted.Network) {
			added = append(added, host)
		}
	}
	return added, asked.Storage && !granted.Storage
}

// hostWithin reports whether a granted pattern covers host, including a
// narrower wildcard ask under a wider "+." grant.
func hostWithin(host string, granted []string) bool {
	if jsplugin.HostCovered(host, granted) {
		return true
	}
	suffix, wildcard := strings.CutPrefix(host, "*.")
	if !wildcard {
		suffix, wildcard = strings.CutPrefix(host, "+.")
	}
	if !wildcard {
		return false
	}
	for _, pattern := range granted {
		plus, ok := strings.CutPrefix(pattern, "+.")
		if ok && domainWithin(suffix, plus) {
			return true
		}
	}
	return false
}

func domainWithin(host, suffix string) bool {
	return host == suffix || strings.HasSuffix(host, "."+suffix)
}

func pluginName(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

func (s *State) noticePlugin(kind PluginNoticeKind, title string, err error) {
	notice := &PluginNotice{Kind: kind, Title: title}
	if err != nil {
		notice.Detail = err.Error()
	}
	s.pluginNotice = notice
}

func (s *State) noticeDiscover(err error) {
	notice := &PluginNotice{Kind: PluginNoticeDiscover, Title: locales.PluginsDiscoverFailed()}
	if err != nil {
		notice.Detail = err.Error()
	}
	s.pluginDiscoverNotice = notice
}

func pluginContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), pluginTimeout)
}

// pluginsData builds the page's snapshot from the host: its configuration,
// the plugins on disk, and the last registry fetch, as one list.
func (s State) pluginsData() PluginsData {
	if s.Plugins == nil {
		return PluginsData{}
	}
	config := s.Plugins.Config()
	installed := append([]plugins.Installed(nil), s.Plugins.List()...)
	listings := s.pluginListings(installed)
	var pending *PluginApproval
	if s.pluginApproval != nil {
		approval := *s.pluginApproval
		approval.Network = append([]string(nil), approval.Network...)
		pending = &approval
	}
	var detail *PluginDetail
	if s.pluginSelected != "" {
		detail = s.pluginDetailOf(listings, installed)
	}
	browse := make([]PluginListing, 0, len(listings))
	for _, listing := range listings {
		if listing.Version.Version != "" {
			browse = append(browse, listing)
		}
	}
	return PluginsData{
		Available:      true,
		Enabled:        config.Enabled,
		Sources:        len(config.Sources),
		Listings:       listings,
		Browse:         browse,
		Installed:      len(installed),
		DiscoverNotice: s.pluginDiscoverNotice,
		Pending:        pending,
		Market:         s.pluginMarket,
		Detail:         detail,
		Subpage:        s.pluginSubpage,
		Browsed:        s.pluginBrowsed,
		Loading:        s.pluginLoading,
		Notice:         s.pluginNotice,
	}
}

// pluginListings merges the registry's and the GitHub scan's entries with
// the plugins on disk, each publisher's plugin once, the installed first
// and each group by name. An installed plugin whose publisher offers no
// compatible release is still listed, as itself.
func (s State) pluginListings(installed []plugins.Installed) []PluginListing {
	installedByKey := make(map[string]plugins.Installed, len(installed))
	for _, item := range installed {
		installedByKey[pluginListingKey(item.Origin, item.Manifest.ID)] = item
	}
	seen := make(map[string]bool, len(s.pluginBrowse)+len(s.pluginDiscovered)+len(installed))
	listings := make([]PluginListing, 0, len(s.pluginBrowse)+len(s.pluginDiscovered)+len(installed))
	add := func(entry plugins.Entry, source string) {
		version, ok := latestCompatible(entry)
		if !ok {
			return
		}
		key := pluginListingKey(entry.Origin, entry.ID)
		if seen[key] {
			return
		}
		seen[key] = true
		if entry.Source == "" {
			entry.Source = source
		}
		current, installedNow := installedByKey[key]
		listing := PluginListing{Entry: entry, Version: version, Installed: installedNow}
		if installedNow {
			listing.Enabled = current.Enabled
			listing.Verified = current.Verified
			listing.InstalledVersion = current.Manifest.Version
			listing.Update = !version.Yanked && current.Origin == entry.Origin &&
				compareVersions(version.Version, current.Manifest.Version) > 0
		}
		listings = append(listings, listing)
	}
	for _, entry := range s.pluginBrowse {
		add(entry, plugins.SourceRegistry)
	}
	for _, entry := range s.pluginDiscovered {
		add(entry, plugins.SourceGitHub)
	}
	for _, item := range installed {
		key := pluginListingKey(item.Origin, item.Manifest.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		listings = append(listings, installedListing(item))
	}
	sortPluginListings(listings)
	return listings
}

// installedListing is an installed plugin whose publisher's entry the page
// does not hold: its manifest is all it has.
func installedListing(item plugins.Installed) PluginListing {
	manifest := item.Manifest
	return PluginListing{
		Entry: plugins.Entry{
			ID: manifest.ID, Name: manifest.Name, Description: manifest.Description,
			Author: manifest.Author, License: manifest.License,
			AuthorURL: manifest.AuthorURL, FundingURL: manifest.FundingURL,
			Origin: item.Origin,
		},
		Installed:        true,
		Enabled:          item.Enabled,
		Verified:         item.Verified,
		InstalledVersion: manifest.Version,
	}
}

// pluginListing is the listing named key, when the page holds it.
func (s State) pluginListing(key string) (PluginListing, bool) {
	if s.Plugins == nil {
		return PluginListing{}, false
	}
	installed := append([]plugins.Installed(nil), s.Plugins.List()...)
	for _, listing := range s.pluginListings(installed) {
		if listing.Key() == key {
			return listing, true
		}
	}
	return PluginListing{}, false
}

// selectedPluginDetail is the open listing's detail, for a change that
// needs to know what it offers.
func (s State) selectedPluginDetail() *PluginDetail {
	if s.Plugins == nil || s.pluginSelected == "" {
		return nil
	}
	installed := append([]plugins.Installed(nil), s.Plugins.List()...)
	return s.pluginDetailOf(s.pluginListings(installed), installed)
}

// pluginDetailOf is one listing's full page: its entry and release, its
// README, and, installed, its grant and its own policy's options.
func (s State) pluginDetailOf(listings []PluginListing, installed []plugins.Installed) *PluginDetail {
	for _, listing := range listings {
		if listing.Key() != s.pluginSelected {
			continue
		}
		detail := PluginDetail{
			Entry:            listing.Entry,
			Release:          listing.Version,
			Installed:        listing.Installed,
			InstalledVersion: listing.InstalledVersion,
			Update:           listing.Update,
		}
		if s.pluginReadmeKey == listing.Key() {
			detail.README = s.pluginReadme
			detail.ReadmeFailed = s.pluginReadmeFailed
		}
		if listing.Installed {
			for _, item := range installed {
				if pluginListingKey(item.Origin, item.Manifest.ID) != listing.Key() {
					continue
				}
				manifest := item.Manifest
				detail.Verified = item.Verified
				detail.Enabled = item.Enabled
				detail.Homepage = manifest.Homepage
				detail.Granted = plugins.Capabilities{
					Network: append([]string(nil), item.Granted.Network...),
					Storage: item.Granted.Storage,
				}
				detail.RunsWhileHidden = s.pluginRunsWhileHidden(item)
				for _, decl := range pluginServiceList(item) {
					label := phrases.Text(decl.Label)
					if label == decl.Label {
						label = strings.TrimPrefix(decl.Label, "js."+item.Manifest.ID+".")
					}
					detail.Services = append(detail.Services, PluginService{
						Handler:         decl.Handler,
						Label:           label,
						RunsWhileHidden: decl.WhileHidden,
					})
				}
				if detail.Entry.License == "" {
					detail.Entry.License = manifest.License
				}
				if detail.Entry.Description == "" {
					detail.Entry.Description = manifest.Description
				}
				if detail.Entry.Author == "" {
					detail.Entry.Author = manifest.Author
				}
				if detail.Entry.AuthorURL == "" {
					detail.Entry.AuthorURL = manifest.AuthorURL
				}
				if detail.Entry.FundingURL == "" {
					detail.Entry.FundingURL = manifest.FundingURL
				}
				s.pluginOptions(&detail, manifest.ID)
				break
			}
		}
		return &detail
	}
	return nil
}

// pluginOptions adds the options and showcase of the plugin's own policy
// when the catalog holds it.
func (s State) pluginOptions(detail *PluginDetail, id string) {
	if s.Program == nil {
		return
	}
	policyID := "js." + id
	for _, info := range s.Program.Catalog().Policies {
		if info.ID != policyID {
			continue
		}
		for _, o := range info.Options {
			if o.Key == policy.EnabledKey(info.ID) {
				continue
			}
			detail.Options = append(detail.Options, s.optionOf(info.ID, o))
		}
		detail.Showcase = info.Showcase
		return
	}
}

// readmeTimeout bounds a README fetch, which is network work a detail page
// waits for in the background.
const readmeTimeout = 30 * time.Second

// loadPluginReadme clears the last README and fetches this listing's, off
// the UI thread where the host delivers results and inline where it does
// not.
func (s *State) loadPluginReadme(listing PluginListing) {
	s.clearPluginReadme()
	s.pluginReadmeKey = listing.Key()
	if s.Plugins == nil || listing.Entry.Repo == "" {
		return
	}
	s.pluginReadmeRun++
	run, key, repo := s.pluginReadmeRun, s.pluginReadmeKey, listing.Entry.Repo
	if s.Deliver == nil {
		text, err := s.fetchPluginReadme(repo)
		s.pluginReadme = text
		s.pluginReadmeFailed = err != nil
		return
	}
	go func() {
		text, err := s.fetchPluginReadme(repo)
		s.Deliver(Change{
			Kind:         ChangePluginReadme,
			PluginReadme: &PluginReadme{Run: run, Key: key, Text: text, Err: err},
		})
	}()
}

func (s State) fetchPluginReadme(repo string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readmeTimeout)
	defer cancel()
	return s.Plugins.FetchREADME(ctx, repo)
}

// clearPluginReadme drops the open plugin's README and makes any fetch
// still in flight for it stale.
func (s *State) clearPluginReadme() {
	s.pluginReadmeRun++
	s.pluginReadmeKey = ""
	s.pluginReadme = ""
	s.pluginReadmeFailed = false
}

// closePluginPage returns to the Plugins category's management cards.
func (s *State) closePluginPage() {
	s.pluginMarket = false
	s.pluginSelected = ""
	s.pluginSubpage = PluginSubpageNone
	s.clearPluginReadme()
}

// pluginDeclCache remembers which installed versions declare a service
// that keeps running while the window is hidden.
type pluginDeclCache struct {
	mu     sync.Mutex
	hidden map[string]bool
}

func newPluginDeclCache() *pluginDeclCache {
	return &pluginDeclCache{hidden: map[string]bool{}}
}

func (s State) pluginRunsWhileHidden(item plugins.Installed) bool {
	key := item.Manifest.ID + "\x00" + item.Manifest.Version
	if cache := s.pluginDecls; cache != nil {
		cache.mu.Lock()
		hidden, ok := cache.hidden[key]
		cache.mu.Unlock()
		if ok {
			return hidden
		}
	}
	hidden := false
	if source, err := pluginSource(item); err == nil {
		if decls, err := serviceDecls(jsplugin.Plugin{
			ID: item.Manifest.ID, Name: item.Manifest.Name, Source: source,
		}); err == nil {
			for _, decl := range decls {
				if decl.WhileHidden {
					hidden = true
					break
				}
			}
		}
	}
	if cache := s.pluginDecls; cache != nil {
		cache.mu.Lock()
		cache.hidden[key] = hidden
		cache.mu.Unlock()
	}
	return hidden
}

// pluginServiceList reads the services an installed plugin declares.
func pluginServiceList(item plugins.Installed) []jsplugin.ServiceDecl {
	source, err := pluginSource(item)
	if err != nil {
		return nil
	}
	decls, err := serviceDecls(jsplugin.Plugin{
		ID: item.Manifest.ID, Name: item.Manifest.Name, Source: source,
	})
	if err != nil {
		return nil
	}
	return decls
}

func pluginSource(item plugins.Installed) (string, error) {
	if item.Dir == "" || item.Manifest.Entry == "" {
		return "", fmt.Errorf("plugin %s: no entry", item.Manifest.ID)
	}
	path := filepath.Join(item.Dir, filepath.FromSlash(item.Manifest.Entry))
	rel, err := filepath.Rel(item.Dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("plugin %s: entry escapes its folder", item.Manifest.ID)
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(source), nil
}

func serviceDecls(plugin jsplugin.Plugin) (decls []jsplugin.ServiceDecl, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("plugin %s: %v", plugin.ID, recovered)
		}
	}()
	return jsplugin.ServiceDecls(plugin)
}

// pluginListingKey names one publisher's plugin: a registry or repository
// and the id it publishes there. The same id from another source is another
// plugin, so listings and selections are keyed by both.
func pluginListingKey(origin, id string) string {
	return origin + "\x00" + id
}

// sortPluginListings orders listings in place: the plugins on disk first,
// then the market, each by name, with the publisher breaking a shared
// name so the order is steady.
func sortPluginListings(listings []PluginListing) {
	sort.SliceStable(listings, func(i, j int) bool {
		left, right := listings[i], listings[j]
		if left.Installed != right.Installed {
			return left.Installed
		}
		if order := strings.Compare(strings.ToLower(left.Name()), strings.ToLower(right.Name())); order != 0 {
			return order < 0
		}
		if left.Entry.ID != right.Entry.ID {
			return left.Entry.ID < right.Entry.ID
		}
		return left.Entry.Origin < right.Entry.Origin
	})
}

// currentAppVersion is the version releases' MinApp is measured against.
// It is a variable so tests can fix the version they run as.
var currentAppVersion = func() string { return mygo.App.Version() }

// minAppSatisfied reports whether this build is new enough for a release
// that asks min. A development build without a version runs the newest
// code, so it satisfies every minimum.
func minAppSatisfied(min string) bool {
	if min == "" {
		return true
	}
	current := currentAppVersion()
	if current == "" || current == "dev" {
		return true
	}
	return compareVersions(current, min) >= 0
}

// latestCompatible is the newest release this build can run: its API is
// the bridge's and its MinApp is satisfied. A withdrawn release is
// returned only when no other compatible release exists, so the page can
// show it as withdrawn.
func latestCompatible(entry plugins.Entry) (plugins.Version, bool) {
	var best, withdrawn plugins.Version
	var haveBest, haveWithdrawn bool
	for _, version := range entry.Versions {
		if version.API != jsplugin.API || !minAppSatisfied(version.MinApp) {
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
