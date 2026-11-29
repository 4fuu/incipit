package settings

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
)

// fakePluginHost is a plugins.Service held in memory, recording what the
// page asked of it.
type fakePluginHost struct {
	config     plugins.Config
	installed  []plugins.Installed
	entries    []plugins.Entry
	browseErr  error
	installErr error
	removeErr  error
	enableErr  error
	loadErr    error
	configErr  error
	calls      []string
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

func (f *fakePluginHost) LoadDir(path string) (plugins.Installed, error) {
	f.calls = append(f.calls, "load:"+path)
	if f.loadErr != nil {
		return plugins.Installed{}, f.loadErr
	}
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: "loaded", Name: "Loaded", Version: "1.0.0", API: jsplugin.API},
		Enabled:  true,
		Dir:      path,
	}
	f.installed = append(f.installed, installed)
	return installed, nil
}

func (f *fakePluginHost) Install(_ context.Context, entry plugins.Entry, version plugins.Version) (plugins.Installed, error) {
	f.calls = append(f.calls, "install:"+entry.ID+"@"+version.Version)
	if f.installErr != nil {
		return plugins.Installed{}, f.installErr
	}
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: entry.ID, Name: entry.Name, Version: version.Version, Author: entry.Author},
		Enabled:  true,
		Verified: true,
	}
	f.installed = append(f.installed, installed)
	return installed, nil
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

func (f *fakePluginHost) Browse(context.Context) ([]plugins.Entry, error) {
	f.calls = append(f.calls, "browse")
	if f.browseErr != nil {
		return nil, f.browseErr
	}
	return f.entries, nil
}

func (f *fakePluginHost) Policies() ([]*policy.Policy, []error) { return nil, nil }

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
