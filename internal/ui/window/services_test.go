package window

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type fakeServiceCall struct {
	export string
	req    any
}

type fakeServiceRuntime struct {
	mu      sync.Mutex
	has     map[string]bool
	calls   []fakeServiceCall
	started int
	respond func(export string, req any) (any, error)
	gate    chan struct{}
	closed  bool
}

func (f *fakeServiceRuntime) Has(export string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.has[export]
}

func (f *fakeServiceRuntime) Call(ctx context.Context, export string, req any) (any, error) {
	f.mu.Lock()
	f.started++
	gate, respond := f.gate, f.respond
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, fakeServiceCall{export: export, req: req})
	f.mu.Unlock()
	if respond != nil {
		return respond(export, req)
	}
	return nil, nil
}

func (f *fakeServiceRuntime) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeServiceRuntime) snapshotCalls() []fakeServiceCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeServiceCall(nil), f.calls...)
}

func (f *fakeServiceRuntime) startedCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started
}

func (f *fakeServiceRuntime) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func serviceCalls(f *fakeServiceRuntime, export string) []fakeServiceCall {
	var out []fakeServiceCall
	for _, call := range f.snapshotCalls() {
		if call.export == export {
			out = append(out, call)
		}
	}
	return out
}

func waitForService(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func serviceTestApp(t *testing.T) *AppState {
	t.Helper()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	return app
}

func fakeServiceHost(app *AppState, fake serviceRuntime, decls []jsplugin.ServiceDecl) *serviceHost {
	host := newServiceHost(app)
	host.newRuntime = func(serviceSpec, func() []serviceSheet, func() bool) (serviceRuntime, error) {
		return fake, nil
	}
	host.decls = func(jsplugin.Plugin) ([]jsplugin.ServiceDecl, error) { return decls, nil }
	return host
}

func TestServiceEffectsRouteByStamp(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "seed")
	session := activeSession(t, app)
	paragraph := session.engine.Snapshot().Root().Slot(0).Child(0).ID()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	fake.respond = func(string, any) (any, error) {
		return map[string]any{"edits": []any{map[string]any{"op": "editText"}}}, nil
	}
	host := fakeServiceHost(app, fake, nil)
	host.decode = func(id string, _ doc.Reader, ops []jsplugin.Op) ([]doc.Op, error) {
		if id != "demo" || len(ops) != 1 || ops[0].Op != "editText" {
			return nil, fmt.Errorf("unexpected ops: %s %+v", id, ops)
		}
		return []doc.Op{doc.EditText{
			At:    doc.SlotRef{Node: paragraph, Slot: 0},
			Items: []doc.Item{doc.TextItem("fromEffect", nil)},
		}}, nil
	}
	app.services = host
	host.sync([]serviceSpec{{id: "demo", name: "Demo", storage: true}})

	el := app.pageElement()
	el.Editor.Effect(policy.Effect{
		Kind: policy.EffectMedia,
		Data: map[string]any{"plugin": "demo", "look": "up"},
	})
	waitForService(t, "the media call", func() bool { return len(fake.snapshotCalls()) == 1 })
	call := fake.snapshotCalls()[0]
	if call.export != "media" {
		t.Fatalf("export = %q, want media", call.export)
	}
	data, ok := call.req.(map[string]any)
	if !ok || data["look"] != "up" || data["plugin"] != "demo" {
		t.Fatalf("request = %#v", call.req)
	}
	waitForService(t, "the edit at the effect's page", func() bool {
		return strings.Contains(session.engine.Snapshot().Root().Slot(0).Child(0).Text(), "fromEffect")
	})

	// Built-in typed effects keep their handling and never reach a plugin.
	el.Editor.Effect(policy.Effect{Kind: policy.EffectLearnWord, Data: profile.LearnWord{Word: "seed"}})
	time.Sleep(10 * time.Millisecond)
	if got := len(fake.snapshotCalls()); got != 1 {
		t.Fatalf("typed effect was routed: %d calls", got)
	}
}

func TestPredictUsesAPluginAndFallsBack(t *testing.T) {
	app := serviceTestApp(t)

	collect := func() (chan string, func(string, int, func(string))) {
		got := make(chan string, 1)
		return got, func(string, int, func(string)) { got <- "fallback" }
	}

	got, fallback := collect()
	app.predictText("He", 2, func(text string) { got <- "plugin:" + text }, fallback)
	if answer := waitServiceAnswer(t, got); answer != "fallback" {
		t.Fatalf("no plugin host: answer %q, want fallback", answer)
	}

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, nil)
	host.sync([]serviceSpec{{id: "demo", name: "Demo"}})
	app.services = host

	got, fallback = collect()
	app.predictText("He", 2, func(text string) { got <- "plugin:" + text }, fallback)
	if got := waitServiceAnswer(t, got); got != "fallback" {
		t.Fatalf("no predict export: answer %q, want fallback", got)
	}

	fake.mu.Lock()
	fake.has["predict"] = true
	fake.respond = func(export string, req any) (any, error) {
		if export != "predict" {
			return nil, fmt.Errorf("export %q", export)
		}
		data := req.(map[string]any)
		if data["text"] != "He" || data["at"] != 2 {
			return nil, fmt.Errorf("request %#v", req)
		}
		return map[string]any{"text": "llo"}, nil
	}
	fake.mu.Unlock()

	got, fallback = collect()
	app.predictText("He", 2, func(text string) { got <- "plugin:" + text }, fallback)
	if got := waitServiceAnswer(t, got); got != "plugin:llo" {
		t.Fatalf("plugin predict: answer %q, want plugin:llo", got)
	}
}

func waitServiceAnswer(t *testing.T, got <-chan string) string {
	t.Helper()
	select {
	case answer := <-got:
		return answer
	case <-time.After(2 * time.Second):
		t.Fatal("no prediction answer")
		return ""
	}
}

func TestBackgroundServiceAppliesEditsAsAgent(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "seed")
	session := activeSession(t, app)
	paragraph := session.engine.Snapshot().Root().Slot(0).Child(0).ID()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	fake.respond = func(string, any) (any, error) {
		return map[string]any{
			"sheet": int64(session.key),
			"edits": []any{map[string]any{"op": "editText"}},
		}, nil
	}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{{Handler: "sync", EveryMS: 5}})
	host.decode = func(id string, _ doc.Reader, ops []jsplugin.Op) ([]doc.Op, error) {
		if id != "sync" || len(ops) != 1 || ops[0].Op != "editText" {
			return nil, fmt.Errorf("unexpected ops: %s %+v", id, ops)
		}
		return []doc.Op{doc.EditText{
			At:    doc.SlotRef{Node: paragraph, Slot: 0},
			Items: []doc.Item{doc.TextItem("synced", nil)},
		}}, nil
	}
	app.services = host
	host.sync([]serviceSpec{{id: "sync", name: "Sync", storage: true}})

	waitForService(t, "the background call", func() bool {
		return len(fake.snapshotCalls()) > 0
	})
	call := fake.snapshotCalls()[0]
	if call.export != "sync" {
		t.Fatalf("export = %q, want sync", call.export)
	}
	req, ok := call.req.(map[string]any)
	ids, hasIDs := req["sheets"].([]int64)
	if !ok || !hasIDs || len(ids) != 1 || ids[0] != int64(session.key) {
		t.Fatalf("request = %#v", call.req)
	}
	if hidden, _ := req["hidden"].(bool); hidden {
		t.Fatalf("a foreground tick reports hidden: %#v", req)
	}

	waitForService(t, "the agent edit", func() bool {
		return strings.Contains(session.engine.Snapshot().Root().Slot(0).Child(0).Text(), "synced")
	})
	host.sync(nil)

	last := session.engine.Last()
	if last == nil {
		t.Fatal("no publication")
	}
	found := false
	for _, rec := range last.Records {
		if rec.Kind == doc.RecordTextInserted && strings.Contains(rec.Text, "synced") {
			found = true
			if rec.Origin.Class != doc.OriginAgent {
				t.Fatalf("insertion origin = %v, want OriginAgent", rec.Origin.Class)
			}
		}
	}
	if !found {
		t.Fatalf("no insertion of the service's edit in %+v", last.Records)
	}
}

func TestDisablingStopsTickersAndClosesTheRuntime(t *testing.T) {
	app := serviceTestApp(t)
	app.pageElement()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{{Handler: "tick", EveryMS: 2}})
	app.services = host
	host.sync([]serviceSpec{{id: "ticker", name: "Ticker"}})
	waitForService(t, "a tick", func() bool { return len(fake.snapshotCalls()) > 0 })

	host.sync(nil)
	if !fake.isClosed() {
		t.Fatal("the runtime was not closed")
	}
	stopped := len(fake.snapshotCalls())
	time.Sleep(30 * time.Millisecond)
	if got := len(fake.snapshotCalls()); got != stopped {
		t.Fatalf("ticks continued after disable: %d then %d", stopped, got)
	}
}

func TestATickIsSkippedWhileThePluginIsBusy(t *testing.T) {
	app := serviceTestApp(t)
	app.pageElement()

	gate := make(chan struct{})
	fake := &fakeServiceRuntime{has: map[string]bool{}, gate: gate}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{{Handler: "tick", EveryMS: 2}})
	app.services = host
	host.sync([]serviceSpec{{id: "busy", name: "Busy"}})

	waitForService(t, "the first tick", func() bool { return fake.startedCalls() > 0 })
	time.Sleep(25 * time.Millisecond)
	if got := fake.startedCalls(); got != 1 {
		t.Fatalf("%d calls started while one was in flight", got)
	}
	close(gate)
	waitForService(t, "the first call to finish", func() bool { return len(fake.snapshotCalls()) > 0 })
	host.sync(nil)
}

type fakePluginService struct {
	config    plugins.Config
	installed []plugins.Installed
	entries   []plugins.Entry
	// browseGate holds a fetch open, so a test can see the window while
	// the network is still out.
	browseGate    chan struct{}
	browseStarted chan struct{}
}

func (f *fakePluginService) Config() plugins.Config                { return f.config }
func (f *fakePluginService) SetConfig(config plugins.Config) error { f.config = config; return nil }
func (f *fakePluginService) List() []plugins.Installed             { return f.installed }
func (f *fakePluginService) LoadDir(string) (plugins.Installed, error) {
	return plugins.Installed{}, nil
}
func (f *fakePluginService) PreviewDir(string) (plugins.Manifest, error) {
	return plugins.Manifest{}, nil
}
func (f *fakePluginService) Install(context.Context, plugins.Entry, plugins.Version) (plugins.Installed, error) {
	return plugins.Installed{}, nil
}
func (f *fakePluginService) Remove(string) error           { return nil }
func (f *fakePluginService) SetEnabled(string, bool) error { return nil }
func (f *fakePluginService) Browse(ctx context.Context) ([]plugins.Entry, error) {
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
	return f.entries, nil
}
func (f *fakePluginService) FetchREADME(context.Context, string) (string, error) { return "", nil }

func (f *fakePluginService) Discover(context.Context, bool) ([]plugins.Entry, error) {
	return nil, nil
}

func (f *fakePluginService) CheckUpdate(context.Context, plugins.Entry) (plugins.Entry, error) {
	panic("unexpected update check")
}

func (f *fakePluginService) Policies() ([]*policy.Policy, []error) { return nil, nil }

func (f *fakePluginService) Data(id string) (*plugins.DataStore, error) {
	return nil, fmt.Errorf("fake plugin service has no data store")
}

func TestServiceSpecsUseEnabledPluginsAndGrantedCapabilities(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte("export function build() {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	service := &fakePluginService{
		config: plugins.Config{Enabled: true},
		installed: []plugins.Installed{
			{
				Manifest: plugins.Manifest{ID: "on", Name: "On", Entry: "index.js"},
				Enabled:  true, Dir: dir,
				Granted: plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
			},
			{
				Manifest: plugins.Manifest{ID: "off", Name: "Off", Entry: "index.js"},
				Enabled:  false, Dir: dir,
				Granted: plugins.Capabilities{Network: []string{"evil.example.com"}, Storage: true},
			},
		},
	}
	specs := (&AppState{}).serviceSpecs(service)
	if len(specs) != 1 {
		t.Fatalf("specs = %+v", specs)
	}
	got := specs[0]
	if got.id != "on" || got.name != "On" || got.source != "export function build() {}" {
		t.Fatalf("spec = %+v", got)
	}
	if !got.storage || len(got.network) != 1 || got.network[0] != "api.example.com" {
		t.Fatalf("capabilities = %+v", got)
	}

	service.config.Enabled = false
	if specs := (&AppState{}).serviceSpecs(service); len(specs) != 0 {
		t.Fatalf("specs with the host off = %+v", specs)
	}
}

func TestManualServiceReportsItsOutcome(t *testing.T) {
	app := serviceTestApp(t)
	gate := make(chan struct{})
	failure := fmt.Errorf("connection refused")
	fake := &fakeServiceRuntime{gate: gate, respond: func(handler string, _ any) (any, error) {
		if handler == "test" {
			return nil, failure
		}
		return nil, nil
	}}
	host := fakeServiceHost(app, fake, nil)
	app.services = host
	host.sync([]serviceSpec{{id: "example", name: "Example"}})
	change := appsettings.RunPluginService("example", "test")
	app.applySettings(change)
	app.applySettings(change)
	if run := app.Settings.PluginRun("example", "test"); run == nil || !run.Running {
		t.Fatalf("test service should be running, got %+v", run)
	}
	if run := app.Settings.PluginRun("example", "sync"); run != nil {
		t.Fatalf("a different handler should still be idle, got %+v", run)
	}
	close(gate)
	var notice string
	waitForService(t, "failed manual test", func() bool {
		run := app.Settings.PluginRun("example", "test")
		notice = app.Notices.takeShort()
		return run != nil && !run.Running && run.Err == failure && notice != ""
	})
	if !strings.Contains(notice, locales.PluginsServiceRunFailed()) {
		t.Fatalf("failure notification = %q", notice)
	}
	app.applySettings(appsettings.RunPluginService("example", "sync"))
	waitForService(t, "successful manual sync", func() bool {
		run := app.Settings.PluginRun("example", "sync")
		notice = app.Notices.takeShort()
		return run != nil && !run.Running && run.Err == nil && notice != ""
	})
	if !strings.Contains(notice, locales.PluginsServiceSucceeded()) {
		t.Fatalf("success notification = %q", notice)
	}
	if got := len(serviceCalls(fake, "test")); got != 1 {
		t.Fatalf("manual test was dispatched %d times, want 1", got)
	}
	host.sync([]serviceSpec{{id: "example", source: "replacement"}})
	if run := app.Settings.PluginRun("example", "test"); run != nil {
		t.Fatalf("a replacement runtime should not inherit the previous result, got %+v", run)
	}
}

func TestPluginRuntimeCanLogAndNotifyWithoutStorage(t *testing.T) {
	app := serviceTestApp(t)
	host := newServiceHost(app)
	app.services = host
	host.sync([]serviceSpec{{id: "example", name: "Example", source: `
export function build(host) { host.service({handler: "sync"}); }
export async function sync() {
  host.log("Started sync");
  host.notify("Sync finished");
  host.notify("Too soon");
  host.log("Finished sync");
}`}, {id: "unrelated", source: `export function build() {}`}})
	p := host.plugin("example")
	if _, err := p.callExport(host, "sync", nil); err != nil {
		t.Fatal(err)
	}
	if text := app.pluginLog("example"); !strings.Contains(text, "Started sync\n") || !strings.HasSuffix(text, "Finished sync") {
		t.Fatalf("expected ordered plugin messages, got %q", text)
	}
	if got := app.pluginLog("unrelated"); got != "" {
		t.Fatalf("unrelated plugin received %q", got)
	}
	if got := app.Notices.takeShort(); got != "Example: Sync finished" {
		t.Fatalf("notification = %q", got)
	}
}

func TestManualServiceKeepsPluginNotification(t *testing.T) {
	app := serviceTestApp(t)
	host := newServiceHost(app)
	app.services = host
	host.sync([]serviceSpec{{id: "example", name: "Example", source: `
export function build(host) { host.service({handler: "sync"}); }
export async function sync() {
  host.notify("Synced 2 up");
}`}})
	app.applySettings(appsettings.RunPluginService("example", "sync"))
	var notice string
	waitForService(t, "manual sync notification", func() bool {
		run := app.Settings.PluginRun("example", "sync")
		notice = app.Notices.takeShort()
		return run != nil && !run.Running && notice != ""
	})
	if notice != "Example: Synced 2 up" {
		t.Fatalf("notification = %q, want the plugin's own message", notice)
	}
}

func TestHiddenRunsOneHeartbeatForWhileHiddenServices(t *testing.T) {
	app := serviceTestApp(t)
	app.pageElement()
	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{
		{Handler: "foreground", EveryMS: 20},
		{Handler: "sync", EveryMS: 20, WhileHidden: true},
		{Handler: "sync2", EveryMS: 20, WhileHidden: true},
	})
	host.heartbeatInterval = 20 * time.Millisecond
	app.services = host
	host.sync([]serviceSpec{{id: "batch", name: "Batch"}})
	waitForService(t, "a foreground tick", func() bool { return len(serviceCalls(fake, "foreground")) > 0 })
	waitForService(t, "a foreground sync tick", func() bool { return len(serviceCalls(fake, "sync")) > 0 })

	app.observeWindowHidden(true)
	time.Sleep(10 * time.Millisecond)
	foreground := len(serviceCalls(fake, "foreground"))
	syncs := len(serviceCalls(fake, "sync"))
	sync2s := len(serviceCalls(fake, "sync2"))
	waitForService(t, "a heartbeat batch", func() bool {
		return len(serviceCalls(fake, "sync")) > syncs && len(serviceCalls(fake, "sync2")) > sync2s
	})
	time.Sleep(50 * time.Millisecond)
	if got := len(serviceCalls(fake, "foreground")); got != foreground {
		t.Fatalf("foreground service ticked while hidden: %d then %d", foreground, got)
	}
	calls := serviceCalls(fake, "sync")
	req, _ := calls[len(calls)-1].req.(map[string]any)
	if hidden, _ := req["hidden"].(bool); !hidden {
		t.Fatalf("heartbeat request = %#v", req)
	}
	app.observeWindowHidden(false)
	host.sync(nil)
}

func TestHeartbeatSkipsAServiceStillInFlight(t *testing.T) {
	app := serviceTestApp(t)
	app.pageElement()
	gate := make(chan struct{})
	fake := &fakeServiceRuntime{has: map[string]bool{}, gate: gate}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{
		{Handler: "sync", EveryMS: 10000, WhileHidden: true},
	})
	host.heartbeatInterval = 10 * time.Millisecond
	app.services = host
	host.sync([]serviceSpec{{id: "slow", name: "Slow"}})

	app.observeWindowHidden(true)
	waitForService(t, "the first heartbeat", func() bool { return fake.startedCalls() > 0 })
	time.Sleep(50 * time.Millisecond)
	if got := fake.startedCalls(); got != 1 {
		t.Fatalf("%d heartbeat calls started while one was in flight", got)
	}
	app.observeWindowHidden(false)
	close(gate)
	host.sync(nil)
}

func TestShowingResumesForegroundWithOneCatchUp(t *testing.T) {
	app := serviceTestApp(t)
	app.pageElement()
	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, []jsplugin.ServiceDecl{{Handler: "tick", EveryMS: 100}})
	host.heartbeatInterval = 20 * time.Millisecond
	app.services = host
	host.sync([]serviceSpec{{id: "paused", name: "Paused"}})
	waitForService(t, "a tick", func() bool { return len(serviceCalls(fake, "tick")) > 0 })

	app.observeWindowHidden(true)
	time.Sleep(10 * time.Millisecond)
	before := len(serviceCalls(fake, "tick"))
	time.Sleep(150 * time.Millisecond)
	if got := len(serviceCalls(fake, "tick")); got != before {
		t.Fatalf("foreground ticked while hidden: %d then %d", before, got)
	}

	app.observeWindowHidden(false)
	waitForService(t, "the catch-up tick", func() bool { return len(serviceCalls(fake, "tick")) > before })
	if got := len(serviceCalls(fake, "tick")); got != before+1 {
		t.Fatalf("catch-up = %d calls, want one", got-before)
	}
	time.Sleep(20 * time.Millisecond)
	if got := len(serviceCalls(fake, "tick")); got != before+1 {
		t.Fatalf("ticks burst after show: %d", got-before)
	}
	host.sync(nil)
}

func TestVisibilityExportRunsOncePerTransition(t *testing.T) {
	app := serviceTestApp(t)
	fake := &fakeServiceRuntime{has: map[string]bool{"visibility": true}}
	host := fakeServiceHost(app, fake, nil)
	app.services = host
	host.sync([]serviceSpec{{id: "vis", name: "Vis"}})

	tester := ui.NewTester(app.View, 1260, 850)
	tester.Frame()
	tester.SetWindowHidden(true)
	tester.Frame()
	waitForService(t, "the hide call", func() bool { return len(serviceCalls(fake, "visibility")) == 1 })
	if req := serviceCalls(fake, "visibility")[0].req; req != true {
		t.Fatalf("hide call request = %#v", req)
	}
	tester.Frame()
	time.Sleep(10 * time.Millisecond)
	if got := len(serviceCalls(fake, "visibility")); got != 1 {
		t.Fatalf("visibility called %d times while hidden", got)
	}

	tester.SetWindowHidden(false)
	tester.Frame()
	waitForService(t, "the show call", func() bool { return len(serviceCalls(fake, "visibility")) == 2 })
	if req := serviceCalls(fake, "visibility")[1].req; req != false {
		t.Fatalf("show call request = %#v", req)
	}
}

func TestServiceStorageHandlesAuthorAnAgentEdit(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "Hello")
	session := activeSession(t, app)
	blockID := session.engine.Snapshot().Root().Slot(0).Child(0).ID()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	var stored func() []serviceSheet
	host := newServiceHost(app)
	host.newRuntime = func(spec serviceSpec, snapshot func() []serviceSheet, live func() bool) (serviceRuntime, error) {
		stored = snapshot
		return fake, nil
	}
	host.decls = func(jsplugin.Plugin) ([]jsplugin.ServiceDecl, error) { return nil, nil }
	app.services = host
	host.sync([]serviceSpec{{id: "handles-test", name: "Handles", storage: true}})

	fake.respond = func(export string, req any) (any, error) {
		if export != "media" {
			return nil, fmt.Errorf("export %q", export)
		}
		sheets := stored()
		if len(sheets) != 1 {
			return nil, fmt.Errorf("storage = %+v", sheets)
		}
		sheet := sheets[0]
		if sheet.Root == 0 || len(sheet.Blocks) != 1 {
			return nil, fmt.Errorf("handles = root %d blocks %+v", sheet.Root, sheet.Blocks)
		}
		block := sheet.Blocks[0]
		if block.Text != "Hello" {
			return nil, fmt.Errorf("block = %+v", block)
		}
		if want := jsplugin.Handle("handles-test", uint64(blockID)); block.Handle != want {
			return nil, fmt.Errorf("block handle = %d, want %d", block.Handle, want)
		}
		return map[string]any{
			"sheet": sheet.ID,
			"edits": []any{map[string]any{
				"op":    "editText",
				"at":    map[string]any{"node": block.Handle, "slot": 0},
				"from":  0,
				"to":    0,
				"items": []any{map[string]any{"text": "fromService"}},
			}},
		}, nil
	}

	el := app.pageElement()
	el.Editor.Effect(policy.Effect{Kind: policy.EffectMedia, Data: map[string]any{"plugin": "handles-test"}})
	waitForService(t, "the service edit", func() bool {
		return strings.Contains(session.engine.Snapshot().Root().Slot(0).Child(0).Text(), "fromService")
	})

	last := session.engine.Last()
	if last == nil {
		t.Fatal("no publication")
	}
	found := false
	for _, rec := range last.Records {
		if rec.Kind == doc.RecordTextInserted && rec.Text == "fromService" {
			found = true
			if rec.Origin.Class != doc.OriginAgent {
				t.Fatalf("insertion origin = %v, want OriginAgent", rec.Origin.Class)
			}
		}
	}
	if !found {
		t.Fatalf("no insertion of the service's edit in %+v", last.Records)
	}
}

func TestStorageSnapshotReportsTheSheets(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "Hello")
	session := activeSession(t, app)
	paragraph := session.engine.Snapshot().Root().Slot(0).Child(0).ID()
	el := app.pageElement()
	if !el.Editor.Do(vocab.Agent{Ops: []doc.Op{doc.SetNode{ID: paragraph, Kind: profile.Heading}}}, time.Now()) {
		t.Fatal("could not make the page a heading")
	}

	sheets := app.serviceSheetsFor("shape")
	if len(sheets) != 1 {
		t.Fatalf("sheets = %+v", sheets)
	}
	got := sheets[0]
	if got.ID != int64(session.key) {
		t.Fatalf("id = %d, want %d", got.ID, session.key)
	}
	if got.Title != "Hello" || got.Text != "Hello" {
		t.Fatalf("sheet = %+v", got)
	}
	if got.Root == 0 || len(got.Blocks) != 1 {
		t.Fatalf("handles = root %d blocks %+v", got.Root, got.Blocks)
	}
	if block := got.Blocks[0]; block.Text != "Hello" || block.Handle != jsplugin.Handle("shape", uint64(paragraph)) {
		t.Fatalf("block = %+v", block)
	}
	if got.UpdatedMs <= 0 {
		t.Fatalf("updatedMs = %d", got.UpdatedMs)
	}

	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "title", "text", "updatedMs", "root", "blocks"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("snapshot %s has no %q", raw, key)
		}
	}
	if len(fields) != 6 {
		t.Fatalf("snapshot %s has fields %v", raw, fields)
	}
}

func TestServiceDataStoreRoundTrip(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	service, err := plugins.New(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	app.Product.Plugins = service
	host := newServiceHost(app)

	src := `export async function roundtrip() {
		data.set("cursor", { rev: 7 });
		const back = data.get("cursor");
		const keys = data.keys();
		data.delete("cursor");
		return { rev: back && back.rev, keys, after: data.get("cursor") };
	}`
	rt, err := host.newRuntime(serviceSpec{id: "demo", name: "Demo", source: src}, func() []serviceSheet { return nil }, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	out, err := rt.Call(context.Background(), "roundtrip", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(out)
	var got struct {
		Rev   int64    `json:"rev"`
		Keys  []string `json:"keys"`
		After any      `json:"after"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Rev != 7 || len(got.Keys) != 1 || got.Keys[0] != "cursor" || got.After != nil {
		t.Fatalf("data round trip = %+v", got)
	}
	ds, err := service.Data("demo")
	if err != nil {
		t.Fatal(err)
	}
	if ds.Get("cursor") != nil {
		t.Fatal("delete should have persisted")
	}
}

// The vault globals exist only under the storage grant, and a write from a
// runtime the host no longer runs for is refused.
func TestServiceStorageDocumentsNeedGrantAndLiveRuntime(t *testing.T) {
	app := serviceTestApp(t)
	host := newServiceHost(app)
	probe := `export async function probe() {
		try {
			return [typeof storage.snapshot, typeof storage.read, typeof storage.write,
				typeof storage.create, typeof storage.delete];
		} catch (e) {
			return "absent";
		}
	}`
	plain, err := host.newRuntime(serviceSpec{id: "plain", name: "Plain", source: probe},
		func() []serviceSheet { return nil }, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	out, err := plain.Call(context.Background(), "probe", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	if got := string(raw); got != `"absent"` {
		t.Fatalf("ungranted storage = %s", got)
	}

	write := `export async function write() { storage.write(1, { version: 1 }); }`
	granted, err := host.newRuntime(serviceSpec{id: "sync", name: "Sync", source: write, storage: true},
		func() []serviceSheet { return nil }, func() bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	defer granted.Close()
	if _, err := granted.Call(context.Background(), "write", nil); err == nil || !strings.Contains(err.Error(), errServiceStale.Error()) {
		t.Fatalf("stale runtime write err = %v, want %v", err, errServiceStale)
	}
}

// A service proposes edits only while it holds the storage grant: without
// it the same result changes nothing.
func TestServiceEditsNeedTheStorageGrant(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "seed")
	session := activeSession(t, app)
	paragraph := session.engine.Snapshot().Root().Slot(0).Child(0).ID()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, nil)
	host.decode = func(string, doc.Reader, []jsplugin.Op) ([]doc.Op, error) {
		return []doc.Op{doc.EditText{
			At:    doc.SlotRef{Node: paragraph, Slot: 0},
			Items: []doc.Item{doc.TextItem("granted", nil)},
		}}, nil
	}
	app.services = host
	host.sync([]serviceSpec{{id: "demo", name: "Demo"}})
	result := map[string]any{
		"sheet": int64(session.key),
		"edits": []any{map[string]any{"op": "editText"}},
	}
	app.applyServiceResult(host, host.plugin("demo"), nil, result)
	text := func() string { return session.engine.Snapshot().Root().Slot(0).Child(0).Text() }
	if got := text(); got != "seed" {
		t.Fatalf("edits landed without the storage grant: %q", got)
	}

	host.sync([]serviceSpec{{id: "demo", name: "Demo", storage: true}})
	app.applyServiceResult(host, host.plugin("demo"), nil, result)
	if got := text(); got != "grantedseed" {
		t.Fatalf("edits from the granted plugin = %q", got)
	}
}

// A result belongs to the runtime that produced it: one from a plugin
// since replaced or disabled changes nothing.
func TestServiceEditsFromAStaleRuntimeAreDropped(t *testing.T) {
	app := serviceTestApp(t)
	typeIntoActivePage(t, app, "seed")
	session := activeSession(t, app)
	paragraph := session.engine.Snapshot().Root().Slot(0).Child(0).ID()

	fake := &fakeServiceRuntime{has: map[string]bool{}}
	host := fakeServiceHost(app, fake, nil)
	host.decode = func(string, doc.Reader, []jsplugin.Op) ([]doc.Op, error) {
		return []doc.Op{doc.EditText{
			At:    doc.SlotRef{Node: paragraph, Slot: 0},
			Items: []doc.Item{doc.TextItem("edit", nil)},
		}}, nil
	}
	app.services = host
	host.sync([]serviceSpec{{id: "demo", name: "Demo", source: "export function build() { return 1 }", storage: true}})
	replaced := host.plugin("demo")
	// A reload: the plugin's source changes, so its runtime is replaced.
	host.sync([]serviceSpec{{id: "demo", name: "Demo", source: "export function build() { return 2 }", storage: true}})
	if host.plugin("demo") == replaced {
		t.Fatal("the runtime was not replaced")
	}
	result := map[string]any{
		"sheet": int64(session.key),
		"edits": []any{map[string]any{"op": "editText"}},
	}
	text := func() string { return session.engine.Snapshot().Root().Slot(0).Child(0).Text() }
	app.applyServiceResult(host, replaced, nil, result)
	if got := text(); got != "seed" {
		t.Fatalf("a replaced runtime's edits landed: %q", got)
	}

	current := host.plugin("demo")
	app.applyServiceResult(host, current, nil, result)
	if got := text(); got != "editseed" {
		t.Fatalf("the current runtime's edits = %q", got)
	}

	// Disabled: even the runtime that was current is no longer the host's.
	host.sync(nil)
	app.applyServiceResult(host, current, nil, result)
	if got := text(); got != "editseed" {
		t.Fatalf("a disabled runtime's edits landed: %q", got)
	}
}
