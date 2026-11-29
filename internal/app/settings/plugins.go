package settings

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// PluginListing is one browse entry — from the curated registry or a
// GitHub scan — with the version this build can install: the newest
// compatible release, or the newest compatible withdrawn one when every
// compatible release was withdrawn.
type PluginListing struct {
	Entry     plugins.Entry
	Version   plugins.Version
	Installed bool
	// Update is true when Version is newer than the installed plugin's.
	Update bool
}

// PluginApprovalKind says what a pending plugin approval would add: a
// registry install or a developer folder load.
type PluginApprovalKind uint8

const (
	PluginApprovalInstall PluginApprovalKind = iota + 1
	PluginApprovalLoad
)

// PluginApproval is a plugin waiting for the person to approve the
// capabilities it asks: the network hosts it may reach and whether it may
// read the notebook. Entry and Release are the install a confirmation
// runs; Path is the folder a developer load confirms.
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

// PluginDetail is the selected plugin's panel: its manifest, what it was
// granted, and its own policy's options and showcase.
type PluginDetail struct {
	ID          string
	Name        string
	Version     string
	Author      string
	License     string
	Homepage    string
	Description string
	Enabled     bool
	Granted     plugins.Capabilities
	Options     []Option
	Services    []PluginService
	Showcase    *policy.Showcase
	// RunsWhileHidden is true when one of its services keeps running while
	// the window is hidden.
	RunsWhileHidden bool
}

// PluginService is one async service a plugin declares, as its panel
// offers it: a label to run it now, and whether it runs while hidden.
type PluginService struct {
	Handler         string
	Label           string
	RunsWhileHidden bool
}

// PluginsData is the Plugins page's declarative snapshot.
type PluginsData struct {
	// Available is false when the build has no plugin host.
	Available bool
	Enabled   bool
	Sources   int
	Installed []plugins.Installed
	// Browse is the curated registry's entries; Discovered is the
	// unreviewed set a GitHub scan found.
	Browse     []PluginListing
	Discovered []PluginListing
	// DiscoverNotice is the last GitHub scan's failure, or nil.
	DiscoverNotice *PluginNotice
	// Pending is the plugin the page asks the person to approve, or nil.
	Pending *PluginApproval
	// Detail is the installed plugin whose panel the page shows, or nil.
	Detail *PluginDetail
	// DetailAccess shows the selected plugin's access subpage.
	DetailAccess bool
	// Browsed is whether a fetch has run, so an empty list reads as "none
	// found" rather than "not looked for".
	Browsed bool
	// Notice is the last failure the page reports outside a GitHub scan,
	// or nil.
	Notice *PluginNotice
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

// ConfirmPlugin approves what the page asked and runs the staged install
// or developer load.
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
	}
	return Change{}
}

// CancelPlugin dismisses a pending approval without installing.
func CancelPlugin() Change {
	return Change{Kind: ChangePluginCancel}
}

// OpenPlugin shows one installed plugin's panel.
func OpenPlugin(id string) Change {
	return Change{Kind: ChangePluginOpen, PluginID: id}
}

// ClosePlugin returns the Plugins page to its list.
func ClosePlugin() Change {
	return Change{Kind: ChangePluginClose}
}

// OpenPluginAccess shows the selected plugin's access subpage.
func OpenPluginAccess() Change {
	return Change{Kind: ChangePluginAccessOpen}
}

// ClosePluginAccess returns from the access subpage to the plugin's panel.
func ClosePluginAccess() Change {
	return Change{Kind: ChangePluginAccessClose}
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
		if s.pluginSelected == change.PluginID {
			s.pluginSelected = ""
		}
		s.pluginNotice = nil
		return Outcome{Applied: true, PolicyChanged: true}, nil
	case ChangePluginInstall:
		install := change.PluginInstall
		if install == nil || install.Entry.ID == "" || install.Version.Version == "" {
			return Outcome{}, ErrInvalidChange
		}
		if change.PluginConfirmed {
			if !s.confirmsInstall(install) {
				return Outcome{}, nil
			}
			return s.installPlugin(install)
		}
		installed, updating := s.installedPlugin(install.Entry.ID)
		added, storage := addedCapabilities(install.Version.Capabilities, installed.Granted)
		if len(added) == 0 && !storage {
			return s.installPlugin(install)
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
		browseCtx, cancelBrowse := pluginContext()
		entries, browseErr := s.Plugins.Browse(browseCtx)
		cancelBrowse()
		s.pluginBrowsed = true
		if browseErr != nil {
			s.pluginBrowse = nil
			s.noticePlugin(PluginNoticeBrowse, locales.PluginsBrowseFailed(), browseErr)
		} else {
			s.pluginBrowse = entries
			s.pluginNotice = nil
		}
		discoverCtx, cancelDiscover := pluginContext()
		discovered, discoverErr := s.Plugins.Discover(discoverCtx)
		cancelDiscover()
		if discoverErr != nil {
			s.pluginDiscovered = nil
			s.noticeDiscover(discoverErr)
			return Outcome{Applied: true}, nil
		}
		s.pluginDiscovered = discovered
		s.pluginDiscoverNotice = nil
		return Outcome{Applied: true}, nil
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
		if s.pluginApproval == nil {
			return Outcome{}, nil
		}
		s.pluginApproval = nil
		return Outcome{Applied: true}, nil
	case ChangePluginOpen:
		if change.PluginID == "" {
			return Outcome{}, ErrInvalidChange
		}
		if _, ok := s.installedPlugin(change.PluginID); !ok {
			return Outcome{}, nil
		}
		if s.pluginSelected == change.PluginID {
			return Outcome{Applied: true}, nil
		}
		s.pluginSelected = change.PluginID
		s.pluginAccess = false
		return Outcome{Applied: true}, nil
	case ChangePluginClose:
		if s.pluginSelected == "" {
			return Outcome{}, nil
		}
		s.pluginSelected = ""
		s.pluginAccess = false
		return Outcome{Applied: true}, nil
	case ChangePluginAccessOpen:
		if s.pluginSelected == "" || s.pluginAccess {
			return Outcome{Applied: true}, nil
		}
		s.pluginAccess = true
		return Outcome{Applied: true}, nil
	case ChangePluginAccessClose:
		if !s.pluginAccess {
			return Outcome{}, nil
		}
		s.pluginAccess = false
		return Outcome{Applied: true}, nil
	}
	return Outcome{}, ErrInvalidChange
}

// installPlugin installs a release the person has approved, or one that
// asks nothing they were not granted.
func (s *State) installPlugin(install *PluginInstall) (Outcome, error) {
	ctx, cancel := pluginContext()
	defer cancel()
	if _, err := s.Plugins.Install(ctx, install.Entry, install.Version); err != nil {
		s.noticePlugin(PluginNoticeInstall, locales.PluginsInstallFailed(), err)
		return Outcome{Applied: true}, nil
	}
	s.pluginNotice = nil
	s.pluginApproval = nil
	return Outcome{Applied: true, PolicyChanged: true}, nil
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

// confirmsInstall reports whether install is the approval the page shows,
// so a stale confirmation changes nothing.
func (s State) confirmsInstall(install *PluginInstall) bool {
	approval := s.pluginApproval
	return approval != nil && approval.Kind == PluginApprovalInstall &&
		approval.ID == install.Entry.ID && approval.Release.Version == install.Version.Version
}

// confirmsLoad reports whether path is the approval the page shows.
func (s State) confirmsLoad(path string) bool {
	approval := s.pluginApproval
	return approval != nil && approval.Kind == PluginApprovalLoad && approval.Path == path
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
	versions := make(map[string]string, len(installed))
	for _, item := range installed {
		versions[item.Manifest.ID] = item.Manifest.Version
	}
	browse := pluginListings(s.pluginBrowse, plugins.SourceRegistry, versions)
	discovered := pluginListings(s.pluginDiscovered, plugins.SourceGitHub, versions)
	var pending *PluginApproval
	if s.pluginApproval != nil {
		approval := *s.pluginApproval
		approval.Network = append([]string(nil), approval.Network...)
		pending = &approval
	}
	var detail *PluginDetail
	if s.pluginSelected != "" {
		for _, item := range installed {
			if item.Manifest.ID != s.pluginSelected {
				continue
			}
			panel := s.pluginDetail(item)
			detail = &panel
			break
		}
	}
	return PluginsData{
		Available:      true,
		Enabled:        config.Enabled,
		Sources:        len(config.Sources),
		Installed:      installed,
		Browse:         browse,
		Discovered:     discovered,
		DiscoverNotice: s.pluginDiscoverNotice,
		Pending:        pending,
		Detail:         detail,
		DetailAccess:   s.pluginAccess && detail != nil,
		Browsed:        s.pluginBrowsed,
		Notice:         s.pluginNotice,
	}
}

// pluginDetail is the selected plugin's panel: its manifest and grant, and
// the options and showcase of its own policy when the catalog holds it.
func (s State) pluginDetail(item plugins.Installed) PluginDetail {
	manifest := item.Manifest
	detail := PluginDetail{
		ID:          manifest.ID,
		Name:        pluginName(manifest.Name, manifest.ID),
		Version:     manifest.Version,
		Author:      manifest.Author,
		License:     manifest.License,
		Homepage:    manifest.Homepage,
		Description: manifest.Description,
		Enabled:     item.Enabled,
		Granted: plugins.Capabilities{
			Network: append([]string(nil), item.Granted.Network...),
			Storage: item.Granted.Storage,
		},
		RunsWhileHidden: s.pluginRunsWhileHidden(item),
	}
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
	if s.Program == nil {
		return detail
	}
	id := "js." + manifest.ID
	for _, info := range s.Program.Catalog().Policies {
		if info.ID != id {
			continue
		}
		for _, o := range info.Options {
			if o.Key == policy.EnabledKey(info.ID) {
				continue
			}
			detail.Options = append(detail.Options, s.optionOf(info.ID, o))
		}
		detail.Showcase = info.Showcase
		break
	}
	return detail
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

// pluginListings pairs entries with the release this build can install,
// sorts them by name, and names the source of any entry that came without
// one, so the page can tell curated from discovered.
func pluginListings(entries []plugins.Entry, source string, versions map[string]string) []PluginListing {
	listings := make([]PluginListing, 0, len(entries))
	for _, entry := range entries {
		version, ok := latestCompatible(entry)
		if !ok {
			continue
		}
		if entry.Source == "" {
			entry.Source = source
		}
		current, installedNow := versions[entry.ID]
		listing := PluginListing{Entry: entry, Version: version, Installed: installedNow}
		listing.Update = installedNow && !version.Yanked &&
			version.Version != current && compareVersions(version.Version, current) > 0
		listings = append(listings, listing)
	}
	sort.SliceStable(listings, func(i, j int) bool {
		if listings[i].Entry.Name != listings[j].Entry.Name {
			return listings[i].Entry.Name < listings[j].Entry.Name
		}
		return listings[i].Entry.ID < listings[j].Entry.ID
	})
	return listings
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
