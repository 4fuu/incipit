package settings

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
)

// fakePluginHost is a plugins.Service held in memory, recording what the
// page asked of it.
type fakePluginHost struct {
	config      plugins.Config
	installed   []plugins.Installed
	entries     []plugins.Entry
	discovered  []plugins.Entry
	preview     plugins.Manifest
	previewErr  error
	browseErr   error
	discoverErr error
	installErr  error
	removeErr   error
	enableErr   error
	loadErr     error
	configErr   error
	installs    []plugins.Entry
	calls       []string
	// browseGate and installGate hold a network call open, so a test can
	// see the page while the work is still in flight.
	browseGate     chan struct{}
	browseStarted  chan struct{}
	installGate    chan struct{}
	installStarted chan struct{}
}

func (f *fakePluginHost) Config() plugins.Config { return f.config }

func (f *fakePluginHost) SetConfig(config plugins.Config) error {
	f.calls = append(f.calls, "config")
	if f.configErr != nil {
		return f.configErr
	}
	f.config = config
	return nil
}

func (f *fakePluginHost) List() []plugins.Installed {
	return append([]plugins.Installed(nil), f.installed...)
}

func (f *fakePluginHost) PreviewDir(path string) (plugins.Manifest, error) {
	f.calls = append(f.calls, "preview:"+path)
	if f.previewErr != nil {
		return plugins.Manifest{}, f.previewErr
	}
	if f.preview.ID == "" {
		return plugins.Manifest{ID: "loaded", Name: "Loaded", Version: "1.0.0", API: jsplugin.API, Locales: []string{"en"}}, nil
	}
	return f.preview, nil
}

func (f *fakePluginHost) LoadDir(path string) (plugins.Installed, error) {
	f.calls = append(f.calls, "load:"+path)
	if f.loadErr != nil {
		return plugins.Installed{}, f.loadErr
	}
	manifest := f.preview
	if manifest.ID == "" {
		manifest = plugins.Manifest{ID: "loaded", Name: "Loaded", Version: "1.0.0", API: jsplugin.API}
	}
	installed := plugins.Installed{
		Manifest: manifest,
		Enabled:  true,
		Dir:      path,
		Granted:  manifest.Capabilities,
	}
	f.installed = f.put(installed)
	return installed, nil
}

func (f *fakePluginHost) Install(ctx context.Context, entry plugins.Entry, version plugins.Version) (plugins.Installed, error) {
	f.calls = append(f.calls, "install:"+entry.ID+"@"+version.Version)
	if f.installStarted != nil {
		f.installStarted <- struct{}{}
	}
	if f.installGate != nil {
		select {
		case <-f.installGate:
		case <-ctx.Done():
			return plugins.Installed{}, ctx.Err()
		}
	}
	f.installs = append(f.installs, entry)
	if f.installErr != nil {
		return plugins.Installed{}, f.installErr
	}
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: entry.ID, Name: entry.Name, Version: version.Version, Author: entry.Author},
		Enabled:  true,
		Verified: true,
		Granted:  version.Capabilities,
		Origin:   entry.Origin,
	}
	f.installed = f.put(installed)
	return installed, nil
}

// put adds installed, replacing the one with its id as the host does.
func (f *fakePluginHost) put(installed plugins.Installed) []plugins.Installed {
	for i := range f.installed {
		if f.installed[i].Manifest.ID == installed.Manifest.ID {
			f.installed[i] = installed
			return f.installed
		}
	}
	return append(f.installed, installed)
}

func (f *fakePluginHost) Remove(id string) error {
	f.calls = append(f.calls, "remove:"+id)
	if f.removeErr != nil {
		return f.removeErr
	}
	f.installed = slices.DeleteFunc(f.installed, func(item plugins.Installed) bool {
		return item.Manifest.ID == id
	})
	return nil
}

func (f *fakePluginHost) SetEnabled(id string, on bool) error {
	f.calls = append(f.calls, "enabled:"+id)
	if f.enableErr != nil {
		return f.enableErr
	}
	for i := range f.installed {
		if f.installed[i].Manifest.ID == id {
			f.installed[i].Enabled = on
		}
	}
	return nil
}

func (f *fakePluginHost) Browse(ctx context.Context) ([]plugins.Entry, error) {
	f.calls = append(f.calls, "browse")
	if f.browseStarted != nil {
		f.browseStarted <- struct{}{}
	}
	if f.browseGate != nil {
		select {
		case <-f.browseGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.browseErr != nil {
		return nil, f.browseErr
	}
	return f.entries, nil
}

func (f *fakePluginHost) FetchREADME(context.Context, string) (string, error) { return "", nil }

func (f *fakePluginHost) Discover(context.Context) ([]plugins.Entry, error) {
	f.calls = append(f.calls, "discover")
	if f.discoverErr != nil {
		return nil, f.discoverErr
	}
	return f.discovered, nil
}

func (f *fakePluginHost) Policies() ([]*policy.Policy, []error) { return nil, nil }

func (f *fakePluginHost) Data(id string) (*plugins.DataStore, error) {
	return nil, errors.New("fake plugin host has no data store")
}

func pluginHostState(host *fakePluginHost) State {
	state := DefaultState()
	state.Plugins = host
	return state
}

func TestPluginsMasterSwitchPersists(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	if state.Data().Plugins.Enabled {
		t.Fatal("plugins start enabled")
	}
	outcome, err := state.Apply(SetPluginsEnabled(true))
	if err != nil || !outcome.Applied || !outcome.PolicyChanged {
		t.Fatalf("enable = %#v, %v", outcome, err)
	}
	if !host.config.Enabled {
		t.Fatal("the host's config was not saved")
	}
	if data := state.Data().Plugins; !data.Available || !data.Enabled {
		t.Fatalf("page = %#v", data)
	}
	host.calls = nil
	outcome, err = state.Apply(SetPluginsEnabled(true))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("repeated enable = %#v, %v", outcome, err)
	}
	if len(host.calls) != 0 {
		t.Fatalf("a repeated enable wrote again: %v", host.calls)
	}
	if _, err := state.Apply(SetPluginsEnabled(false)); err != nil || host.config.Enabled {
		t.Fatalf("disable = %v, %v", host.config.Enabled, err)
	}
}

func TestPluginsInstalledEnableRemoveAndInstall(t *testing.T) {
	host := &fakePluginHost{installed: []plugins.Installed{
		{Manifest: plugins.Manifest{ID: "b", Name: "Beta", Version: "2.0.0", Author: "Bea"}, Verified: true},
		{Manifest: plugins.Manifest{ID: "a", Name: "Alpha", Version: "1.0.0", Author: "Ada"}, Enabled: true},
	}}
	state := pluginHostState(host)
	data := state.Data().Plugins
	if !data.Available || len(data.Installed) != 2 || data.Installed[0].Manifest.Name != "Alpha" {
		t.Fatalf("installed = %#v", data.Installed)
	}
	if !data.Installed[1].Verified || data.Installed[0].Verified {
		t.Fatalf("badges = %#v", data.Installed)
	}

	if _, err := state.Apply(SetPluginEnabled("a", false)); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(host.calls, "enabled:a") || host.installed[1].Enabled {
		t.Fatalf("calls = %v, installed = %#v", host.calls, host.installed)
	}

	if _, err := state.Apply(RemovePlugin("a")); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(host.calls, "remove:a") || len(state.Data().Plugins.Installed) != 1 {
		t.Fatalf("calls = %v, installed = %#v", host.calls, state.Data().Plugins.Installed)
	}

	entry := plugins.Entry{ID: "c", Name: "Gamma", Author: "Gia"}
	version := plugins.Version{Version: "3.0.0", API: jsplugin.API}
	outcome, err := state.Apply(InstallPlugin(entry, version))
	if err != nil || !outcome.PolicyChanged {
		t.Fatalf("install = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "install:c@3.0.0") {
		t.Fatalf("calls = %v", host.calls)
	}
	installed := state.Data().Plugins.Installed
	if len(installed) != 2 || !installed[1].Verified || installed[1].Manifest.Version != "3.0.0" {
		t.Fatalf("installed = %#v", installed)
	}
}

func TestPluginsBrowseChoosesLatestCompatibleRelease(t *testing.T) {
	host := &fakePluginHost{
		installed: []plugins.Installed{{Manifest: plugins.Manifest{ID: "alpha", Name: "Alpha", Version: "1.0.0"}}},
		entries: []plugins.Entry{
			{
				ID: "alpha", Name: "Alpha", Author: "Ada",
				Versions: []plugins.Version{
					{Version: "1.0.0", API: jsplugin.API},
					{Version: "2.0.0", API: jsplugin.API, Yanked: true},
					{Version: "1.5.0", API: jsplugin.API},
					{Version: "3.0.0", API: jsplugin.API + 1},
				},
			},
			{
				ID: "beta", Name: "Beta",
				Versions: []plugins.Version{{Version: "4.0.0", API: jsplugin.API + 1}},
			},
			{
				ID: "gamma", Name: "Gamma",
				Versions: []plugins.Version{
					{Version: "1.0.0", API: jsplugin.API, Yanked: true},
					{Version: "0.9.0", API: jsplugin.API, Yanked: true},
				},
			},
		},
	}
	state := pluginHostState(host)
	if data := state.Data().Plugins; data.Browsed || len(data.Browse) != 0 {
		t.Fatalf("page browsed before a fetch: %#v", data)
	}
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if !data.Browsed || len(data.Browse) != 2 {
		t.Fatalf("browse = %#v", data)
	}
	if data.Browse[0].Entry.ID != "alpha" || data.Browse[0].Version.Version != "1.5.0" ||
		!data.Browse[0].Installed || data.Browse[0].Version.Yanked {
		t.Fatalf("alpha = %#v", data.Browse[0])
	}
	if data.Browse[1].Entry.ID != "gamma" || !data.Browse[1].Version.Yanked ||
		data.Browse[1].Version.Version != "1.0.0" {
		t.Fatalf("gamma = %#v", data.Browse[1])
	}
}

func TestPluginsBrowseEmptyAndFailuresBecomeNotices(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if !data.Browsed || len(data.Browse) != 0 || data.Notice != nil {
		t.Fatalf("empty browse = %#v", data)
	}

	host.browseErr = errors.New("bad signature")
	if outcome, err := state.Apply(BrowsePlugins()); err != nil || !outcome.Applied {
		t.Fatalf("failed browse = %#v, %v", outcome, err)
	}
	data = state.Data().Plugins
	if data.Notice == nil || data.Notice.Kind != PluginNoticeBrowse ||
		data.Notice.Title != locales.PluginsBrowseFailed() || !strings.Contains(data.Notice.Detail, "bad signature") {
		t.Fatalf("notice = %#v", data.Notice)
	}

	for _, tc := range []struct {
		name   string
		change Change
		kind   PluginNoticeKind
		title  string
		setErr func(error)
	}{
		{"install", InstallPlugin(plugins.Entry{ID: "x"}, plugins.Version{Version: "1.0.0"}), PluginNoticeInstall,
			locales.PluginsInstallFailed(), func(err error) { host.installErr = err }},
		{"remove", RemovePlugin("x"), PluginNoticeRemove,
			locales.PluginsRemoveFailed(), func(err error) { host.removeErr = err }},
		{"enable", SetPluginEnabled("x", true), PluginNoticeEnable,
			locales.PluginsEnableFailed(), func(err error) { host.enableErr = err }},
		{"load", LoadPluginDir("/tmp/x"), PluginNoticeLoad,
			locales.PluginsLoadFailed(), func(err error) { host.loadErr = err }},
		{"config", SetPluginsEnabled(true), PluginNoticeSettings,
			locales.PluginsSettingsFailed(), func(err error) { host.configErr = err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host.browseErr, host.installErr, host.removeErr, host.enableErr, host.loadErr, host.configErr = nil, nil, nil, nil, nil, nil
			tc.setErr(errors.New("failed " + tc.name))
			outcome, err := state.Apply(tc.change)
			if err != nil || !outcome.Applied {
				t.Fatalf("apply = %#v, %v", outcome, err)
			}
			notice := state.Data().Plugins.Notice
			if notice == nil || notice.Kind != tc.kind || notice.Title != tc.title {
				t.Fatalf("notice = %#v", notice)
			}
			if !strings.Contains(notice.Detail, "failed "+tc.name) {
				t.Fatalf("detail = %q", notice.Detail)
			}
		})
	}
}

func TestPluginsDeveloperLoad(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	if outcome, err := state.Apply(LoadPluginDir("  /tmp/plugin  ")); err != nil || !outcome.PolicyChanged {
		t.Fatalf("load = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "load:/tmp/plugin") {
		t.Fatalf("calls = %v", host.calls)
	}
	installed := state.Data().Plugins.Installed
	if len(installed) != 1 || installed[0].Manifest.ID != "loaded" || installed[0].Verified {
		t.Fatalf("installed = %#v", installed)
	}
	if _, err := state.Apply(LoadPluginDir("   ")); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("blank path = %v", err)
	}
}

func TestPluginsInstallAsksBeforeGrantingCapabilities(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	entry := plugins.Entry{ID: "net", Name: "Net"}
	version := plugins.Version{
		Version: "1.0.0",
		API:     jsplugin.API,
		Capabilities: plugins.Capabilities{
			Network: []string{"api.example.com", "*.example.com"},
			Storage: true,
		},
	}
	outcome, err := state.Apply(InstallPlugin(entry, version))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("install = %#v, %v", outcome, err)
	}
	if slices.Contains(host.calls, "install:net@1.0.0") {
		t.Fatalf("installed before approval: %v", host.calls)
	}
	data := state.Data().Plugins
	if data.Pending == nil {
		t.Fatal("no approval asked")
	}
	pending := *data.Pending
	if pending.Kind != PluginApprovalInstall || pending.ID != "net" || pending.Name != "Net" ||
		pending.Version != "1.0.0" || !slices.Equal(pending.Network, version.Capabilities.Network) || !pending.Storage {
		t.Fatalf("pending = %#v", pending)
	}
	if pending.Entry.ID != "net" || pending.Release.Version != "1.0.0" {
		t.Fatalf("the approval cannot be confirmed: %#v", pending)
	}

	outcome, err = state.Apply(ConfirmPlugin(pending))
	if err != nil || !outcome.Applied || !outcome.PolicyChanged {
		t.Fatalf("confirm = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "install:net@1.0.0") {
		t.Fatalf("confirmation did not install: %v", host.calls)
	}
	if state.Data().Plugins.Pending != nil {
		t.Fatal("the approval survives the install")
	}
	if len(host.installed) != 1 || !slices.Equal(host.installed[0].Granted.Network, version.Capabilities.Network) {
		t.Fatalf("installed = %#v", host.installed)
	}
}

func TestPluginsCancelKeepsThePluginOut(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	version := plugins.Version{
		Version:      "1.0.0",
		API:          jsplugin.API,
		Capabilities: plugins.Capabilities{Network: []string{"api.example.com"}},
	}
	if _, err := state.Apply(InstallPlugin(plugins.Entry{ID: "net", Name: "Net"}, version)); err != nil {
		t.Fatal(err)
	}
	outcome, err := state.Apply(CancelPlugin())
	if err != nil || !outcome.Applied {
		t.Fatalf("cancel = %#v, %v", outcome, err)
	}
	if state.Data().Plugins.Pending != nil {
		t.Fatal("the approval survives the cancel")
	}
	if slices.Contains(host.calls, "install:net@1.0.0") {
		t.Fatalf("cancel installed the plugin: %v", host.calls)
	}
}

func TestPluginsUpdateAsksOnlyWhenCapabilitiesWiden(t *testing.T) {
	entry := plugins.Entry{ID: "net", Name: "Net"}
	host := &fakePluginHost{installed: []plugins.Installed{{
		Manifest: plugins.Manifest{ID: "net", Name: "Net", Version: "1.0.0"},
		Verified: true,
		Granted:  plugins.Capabilities{Network: []string{"api.example.com"}},
	}}}
	state := pluginHostState(host)

	unchanged := plugins.Version{
		Version:      "1.1.0",
		API:          jsplugin.API,
		Capabilities: plugins.Capabilities{Network: []string{"api.example.com"}},
	}
	outcome, err := state.Apply(InstallPlugin(entry, unchanged))
	if err != nil || !outcome.PolicyChanged {
		t.Fatalf("unchanged update = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "install:net@1.1.0") || state.Data().Plugins.Pending != nil {
		t.Fatalf("unchanged update asked: calls %v, pending %#v", host.calls, state.Data().Plugins.Pending)
	}

	widened := plugins.Version{
		Version:      "1.2.0",
		API:          jsplugin.API,
		Capabilities: plugins.Capabilities{Network: []string{"api.example.com", "*.other.com"}, Storage: true},
	}
	outcome, err = state.Apply(InstallPlugin(entry, widened))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("widened update = %#v, %v", outcome, err)
	}
	if slices.Contains(host.calls, "install:net@1.2.0") {
		t.Fatalf("widened update installed before approval: %v", host.calls)
	}
	pending := state.Data().Plugins.Pending
	if pending == nil || pending.Kind != PluginApprovalInstall || !pending.Update || !pending.Storage ||
		!slices.Equal(pending.Network, []string{"*.other.com"}) {
		t.Fatalf("pending = %#v", pending)
	}
	if outcome, err := state.Apply(ConfirmPlugin(*pending)); err != nil || !outcome.PolicyChanged {
		t.Fatalf("confirm = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "install:net@1.2.0") {
		t.Fatalf("confirmation did not install: %v", host.calls)
	}
}

func TestPluginsDeveloperLoadAsksForCapabilities(t *testing.T) {
	host := &fakePluginHost{preview: plugins.Manifest{
		ID: "local", Name: "Local", Version: "0.1.0", API: jsplugin.API,
		Capabilities: plugins.Capabilities{Storage: true},
	}}
	state := pluginHostState(host)
	outcome, err := state.Apply(LoadPluginDir("  /tmp/local  "))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("load = %#v, %v", outcome, err)
	}
	if slices.Contains(host.calls, "load:/tmp/local") {
		t.Fatalf("loaded before approval: %v", host.calls)
	}
	pending := state.Data().Plugins.Pending
	if pending == nil || pending.Kind != PluginApprovalLoad || pending.Path != "/tmp/local" || !pending.Storage {
		t.Fatalf("pending = %#v", pending)
	}
	outcome, err = state.Apply(ConfirmPlugin(*pending))
	if err != nil || !outcome.PolicyChanged {
		t.Fatalf("confirm = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "load:/tmp/local") {
		t.Fatalf("confirmation did not load: %v", host.calls)
	}
	if len(host.installed) != 1 || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
}

func TestPluginsDeveloperLoadPreviewFailureIsANotice(t *testing.T) {
	host := &fakePluginHost{previewErr: errors.New("no plugin.json")}
	state := pluginHostState(host)
	outcome, err := state.Apply(LoadPluginDir("/tmp/bad"))
	if err != nil || !outcome.Applied {
		t.Fatalf("load = %#v, %v", outcome, err)
	}
	notice := state.Data().Plugins.Notice
	if notice == nil || notice.Kind != PluginNoticeLoad || !strings.Contains(notice.Detail, "no plugin.json") {
		t.Fatalf("notice = %#v", notice)
	}
	if slices.Contains(host.calls, "load:/tmp/bad") {
		t.Fatalf("a failed preview loaded the folder: %v", host.calls)
	}
}

func TestPluginsWithoutAHostAreUnavailable(t *testing.T) {
	state := DefaultState()
	if data := state.Data().Plugins; data.Available {
		t.Fatalf("plugins available without a host: %#v", data)
	}
	if _, err := state.Apply(SetPluginsEnabled(true)); !errors.Is(err, ErrPluginsUnavailable) {
		t.Fatalf("enable without a host = %v", err)
	}
	if _, err := state.Apply(BrowsePlugins()); !errors.Is(err, ErrPluginsUnavailable) {
		t.Fatalf("browse without a host = %v", err)
	}
}

func TestPluginsHostSurvivesDecode(t *testing.T) {
	host := &fakePluginHost{}
	state := pluginHostState(host)
	data, err := state.Encode()
	if err != nil {
		t.Fatal(err)
	}
	fresh := DefaultState()
	fresh.Plugins = host
	if err := fresh.Decode(data); err != nil {
		t.Fatal(err)
	}
	if fresh.Plugins != host {
		t.Fatal("decoding settings dropped the plugin host")
	}
}

func TestPluginsBrowseMarksNewerInstalledRelease(t *testing.T) {
	host := &fakePluginHost{
		installed: []plugins.Installed{
			{Manifest: plugins.Manifest{ID: "focus", Name: "Focus", Version: "1.5.0"}},
			{Manifest: plugins.Manifest{ID: "same", Name: "Same", Version: "2.0.0"}},
		},
		entries: []plugins.Entry{
			{
				ID: "focus", Name: "Focus",
				Versions: []plugins.Version{
					{Version: "1.5.0", API: jsplugin.API},
					{Version: "1.6.0", API: jsplugin.API},
					{Version: "2.0.0", API: jsplugin.API, Yanked: true},
					{Version: "3.0.0", API: jsplugin.API + 1},
				},
			},
			{
				ID: "same", Name: "Same",
				Versions: []plugins.Version{{Version: "2.0.0", API: jsplugin.API}},
			},
		},
	}
	state := pluginHostState(host)
	if data := state.Data().Plugins; data.Browsed || len(data.Browse) != 0 {
		t.Fatalf("browse before a fetch = %#v", data)
	}
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	browse := state.Data().Plugins.Browse
	if len(browse) != 2 {
		t.Fatalf("browse = %#v", browse)
	}
	focus, same := browse[0], browse[1]
	if focus.Entry.ID != "focus" || !focus.Installed || !focus.Update || focus.Version.Version != "1.6.0" {
		t.Fatalf("focus = %#v", focus)
	}
	if same.Entry.ID != "same" || !same.Installed || same.Update {
		t.Fatalf("same = %#v", same)
	}
}

func TestPluginsBrowseDiscoversCommunityEntries(t *testing.T) {
	host := &fakePluginHost{
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus", Repo: "https://github.com/ada/focus",
			Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
		}},
		discovered: []plugins.Entry{{
			ID: "canvas", Name: "Canvas", Repo: "https://github.com/ada/canvas",
			Versions: []plugins.Version{{
				Version: "0.2.0", API: jsplugin.API,
				Capabilities: plugins.Capabilities{Storage: true},
			}},
		}},
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(host.calls, "browse") || !slices.Contains(host.calls, "discover") {
		t.Fatalf("calls = %v", host.calls)
	}
	data := state.Data().Plugins
	if len(data.Browse) != 1 || len(data.Discovered) != 1 {
		t.Fatalf("browse = %#v, discovered = %#v", data.Browse, data.Discovered)
	}
	if data.Browse[0].Entry.Source != plugins.SourceRegistry {
		t.Fatalf("curated source = %q", data.Browse[0].Entry.Source)
	}
	if data.Discovered[0].Entry.Source != plugins.SourceGitHub {
		t.Fatalf("discovered source = %q", data.Discovered[0].Entry.Source)
	}
	if data.Discovered[0].Entry.Repo != "https://github.com/ada/canvas" {
		t.Fatalf("discovered repo = %q", data.Discovered[0].Entry.Repo)
	}

	listing := data.Discovered[0]
	outcome, err := state.Apply(InstallPlugin(listing.Entry, listing.Version))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("install = %#v, %v", outcome, err)
	}
	pending := state.Data().Plugins.Pending
	if pending == nil || pending.Kind != PluginApprovalInstall || !pending.Storage ||
		pending.Entry.Source != plugins.SourceGitHub {
		t.Fatalf("pending = %#v", pending)
	}
	if len(host.installs) != 0 {
		t.Fatalf("installed before approval: %#v", host.installs)
	}
	if outcome, err := state.Apply(ConfirmPlugin(*pending)); err != nil || !outcome.PolicyChanged {
		t.Fatalf("confirm = %#v, %v", outcome, err)
	}
	if len(host.installs) != 1 || host.installs[0].ID != "canvas" ||
		host.installs[0].Source != plugins.SourceGitHub {
		t.Fatalf("installs = %#v", host.installs)
	}
	if installed := state.Data().Plugins.Installed; len(installed) != 1 ||
		installed[0].Manifest.ID != "canvas" {
		t.Fatalf("installed = %#v", installed)
	}
}

func TestPluginsDiscoverFailureKeepsCuratedBrowse(t *testing.T) {
	host := &fakePluginHost{
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus",
			Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
		}},
		discoverErr: errors.New("rate limited"),
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if len(data.Browse) != 1 || len(data.Discovered) != 0 {
		t.Fatalf("browse = %#v, discovered = %#v", data.Browse, data.Discovered)
	}
	if data.Notice != nil {
		t.Fatalf("a discovery failure replaced the page notice: %#v", data.Notice)
	}
	notice := data.DiscoverNotice
	if notice == nil || notice.Kind != PluginNoticeDiscover ||
		notice.Title != locales.PluginsDiscoverFailed() ||
		!strings.Contains(notice.Detail, "rate limited") {
		t.Fatalf("notice = %#v", notice)
	}
}

func TestPluginsBrowseFailureStillDiscovers(t *testing.T) {
	host := &fakePluginHost{
		browseErr: errors.New("bad signature"),
		discovered: []plugins.Entry{{
			ID: "canvas", Name: "Canvas",
			Versions: []plugins.Version{{Version: "0.2.0", API: jsplugin.API}},
		}},
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if len(data.Browse) != 0 || len(data.Discovered) != 1 {
		t.Fatalf("browse = %#v, discovered = %#v", data.Browse, data.Discovered)
	}
	if data.Notice == nil || data.Notice.Kind != PluginNoticeBrowse {
		t.Fatalf("notice = %#v", data.Notice)
	}
	if data.DiscoverNotice != nil {
		t.Fatalf("a browse failure became a discovery notice: %#v", data.DiscoverNotice)
	}
}

func TestPluginsBrowseAndDiscoverFailuresStaySeparate(t *testing.T) {
	host := &fakePluginHost{
		browseErr:   errors.New("bad signature"),
		discoverErr: errors.New("rate limited"),
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if data.Notice == nil || data.Notice.Kind != PluginNoticeBrowse ||
		!strings.Contains(data.Notice.Detail, "bad signature") {
		t.Fatalf("browse notice = %#v", data.Notice)
	}
	if data.DiscoverNotice == nil || data.DiscoverNotice.Kind != PluginNoticeDiscover ||
		!strings.Contains(data.DiscoverNotice.Detail, "rate limited") {
		t.Fatalf("discover notice = %#v", data.DiscoverNotice)
	}
}

func TestPluginsUpdateNamesOnlyNewAsks(t *testing.T) {
	host := &fakePluginHost{
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "net", Name: "Net", Version: "1.0.0"},
			Verified: true,
			Granted: plugins.Capabilities{
				Network: []string{"api.example.com", "+.old.com"},
			},
		}},
		entries: []plugins.Entry{{
			ID: "net", Name: "Net",
			Versions: []plugins.Version{{
				Version: "2.0.0", API: jsplugin.API,
				Capabilities: plugins.Capabilities{
					Network: []string{"api.example.com", "+.old.com", "*.new.com"},
					Storage: true,
				},
			}},
		}},
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	listing := state.Data().Plugins.Browse[0]
	if !listing.Update {
		t.Fatalf("listing = %#v", listing)
	}
	outcome, err := state.Apply(InstallPlugin(listing.Entry, listing.Version))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("update = %#v, %v", outcome, err)
	}
	if slices.Contains(host.calls, "install:net@2.0.0") {
		t.Fatalf("installed before approval: %v", host.calls)
	}
	pending := state.Data().Plugins.Pending
	if pending == nil || pending.Kind != PluginApprovalInstall || !pending.Update ||
		!slices.Equal(pending.Network, []string{"*.new.com"}) || !pending.Storage {
		t.Fatalf("pending = %#v", pending)
	}
	if outcome, err := state.Apply(ConfirmPlugin(*pending)); err != nil || !outcome.PolicyChanged {
		t.Fatalf("confirm = %#v, %v", outcome, err)
	}
	if !slices.Contains(host.calls, "install:net@2.0.0") {
		t.Fatalf("confirmation did not install: %v", host.calls)
	}
}

func TestPluginsUpdateWithoutNewAsksInstallsDirectly(t *testing.T) {
	for _, tc := range []struct {
		name   string
		grant  plugins.Capabilities
		asked  plugins.Capabilities
		reason string
	}{
		{
			name:   "narrowed wildcard",
			grant:  plugins.Capabilities{Network: []string{"+.example.com"}, Storage: true},
			asked:  plugins.Capabilities{Network: []string{"*.example.com"}, Storage: true},
			reason: "a one-level ask is inside a grant of any depth",
		},
		{
			name:   "narrowed storage",
			grant:  plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
			asked:  plugins.Capabilities{Network: []string{"api.example.com"}},
			reason: "storage was not asked again",
		},
		{
			name:   "unchanged",
			grant:  plugins.Capabilities{Network: []string{"api.example.com"}},
			asked:  plugins.Capabilities{Network: []string{"api.example.com"}},
			reason: "nothing changed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := plugins.Entry{ID: "net", Name: "Net"}
			host := &fakePluginHost{installed: []plugins.Installed{{
				Manifest: plugins.Manifest{ID: "net", Name: "Net", Version: "1.0.0"},
				Verified: true,
				Granted:  tc.grant,
			}}}
			state := pluginHostState(host)
			version := plugins.Version{Version: "2.0.0", API: jsplugin.API, Capabilities: tc.asked}
			outcome, err := state.Apply(InstallPlugin(entry, version))
			if err != nil || !outcome.PolicyChanged {
				t.Fatalf("update = %#v, %v (%s)", outcome, err, tc.reason)
			}
			if !slices.Contains(host.calls, "install:net@2.0.0") {
				t.Fatalf("did not install directly: %v (%s)", host.calls, tc.reason)
			}
			if pending := state.Data().Plugins.Pending; pending != nil {
				t.Fatalf("asked anyway: %#v (%s)", pending, tc.reason)
			}
		})
	}
}

func TestPluginsPanelOpensClosesAndRemoves(t *testing.T) {
	host := &fakePluginHost{installed: []plugins.Installed{{
		Manifest: plugins.Manifest{
			ID: "focus", Name: "Focus Mode", Version: "1.2.0", Author: "Ada",
			License: "MIT", Homepage: "https://example.com/focus",
			Description: "Dims everything but the paragraph being written.",
		},
		Enabled:  true,
		Verified: true,
		Granted:  plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
	}}}
	state := pluginHostState(host)
	outcome, err := state.Apply(OpenPlugin("focus"))
	if err != nil || !outcome.Applied {
		t.Fatalf("open = %#v, %v", outcome, err)
	}
	detail := state.Data().Plugins.Detail
	if detail == nil {
		t.Fatal("no panel opened")
	}
	if detail.ID != "focus" || detail.Name != "Focus Mode" || detail.Version != "1.2.0" ||
		detail.Author != "Ada" || detail.License != "MIT" ||
		detail.Homepage != "https://example.com/focus" || detail.Description == "" ||
		!detail.Enabled || !slices.Equal(detail.Granted.Network, []string{"api.example.com"}) ||
		!detail.Granted.Storage {
		t.Fatalf("detail = %#v", detail)
	}
	if len(detail.Options) != 0 {
		t.Fatalf("options without a policy = %#v", detail.Options)
	}

	if _, err := state.Apply(OpenPlugin("missing")); err != nil {
		t.Fatal(err)
	}
	if state.Data().Plugins.Detail == nil {
		t.Fatal("opening an unknown plugin closed the panel")
	}
	if _, err := state.Apply(ClosePlugin()); err != nil {
		t.Fatal(err)
	}
	if state.Data().Plugins.Detail != nil {
		t.Fatal("the panel survives the close")
	}
	if _, err := state.Apply(OpenPlugin("")); !errors.Is(err, ErrInvalidChange) {
		t.Fatalf("empty open = %v", err)
	}

	if _, err := state.Apply(OpenPlugin("focus")); err != nil {
		t.Fatal(err)
	}
	if _, err := state.Apply(RemovePlugin("focus")); err != nil {
		t.Fatal(err)
	}
	if state.Data().Plugins.Detail != nil {
		t.Fatal("the panel survives the plugin's removal")
	}
}

func focusTestPolicy() *policy.Policy {
	return policy.Define("js.focus", func(p *policy.P) {
		mode := policy.Bool("mode", true, policy.Label("Mode"), policy.Description("Focus mode"))
		policy.Get(p, mode)
		p.Showcase(time.Second, policy.Types("Focus"))
	}, policy.Label("Focus"), policy.Description("Focus mode"))
}

func TestPluginsPanelOptionsRouteToSetOption(t *testing.T) {
	before := manifest.Plugins
	manifest.Plugins = []*policy.Policy{focusTestPolicy()}
	t.Cleanup(func() { manifest.Plugins = before })

	host := &fakePluginHost{installed: []plugins.Installed{{
		Manifest: plugins.Manifest{ID: "focus", Name: "Focus", Version: "1.0.0"},
		Enabled:  true,
	}}}
	state := pluginHostState(host)
	if _, err := state.Apply(OpenPlugin("focus")); err != nil {
		t.Fatal(err)
	}
	detail := state.Data().Plugins.Detail
	if detail == nil || len(detail.Options) != 1 {
		t.Fatalf("detail = %#v", detail)
	}
	option := detail.Options[0]
	if option.Key != "js.focus.mode" || option.Label != "Mode" || option.Value != true {
		t.Fatalf("option = %#v", option)
	}
	if detail.Showcase == nil {
		t.Fatal("the policy's showcase is missing")
	}
	outcome, err := state.Apply(SetOption("js.focus.mode", false))
	if err != nil || !outcome.PolicyChanged {
		t.Fatalf("option = %#v, %v", outcome, err)
	}
	if state.Policy["js.focus.mode"] != false {
		t.Fatalf("policy = %#v", state.Policy)
	}
	option = state.Data().Plugins.Detail.Options[0]
	if option.Value != false {
		t.Fatalf("panel option = %#v", option)
	}
}

func TestPluginsPanelDisclosesBackgroundServiceAndCachesIt(t *testing.T) {
	dir := t.TempDir()
	source := `export function build(host) {
  host.service({ handler: "sync", everyMs: 1000, whileHidden: true });
}
export async function sync() {}`
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	host := &fakePluginHost{installed: []plugins.Installed{{
		Manifest: plugins.Manifest{
			ID: "sync", Name: "Sync", Version: "1.0.0", Entry: "index.js",
		},
		Dir: dir,
	}}}
	state := pluginHostState(host)
	if _, err := state.Apply(OpenPlugin("sync")); err != nil {
		t.Fatal(err)
	}
	if detail := state.Data().Plugins.Detail; detail == nil || !detail.RunsWhileHidden {
		t.Fatalf("detail = %#v", detail)
	}

	quiet := `export function build(host) {
  host.service({ handler: "sync", everyMs: 1000 });
}
export async function sync() {}`
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(quiet), 0o644); err != nil {
		t.Fatal(err)
	}
	if detail := state.Data().Plugins.Detail; detail == nil || !detail.RunsWhileHidden {
		t.Fatalf("the panel rebuilt the service declarations: %#v", detail)
	}
	host.installed[0].Manifest.Version = "1.1.0"
	if detail := state.Data().Plugins.Detail; detail == nil || detail.RunsWhileHidden {
		t.Fatalf("a new version kept the old declarations: %#v", detail)
	}
}

// Listings are keyed by publisher and id, as the catalog is: two sources
// may publish the same id, and only the installed copy's own publisher
// offers its update.
func TestPluginsListingsKeyByOriginAndID(t *testing.T) {
	const curated = "https://plugins.example/index.json"
	const other = "https://other.example/index.json"
	repo := "https://github.com/ada/focus"
	host := &fakePluginHost{
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus", Version: "1.0.0"},
			Verified: true,
			Origin:   curated,
		}},
		entries: []plugins.Entry{
			{
				ID: "focus", Name: "Focus", Origin: curated,
				Versions: []plugins.Version{
					{Version: "1.0.0", API: jsplugin.API},
					{Version: "2.0.0", API: jsplugin.API},
				},
			},
			{
				ID: "focus", Name: "Focus", Origin: other,
				Versions: []plugins.Version{{Version: "3.0.0", API: jsplugin.API}},
			},
		},
		discovered: []plugins.Entry{{
			ID: "focus", Name: "Focus", Repo: repo, Origin: repo,
			Versions: []plugins.Version{{Version: "4.0.0", API: jsplugin.API}},
		}},
	}
	state := pluginHostState(host)
	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if len(data.Browse) != 2 {
		t.Fatalf("browse = %#v", data.Browse)
	}
	byOrigin := make(map[string]PluginListing, len(data.Browse))
	for _, listing := range data.Browse {
		byOrigin[listing.Entry.Origin] = listing
	}
	installed, ok := byOrigin[curated]
	if !ok || !installed.Installed || !installed.Update || installed.Version.Version != "2.0.0" {
		t.Fatalf("the installed publisher's listing = %#v", installed)
	}
	sameID, ok := byOrigin[other]
	if !ok || sameID.Entry.ID != "focus" || sameID.Installed || sameID.Update {
		t.Fatalf("another registry's same-id listing = %#v", sameID)
	}
	if len(data.Discovered) != 1 {
		t.Fatalf("discovered = %#v", data.Discovered)
	}
	if sameID := data.Discovered[0]; sameID.Entry.ID != "focus" || sameID.Installed || sameID.Update {
		t.Fatalf("a discovered repository's same-id listing = %#v", sameID)
	}
}

// A confirmation is bound to what the page showed: the publisher, the
// release, its package digest and the capabilities it asks.
func TestPluginsConfirmationIsBoundToTheApproval(t *testing.T) {
	release := plugins.Version{
		Version: "2.0.0", API: jsplugin.API,
		SHA256:       "8f14e45fceea167a5a36dedd4bea2543",
		Capabilities: plugins.Capabilities{Network: []string{"api.example.com"}},
	}
	for _, tc := range []struct {
		name   string
		mutate func(*PluginApproval)
		stale  bool
	}{
		{"unchanged", func(*PluginApproval) {}, false},
		{"another digest", func(a *PluginApproval) { a.Release.SHA256 = "c9f0f895fb98ab9159f51fd0297e236d" }, true},
		{"another publisher", func(a *PluginApproval) { a.Entry.Origin = "https://other.example/index.json" }, true},
		{"widened capabilities", func(a *PluginApproval) {
			a.Release.Capabilities.Network = []string{"api.example.com", "*.other.com"}
		}, true},
		{"storage added", func(a *PluginApproval) { a.Release.Capabilities.Storage = true }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &fakePluginHost{installed: []plugins.Installed{{
				Manifest: plugins.Manifest{ID: "net", Name: "Net", Version: "1.0.0"},
				Verified: true,
				Granted:  plugins.Capabilities{},
				Origin:   "https://plugins.example/index.json",
			}}}
			state := pluginHostState(host)
			entry := plugins.Entry{
				ID: "net", Name: "Net", Origin: "https://plugins.example/index.json",
				Versions: []plugins.Version{release},
			}
			if _, err := state.Apply(InstallPlugin(entry, release)); err != nil {
				t.Fatal(err)
			}
			pending := state.Data().Plugins.Pending
			if pending == nil {
				t.Fatal("no approval asked for a release that widens the grant")
			}
			confirmation := *pending
			tc.mutate(&confirmation)

			outcome, err := state.Apply(ConfirmPlugin(confirmation))
			if err != nil {
				t.Fatal(err)
			}
			installed := slices.Contains(host.calls, "install:net@2.0.0")
			if tc.stale {
				if outcome.Applied || outcome.PolicyChanged || installed {
					t.Fatalf("a stale confirmation installed: %#v, calls %v", outcome, host.calls)
				}
				if state.Data().Plugins.Pending == nil {
					t.Fatal("a stale confirmation spent the approval")
				}
				return
			}
			if !outcome.Applied || !outcome.PolicyChanged || !installed {
				t.Fatalf("the confirmation did not install: %#v, calls %v", outcome, host.calls)
			}
		})
	}
}

// A fetch runs off the UI thread: the change returns while the network is
// still out, the page says it is loading, and the result comes back
// through the host's own apply path.
func TestPluginsBrowseReturnsBeforeTheNetworkDoes(t *testing.T) {
	host := &fakePluginHost{
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus",
			Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
		}},
		browseGate:    make(chan struct{}),
		browseStarted: make(chan struct{}, 1),
	}
	state := pluginHostState(host)
	delivered := make(chan Change, 1)
	state.Deliver = func(change Change) { delivered <- change }

	outcome, err := state.Apply(BrowsePlugins())
	if err != nil || !outcome.Applied {
		t.Fatalf("browse = %#v, %v", outcome, err)
	}
	select {
	case <-host.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	if data := state.Data().Plugins; !data.Loading || data.Browsed || len(data.Browse) != 0 {
		t.Fatalf("the page while the fetch runs = %#v", data)
	}
	if outcome, err := state.Apply(BrowsePlugins()); err != nil || outcome.Applied {
		t.Fatalf("a second fetch = %#v, %v", outcome, err)
	}
	if outcome, err := state.Apply(InstallPlugin(plugins.Entry{ID: "other"}, plugins.Version{Version: "1.0.0"})); err != nil || outcome.Applied {
		t.Fatalf("an install during a fetch = %#v, %v", outcome, err)
	}

	close(host.browseGate)
	var result Change
	select {
	case result = <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reported back")
	}
	if result.Kind != ChangePluginFetched || result.PluginFetch == nil {
		t.Fatalf("result = %#v", result)
	}
	if _, err := state.Apply(result); err != nil {
		t.Fatal(err)
	}
	data := state.Data().Plugins
	if data.Loading || !data.Browsed || len(data.Browse) != 1 || data.Browse[0].Entry.ID != "focus" {
		t.Fatalf("the page after the fetch = %#v", data)
	}
}

// Cancelling a fetch stops it, and its result, arriving after, changes
// nothing.
func TestPluginsCancelDropsTheFetchInFlight(t *testing.T) {
	host := &fakePluginHost{
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus",
			Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
		}},
		browseGate:    make(chan struct{}),
		browseStarted: make(chan struct{}, 1),
	}
	state := pluginHostState(host)
	delivered := make(chan Change, 1)
	state.Deliver = func(change Change) { delivered <- change }

	if _, err := state.Apply(BrowsePlugins()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-host.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	if outcome, err := state.Apply(CancelPlugin()); err != nil || !outcome.Applied {
		t.Fatalf("cancel = %#v, %v", outcome, err)
	}
	if data := state.Data().Plugins; data.Loading {
		t.Fatalf("the page still loads after the cancel: %#v", data)
	}
	var result Change
	select {
	case result = <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the cancelled fetch never returned")
	}
	if outcome, err := state.Apply(result); err != nil || outcome.Applied {
		t.Fatalf("a cancelled fetch's result = %#v, %v", outcome, err)
	}
	if data := state.Data().Plugins; data.Browsed || len(data.Browse) != 0 || data.Notice != nil {
		t.Fatalf("a cancelled fetch reached the page: %#v", data)
	}
}

// An install downloads off the UI thread too, and reports through the
// host's apply path.
func TestPluginsInstallReturnsBeforeTheDownloadDoes(t *testing.T) {
	host := &fakePluginHost{
		installGate:    make(chan struct{}),
		installStarted: make(chan struct{}, 1),
	}
	state := pluginHostState(host)
	delivered := make(chan Change, 1)
	state.Deliver = func(change Change) { delivered <- change }

	entry := plugins.Entry{ID: "focus", Name: "Focus", Origin: "https://plugins.example/index.json"}
	version := plugins.Version{Version: "1.0.0", API: jsplugin.API, SHA256: "8f14e45fceea167a5a36dedd4bea2543"}
	outcome, err := state.Apply(InstallPlugin(entry, version))
	if err != nil || !outcome.Applied || outcome.PolicyChanged {
		t.Fatalf("install = %#v, %v", outcome, err)
	}
	select {
	case <-host.installStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the install never reached the host")
	}
	if data := state.Data().Plugins; !data.Loading || len(data.Installed) != 0 {
		t.Fatalf("the page while the install runs = %#v", data)
	}

	close(host.installGate)
	var result Change
	select {
	case result = <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the install never reported back")
	}
	if result.Kind != ChangePluginInstalled || result.PluginInstalled == nil {
		t.Fatalf("result = %#v", result)
	}
	if outcome, err := state.Apply(result); err != nil || !outcome.Applied || !outcome.PolicyChanged {
		t.Fatalf("the finished install = %#v, %v", outcome, err)
	}
	data := state.Data().Plugins
	if data.Loading || len(data.Installed) != 1 || data.Installed[0].Manifest.ID != "focus" {
		t.Fatalf("the page after the install = %#v", data)
	}
}

// A plugin whose policy does not compile leaves the app on its built-ins,
// with a notice, instead of taking it down.
func TestDefaultStateFallsBackToBuiltins(t *testing.T) {
	before := manifest.Plugins
	t.Cleanup(func() { manifest.Plugins = before })
	manifest.Plugins = []*policy.Policy{policy.Define(policy.CoreID, func(*policy.P) {})}

	state := DefaultState()
	state.Plugins = &fakePluginHost{}
	if state.Program == nil {
		t.Fatal("no program")
	}
	want := compileBuiltins(nil).Catalog().Policies
	got := state.Program.Catalog().Policies
	if len(got) != len(want) {
		t.Fatalf("program has %d policies, want the %d built-ins", len(got), len(want))
	}
	for i := range want {
		if got[i].ID != want[i].ID {
			t.Fatalf("policy %d = %q, want built-in %q", i, got[i].ID, want[i].ID)
		}
	}
	notice := state.Data().Plugins.Notice
	if notice == nil || notice.Kind != PluginNoticeSettings || notice.Title != locales.PluginsLoadFailed() {
		t.Fatalf("notice = %#v", notice)
	}
}
