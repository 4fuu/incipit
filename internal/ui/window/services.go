package window

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/library"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/caelyreth/incipit/locales"
)

// serviceRuntime is one plugin's async service VM, as jsplugin provides it.
type serviceRuntime interface {
	Has(export string) bool
	Call(ctx context.Context, export string, req any) (any, error)
	Close()
}

type serviceRuntimeAdapter struct{ rt *jsplugin.ServiceRuntime }

func (r serviceRuntimeAdapter) Has(export string) bool { return r.rt.Has(export) }

func (r serviceRuntimeAdapter) Call(ctx context.Context, export string, req any) (any, error) {
	return r.rt.Call(ctx, export, req)
}

func (r serviceRuntimeAdapter) Close() { r.rt.Close() }

// serviceSpec is what the host needs of an enabled plugin: its identity,
// its module, and the capabilities the user granted.
type serviceSpec struct {
	id       string
	name     string
	source   string
	network  []string
	storage  bool
	settings map[string]any
}

func (s serviceSpec) equal(other serviceSpec) bool {
	return s.id == other.id && s.name == other.name && s.source == other.source &&
		s.storage == other.storage && slices.Equal(s.network, other.network) &&
		reflect.DeepEqual(s.settings, other.settings)
}

// serviceHeartbeatInterval is how often hidden WhileHidden services run.
// One heartbeat for the whole host keeps background wakeups coarse. This
// is host policy, not a plugin choice; it could become a setting later.
const serviceHeartbeatInterval = 5 * time.Minute

// serviceBackgroundTimeout bounds one hidden heartbeat call, so a slow
// plugin cannot stall the batch for long.
const serviceBackgroundTimeout = 2 * time.Minute

// serviceDefaultTimeout is one foreground service call's budget when its
// declaration names none.
const serviceDefaultTimeout = 30 * time.Second

// serviceSheet is one sheet as storage.snapshot() reports it. Root and
// Blocks carry node handles in the calling plugin's id space, seeded by
// jsplugin.Handle, so a service can author ops DecodeOps translates.
type serviceSheet struct {
	ID        int64          `json:"id"`
	Title     string         `json:"title"`
	Text      string         `json:"text"`
	UpdatedMs int64          `json:"updatedMs"`
	Root      uint64         `json:"root"`
	Blocks    []serviceBlock `json:"blocks"`
}

type serviceBlock struct {
	Handle uint64 `json:"handle"`
	Text   string `json:"text"`
}

// serviceTicker is one scheduled handler in the foreground. While the
// window is hidden it records that it missed a tick; showing the window
// again fires one catch-up, coalescing any number of missed ticks.
type serviceTicker struct {
	handler     string
	everyMS     int64
	timeout     time.Duration
	whileHidden bool
	wake        chan struct{}

	mu     sync.Mutex
	missed bool
}

func (t *serviceTicker) setMissed() {
	t.mu.Lock()
	t.missed = true
	t.mu.Unlock()
}

// pause stops the foreground timer while the window is hidden, marking
// one catch-up tick for when it shows again.
func (t *serviceTicker) pause() {
	t.mu.Lock()
	t.missed = true
	t.mu.Unlock()
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// catchUp asks for one tick now if ticks were missed, coalescing any
// number of them.
func (t *serviceTicker) catchUp() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.missed {
		return
	}
	t.missed = false
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

func drainServiceWake(wake chan struct{}) {
	for {
		select {
		case <-wake:
		default:
			return
		}
	}
}

// serviceHost owns one runtime per enabled plugin. Runtimes are made on
// first use, share one call slot so a plugin runs one service at a time,
// and go when their plugin is disabled, removed or changes.
type serviceHost struct {
	app *AppState

	mu      sync.Mutex
	order   []string
	plugins map[string]*servicePlugin
	logs    map[string][]string
	closed  bool

	heartbeatInterval time.Duration
	heartbeatMu       sync.Mutex
	heartbeatCancel   context.CancelFunc
	heartbeatDone     chan struct{}

	newRuntime func(serviceSpec, func() []serviceSheet, func() bool) (serviceRuntime, error)
	decls      func(jsplugin.Plugin) ([]jsplugin.ServiceDecl, error)
	decode     func(string, doc.Reader, []jsplugin.Op) ([]doc.Op, error)
}

func newServiceHost(app *AppState) *serviceHost {
	host := &serviceHost{
		app:               app,
		plugins:           map[string]*servicePlugin{},
		logs:              map[string][]string{},
		heartbeatInterval: serviceHeartbeatInterval,
		decls:             jsplugin.ServiceDecls,
		decode:            jsplugin.DecodeOps,
	}
	host.newRuntime = func(spec serviceSpec, snapshot func() []serviceSheet, live func() bool) (serviceRuntime, error) {
		var storage map[string]any
		if spec.storage {
			// snapshot is this plugin's cache, built on the UI thread with
			// serviceSheetsFor(spec.id), so its handles match DecodeOps.
			storage = map[string]any{"storage": map[string]any{
				"snapshot": func() any { return snapshot() },
				"sheets":   func() any { return host.app.serviceSheets() },
				"read": func(id any) (any, error) {
					return host.app.serviceReadDoc(id)
				},
				"write": func(id any, document any) error {
					if !live() {
						return errServiceStale
					}
					return host.app.serviceWriteDoc(id, document)
				},
				"create": func(document any, title string) (any, error) {
					if !live() {
						return nil, errServiceStale
					}
					return host.app.serviceCreateDoc(document, title)
				},
				"delete": func(id any) error {
					if !live() {
						return errServiceStale
					}
					return host.app.serviceDeleteSheet(id)
				},
				"createText": func(title, text string) (any, error) {
					if !live() {
						return nil, errServiceStale
					}
					return host.app.serviceCreateText(title, text)
				},
				"writeText": func(id any, text string) error {
					if !live() {
						return errServiceStale
					}
					return host.app.serviceWriteText(id, text)
				},
			}}
		}
		if storage == nil {
			storage = map[string]any{}
		}
		var lastNotice time.Time
		storage["host"] = map[string]any{
			"notify": func(message string) {
				if !live() || strings.TrimSpace(message) == "" || time.Since(lastNotice) < 3*time.Second {
					return
				}
				lastNotice = time.Now()
				if p := host.plugin(spec.id); p != nil {
					p.noticeSeq.Add(1)
				}
				host.app.Notices.Notify(locales.PluginsNotification(spec.name, message))
			},
			"log": func(message string) {
				if live() && strings.TrimSpace(message) != "" {
					host.appendPluginLog(spec.id, message)
				}
			},
		}
		// Settings are the plugin's own option values, effective ones:
		// the person's choice or its default.
		storage["settings"] = spec.settings
		// Every plugin gets a private data store, no grant needed: it
		// reaches only its own area.
		if svc := host.app.Product.Plugins; svc != nil {
			if ds, err := svc.Data(spec.id); err == nil {
				if storage == nil {
					storage = map[string]any{}
				}
				storage["data"] = map[string]any{
					"get":    func(key string) any { return ds.Get(key) },
					"set":    func(key string, value any) error { return ds.Set(key, value) },
					"delete": func(key string) error { return ds.Delete(key) },
					"keys":   func() []string { return ds.Keys() },
				}
			}
		}
		rt, err := jsplugin.NewServiceRuntime(
			jsplugin.Plugin{ID: spec.id, Name: spec.name, Source: spec.source},
			spec.network, storage)
		if err != nil {
			return nil, err
		}
		return serviceRuntimeAdapter{rt: rt}, nil
	}
	return host
}

// servicePlugin is one enabled plugin's runtime and its scheduled work.
type servicePlugin struct {
	spec      serviceSpec
	ctx       context.Context
	cancel    context.CancelFunc
	closed    atomic.Bool
	noticeSeq atomic.Uint64

	call sync.Mutex
	rt   serviceRuntime

	manualMu   sync.Mutex
	manualRuns map[string]*settings.PluginServiceRun

	storageMu sync.Mutex
	storage   []serviceSheet

	tickMu  sync.Mutex
	tickers []*serviceTicker

	visMu      sync.Mutex
	visQueue   []bool
	visWake    chan struct{}
	visStarted bool
}

func (p *servicePlugin) setStorage(sheets []serviceSheet) {
	p.storageMu.Lock()
	p.storage = sheets
	p.storageMu.Unlock()
}

func (p *servicePlugin) storageSnapshot() []serviceSheet {
	p.storageMu.Lock()
	defer p.storageMu.Unlock()
	return p.storage
}

func (p *servicePlugin) tickersSnapshot() []*serviceTicker {
	p.tickMu.Lock()
	defer p.tickMu.Unlock()
	return append([]*serviceTicker(nil), p.tickers...)
}

// notifyVisibility queues one visibility call. A plugin's transitions
// run in order on their own goroutine, so a quick hide and show are seen
// as such by the module.
func (p *servicePlugin) notifyVisibility(host *serviceHost, hidden bool) {
	p.visMu.Lock()
	p.visQueue = append(p.visQueue, hidden)
	if !p.visStarted {
		p.visStarted = true
		go p.runVisibility(host)
	}
	p.visMu.Unlock()
	select {
	case p.visWake <- struct{}{}:
	default:
	}
}

func (p *servicePlugin) runVisibility(host *serviceHost) {
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-p.visWake:
		}
		for {
			p.visMu.Lock()
			if len(p.visQueue) == 0 {
				p.visMu.Unlock()
				break
			}
			hidden := p.visQueue[0]
			p.visQueue = p.visQueue[1:]
			p.visMu.Unlock()
			ok, err := p.has(host, "visibility")
			if err != nil || !ok {
				continue
			}
			if _, err := p.callExport(host, "visibility", hidden); err != nil && p.ctx.Err() == nil {
				log.Printf("plugin %s: visibility: %v", p.spec.id, err)
			}
		}
	}
}

var (
	errServiceClosed = errors.New("plugin service: closed")
	errServiceStale  = errors.New("plugin service: runtime is no longer live")
)

func (p *servicePlugin) runtime(host *serviceHost) (serviceRuntime, error) {
	if p.rt != nil {
		return p.rt, nil
	}
	rt, err := host.newRuntime(p.spec, p.storageSnapshot, func() bool {
		return !p.closed.Load() && host.plugin(p.spec.id) == p
	})
	if err != nil {
		return nil, err
	}
	if p.closed.Load() {
		rt.Close()
		return nil, errServiceClosed
	}
	p.rt = rt
	return rt, nil
}

// has reports whether the plugin exports a function, making its runtime on
// first use.
func (p *servicePlugin) has(host *serviceHost, export string) (bool, error) {
	p.call.Lock()
	defer p.call.Unlock()
	if p.closed.Load() {
		return false, errServiceClosed
	}
	rt, err := p.runtime(host)
	if err != nil {
		return false, err
	}
	return rt.Has(export), nil
}

func (p *servicePlugin) callExport(host *serviceHost, export string, req any) (any, error) {
	return p.callExportContext(p.ctx, host, export, req)
}

func (p *servicePlugin) callExportContext(ctx context.Context, host *serviceHost, export string, req any) (any, error) {
	p.call.Lock()
	defer p.call.Unlock()
	if p.closed.Load() {
		return nil, errServiceClosed
	}
	rt, err := p.runtime(host)
	if err != nil {
		return nil, err
	}
	return rt.Call(ctx, export, req)
}

// tick runs a scheduled call with the plugin's call slot held.
func (p *servicePlugin) tick(host *serviceHost, handler string, req any, timeout time.Duration) {
	defer p.call.Unlock()
	if p.closed.Load() {
		return
	}
	rt, err := p.runtime(host)
	if err != nil {
		log.Printf("plugin %s: service %s: %v", p.spec.id, handler, err)
		host.appendPluginLog(p.spec.id, locales.PluginsRunLog(handler, locales.PluginsServiceFailed(err.Error())))
		return
	}
	ctx, cancel := context.WithTimeout(p.ctx, timeout)
	defer cancel()
	res, err := rt.Call(ctx, handler, req)
	if err != nil {
		if p.ctx.Err() == nil {
			log.Printf("plugin %s: service %s: %v", p.spec.id, handler, err)
			host.appendPluginLog(p.spec.id, locales.PluginsRunLog(handler, locales.PluginsServiceFailed(err.Error())))
		}
		return
	}
	host.app.applyServiceResult(host, p, nil, res)
}

// beat runs one hidden heartbeat call, skipping the service when its
// previous call is still in flight. parent cancels it when the window
// shows again or the host closes.
func (p *servicePlugin) beat(host *serviceHost, parent context.Context, handler string, req any, timeout time.Duration) {
	if parent.Err() != nil {
		return
	}
	if !p.call.TryLock() {
		return
	}
	defer p.call.Unlock()
	if p.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(p.ctx, timeout)
	defer cancel()
	stop := context.AfterFunc(parent, cancel)
	defer stop()
	rt, err := p.runtime(host)
	if err != nil {
		log.Printf("plugin %s: service %s: %v", p.spec.id, handler, err)
		host.appendPluginLog(p.spec.id, locales.PluginsRunLog(handler, locales.PluginsServiceFailed(err.Error())))
		return
	}
	res, err := rt.Call(ctx, handler, req)
	if err != nil {
		if p.ctx.Err() == nil && ctx.Err() == nil {
			log.Printf("plugin %s: service %s: %v", p.spec.id, handler, err)
			host.appendPluginLog(p.spec.id, locales.PluginsRunLog(handler, locales.PluginsServiceFailed(err.Error())))
		}
		return
	}
	host.app.applyServiceResult(host, p, nil, res)
}

func (p *servicePlugin) close() {
	if !p.closed.CompareAndSwap(false, true) {
		return
	}
	p.cancel()
	p.call.Lock()
	defer p.call.Unlock()
	if p.rt != nil {
		p.rt.Close()
		p.rt = nil
	}
}

// sync makes the host's plugins match specs, closing the runtimes of
// plugins disabled, removed or changed, and scheduling the new ones.
func (h *serviceHost) sync(specs []serviceSpec) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	wanted := make(map[string]serviceSpec, len(specs))
	order := make([]string, 0, len(specs))
	for _, spec := range specs {
		if _, ok := wanted[spec.id]; !ok {
			order = append(order, spec.id)
		}
		wanted[spec.id] = spec
	}
	var closing, fresh []*servicePlugin
	for id, p := range h.plugins {
		spec, ok := wanted[id]
		if !ok || !spec.equal(p.spec) {
			closing = append(closing, p)
			delete(h.plugins, id)
		}
	}
	for _, id := range order {
		if _, ok := h.plugins[id]; ok {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		p := &servicePlugin{spec: wanted[id], ctx: ctx, cancel: cancel, visWake: make(chan struct{}, 1)}
		h.plugins[id] = p
		fresh = append(fresh, p)
	}
	h.order = order
	h.mu.Unlock()

	for _, p := range closing {
		p.close()
	}
	for _, p := range fresh {
		h.schedule(p)
	}
}

// schedule reads the plugin's service declarations once and starts a
// real-clock ticker for each scheduled handler.
func (h *serviceHost) schedule(p *servicePlugin) {
	decls, err := h.decls(jsplugin.Plugin{ID: p.spec.id, Name: p.spec.name, Source: p.spec.source})
	if err != nil {
		log.Printf("plugin %s: service declarations: %v", p.spec.id, err)
		return
	}
	for _, decl := range decls {
		if decl.EveryMS <= 0 || decl.Handler == "" {
			continue
		}
		timeout := serviceDefaultTimeout
		if decl.TimeoutMS > 0 {
			timeout = time.Duration(decl.TimeoutMS) * time.Millisecond
		}
		t := &serviceTicker{
			handler:     decl.Handler,
			everyMS:     decl.EveryMS,
			timeout:     timeout,
			whileHidden: decl.WhileHidden,
			wake:        make(chan struct{}, 1),
		}
		p.tickMu.Lock()
		p.tickers = append(p.tickers, t)
		p.tickMu.Unlock()
		go h.runTicker(p, t)
	}
}

func (h *serviceHost) runTicker(p *servicePlugin, t *serviceTicker) {
	interval := time.Duration(t.everyMS) * time.Millisecond
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-timer.C:
		case <-t.wake:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		t.mu.Lock()
		if h.app.windowHidden.Load() {
			t.missed = true
			t.mu.Unlock()
			// The timer stays stopped until the window shows again.
			continue
		}
		t.missed = false
		drainServiceWake(t.wake)
		t.mu.Unlock()
		// A catch-up is a full interval before the next regular tick, so
		// missed ticks never arrive as a burst.
		timer.Reset(interval)
		h.tick(p, t)
	}
}

// tick prepares a scheduled call on the UI thread, where the notebook is
// read, then runs it off the thread. A tick whose plugin is already busy
// is skipped and stays missed, to catch up later.
func (h *serviceHost) tick(p *servicePlugin, t *serviceTicker) {
	h.app.onUI(func() {
		if p.closed.Load() {
			return
		}
		if h.app.windowHidden.Load() {
			t.setMissed()
			return
		}
		if !p.call.TryLock() {
			t.setMissed()
			return
		}
		hidden := h.app.windowHidden.Load()
		if p.spec.storage {
			p.setStorage(h.app.serviceSheetsFor(p.spec.id))
		}
		// The request shape is the host's convention:
		// {"sheets": [notebook sheet ids], "hidden": bool}.
		req := map[string]any{"sheets": h.app.serviceSheetIDs(), "hidden": hidden}
		go p.tick(h, t.handler, req, t.timeout)
	})
}

// startHeartbeat runs the one coarse timer that batches WhileHidden
// services while the window is hidden.
func (h *serviceHost) startHeartbeat() {
	h.heartbeatMu.Lock()
	defer h.heartbeatMu.Unlock()
	if h.heartbeatCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	h.heartbeatCancel, h.heartbeatDone = cancel, done
	go func() {
		defer close(done)
		h.runHeartbeat(ctx)
	}()
}

func (h *serviceHost) stopHeartbeat() {
	h.heartbeatMu.Lock()
	cancel, done := h.heartbeatCancel, h.heartbeatDone
	h.heartbeatCancel, h.heartbeatDone = nil, nil
	h.heartbeatMu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (h *serviceHost) runHeartbeat(ctx context.Context) {
	interval := h.heartbeatInterval
	if interval <= 0 {
		interval = serviceHeartbeatInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.beat(ctx)
		}
	}
}

// beat calls every WhileHidden service once, one after another, with one
// request snapshot for the batch. A service still in a call is skipped.
func (h *serviceHost) beat(ctx context.Context) {
	type target struct {
		p *servicePlugin
		t *serviceTicker
	}
	plugins := h.pluginsSnapshot()
	var targets []target
	for _, p := range plugins {
		for _, t := range p.tickersSnapshot() {
			if t.whileHidden {
				targets = append(targets, target{p: p, t: t})
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	prepared := make(chan map[string]any, 1)
	h.app.onUI(func() {
		for _, p := range plugins {
			if p.spec.storage {
				p.setStorage(h.app.serviceSheetsFor(p.spec.id))
			}
		}
		prepared <- map[string]any{"sheets": h.app.serviceSheetIDs(), "hidden": true}
	})
	var req map[string]any
	select {
	case req = <-prepared:
	case <-ctx.Done():
		return
	}
	for _, target := range targets {
		if ctx.Err() != nil {
			return
		}
		timeout := min(target.t.timeout, serviceBackgroundTimeout)
		target.p.beat(h, ctx, target.t.handler, req, timeout)
	}
}

func (h *serviceHost) pluginsSnapshot() []*servicePlugin {
	h.mu.Lock()
	defer h.mu.Unlock()
	plugins := make([]*servicePlugin, 0, len(h.order))
	for _, id := range h.order {
		if p := h.plugins[id]; p != nil {
			plugins = append(plugins, p)
		}
	}
	return plugins
}

// visibility follows the window's hide and show: one heartbeat while
// hidden, foreground tickers again when shown, one catch-up tick each,
// and the module's visibility export once per transition.
func (h *serviceHost) visibility(hidden bool) {
	if hidden {
		h.startHeartbeat()
	} else {
		h.stopHeartbeat()
	}
	plugins := h.pluginsSnapshot()
	for _, p := range plugins {
		if p.spec.storage {
			p.setStorage(h.app.serviceSheetsFor(p.spec.id))
		}
		p.notifyVisibility(h, hidden)
		for _, t := range p.tickersSnapshot() {
			if hidden {
				t.pause()
			} else {
				t.catchUp()
			}
		}
	}
}

func (a *AppState) observeWindowHidden(hidden bool) {
	if a.windowHidden.Swap(hidden) == hidden {
		return
	}
	if a.services != nil {
		a.services.visibility(hidden)
	}
}

func (h *serviceHost) plugin(id string) *servicePlugin {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.plugins[id]
}

func (h *serviceHost) empty() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.plugins) == 0
}

// predictPlugin is the first enabled plugin, in id order, that exports
// predict.
func (h *serviceHost) predictPlugin() *servicePlugin {
	for _, p := range h.pluginsSnapshot() {
		ok, err := p.has(h, "predict")
		if err == nil && ok {
			return p
		}
	}
	return nil
}

func (h *serviceHost) close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	plugins := make([]*servicePlugin, 0, len(h.plugins))
	for _, p := range h.plugins {
		plugins = append(plugins, p)
	}
	h.plugins = map[string]*servicePlugin{}
	h.order = nil
	h.mu.Unlock()
	h.stopHeartbeat()
	for _, p := range plugins {
		p.close()
	}
}

// syncPluginServices brings the service runtimes in line with the enabled
// plugins.
func (a *AppState) syncPluginServices() {
	service := a.Product.Plugins
	if service == nil {
		a.closePluginServices()
		return
	}
	specs := a.serviceSpecs(service)
	if a.services == nil {
		if len(specs) == 0 {
			return
		}
		a.services = newServiceHost(a)
		if a.windowHidden.Load() {
			a.services.startHeartbeat()
		}
	}
	a.services.sync(specs)
}

func (a *AppState) pluginServiceRun(id, handler string) *settings.PluginServiceRun {
	if a.services == nil {
		return &settings.PluginServiceRun{Unavailable: true}
	}
	p := a.services.plugin(id)
	if p == nil || p.closed.Load() {
		return &settings.PluginServiceRun{Unavailable: true}
	}
	p.manualMu.Lock()
	defer p.manualMu.Unlock()
	return p.manualRuns[handler]
}

// runPluginService runs one declared service now, from its panel.
func (a *AppState) runPluginService(id, handler string) {
	host := a.services
	if host == nil || handler == "" {
		return
	}
	p := host.plugin(id)
	if p == nil || p.closed.Load() {
		return
	}
	p.manualMu.Lock()
	if run := p.manualRuns[handler]; run != nil && run.Running {
		p.manualMu.Unlock()
		return
	}
	if p.manualRuns == nil {
		p.manualRuns = make(map[string]*settings.PluginServiceRun)
	}
	p.manualRuns[handler] = &settings.PluginServiceRun{Running: true}
	p.manualMu.Unlock()
	a.redraw()
	if p.spec.storage {
		p.setStorage(a.serviceSheetsFor(id))
	}
	req := map[string]any{"sheets": a.serviceSheetIDs(), "hidden": a.windowHidden.Load(), "manual": true}
	noticeSeq := p.noticeSeq.Load()
	timeout := 5 * time.Minute
	for _, t := range p.tickersSnapshot() {
		if t.handler == handler && t.timeout > timeout {
			timeout = t.timeout
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, timeout)
		defer cancel()
		_, err := p.callExportContext(ctx, host, handler, req)
		if p.ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("plugin %s: service %s: %v", id, handler, err)
		}
		a.onUI(func() {
			if p.closed.Load() || host.plugin(id) != p {
				return
			}
			p.manualMu.Lock()
			p.manualRuns[handler] = &settings.PluginServiceRun{Err: err}
			p.manualMu.Unlock()
			status := locales.PluginsServiceSucceeded()
			detail := status
			if err != nil {
				status, detail = locales.PluginsServiceRunFailed(), locales.PluginsServiceFailed(err.Error())
			}
			host.appendPluginLog(id, locales.PluginsRunLog(handler, detail))
			if p.noticeSeq.Load() == noticeSeq {
				a.Notices.Notify(locales.PluginsNotification(p.spec.name, status))
			}
		})
	}()
}

func (a *AppState) closePluginServices() {
	if a.services == nil {
		return
	}
	a.services.close()
	a.services = nil
}

func (a *AppState) serviceSpecs(service plugins.Service) []serviceSpec {
	if !service.Config().Enabled {
		return nil
	}
	installed := service.List()
	specs := make([]serviceSpec, 0, len(installed))
	for _, inst := range installed {
		if !inst.Enabled || inst.Manifest.LanguagePack {
			continue
		}
		source, err := pluginEntrySource(inst)
		if err != nil {
			log.Printf("plugin %s: service source: %v", inst.Manifest.ID, err)
			continue
		}
		specs = append(specs, serviceSpec{
			id:       inst.Manifest.ID,
			name:     inst.Manifest.Name,
			source:   string(source),
			network:  slices.Clone(inst.Granted.Network),
			storage:  inst.Granted.Storage,
			settings: a.pluginSettings(inst.Manifest.ID),
		})
	}
	return specs
}

// pluginSettings are a plugin policy's effective option values, by the
// option id the module declares.
func (a *AppState) pluginSettings(id string) map[string]any {
	out := map[string]any{}
	if a == nil || a.Product.Program == nil {
		return out
	}
	policyID := "js." + id
	prefix := policyID + "."
	for _, info := range a.Product.Program.Catalog().Policies {
		if info.ID != policyID {
			continue
		}
		for _, option := range info.Options {
			if !strings.HasPrefix(option.Key, prefix) {
				continue
			}
			key := strings.TrimPrefix(option.Key, prefix)
			if key == "enabled" {
				continue
			}
			if value, ok := a.Product.Policy[option.Key]; ok {
				out[key] = value
			} else {
				out[key] = option.Default
			}
		}
	}
	return out
}

func pluginEntrySource(inst plugins.Installed) ([]byte, error) {
	entry := filepath.Clean(inst.Manifest.Entry)
	if entry == "." || entry == ".." || filepath.IsAbs(entry) ||
		strings.HasPrefix(entry, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("entry %q is outside the plugin", inst.Manifest.Entry)
	}
	return os.ReadFile(filepath.Join(inst.Dir, entry))
}

// serviceSheetsFor is storage.snapshot() for one plugin: the notebook's
// live sheets, with the root and every block addressed by handles in that
// plugin's id space.
func (a *AppState) serviceSheetsFor(pluginID string) []serviceSheet {
	if a == nil || a.library == nil {
		return nil
	}
	handle := func(id doc.ID) uint64 { return jsplugin.Handle(pluginID, uint64(id)) }
	sheets := a.library.Live()
	sessions := a.sessionsBySheet()
	out := make([]serviceSheet, 0, len(sheets))
	for _, sheet := range sheets {
		session, ok := sessions[sheet.ID]
		if !ok {
			continue
		}
		item := serviceSheet{
			ID:        int64(sheet.ID),
			Title:     session.summary.Title,
			UpdatedMs: sheet.Updated.UnixMilli(),
		}
		if snap := session.text(); snap != nil {
			item.Text = snapshotText(snap)
			item.Title = storage.Summarize(snap.Root()).Title
			if snap.Root() != nil {
				item.Root = handle(snap.Root().ID())
				item.Blocks = serviceBlocks(snap, handle)
			}
		}
		out = append(out, item)
	}
	return out
}

func serviceBlocks(snap *doc.Snapshot, handle func(doc.ID) uint64) []serviceBlock {
	root := snap.Root()
	var blocks []serviceBlock
	root.Walk(func(n *doc.Node) bool {
		if n == root {
			return true
		}
		spec, ok := profile.Schema().Kind(n.Kind())
		if !ok || spec.Placement != doc.PlaceBlock {
			return true
		}
		blocks = append(blocks, serviceBlock{Handle: handle(n.ID()), Text: n.Text()})
		return true
	})
	return blocks
}

func (a *AppState) serviceSheetIDs() []int64 {
	if a == nil || a.library == nil {
		return nil
	}
	sheets := a.library.Live()
	ids := make([]int64, len(sheets))
	for i, sheet := range sheets {
		ids[i] = int64(sheet.ID)
	}
	return ids
}

func snapshotText(snap *doc.Snapshot) string {
	if snap == nil || snap.Root() == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*doc.Node)
	walk = func(n *doc.Node) {
		if profile.Schema().IsTextBlock(n.Kind()) {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(n.Text())
		}
		for _, slot := range n.Slots() {
			if slot.IsInline() {
				continue
			}
			for _, child := range slot.Children() {
				walk(child)
			}
		}
	}
	walk(snap.Root())
	return b.String()
}

func serviceEffectName(kind policy.EffectKind) (string, bool) {
	switch kind {
	case policy.EffectMedia:
		return "media", true
	case policy.EffectLookUp:
		return "lookUp", true
	case policy.EffectLearnWord:
		return "learnWord", true
	case policy.EffectPredict:
		return "predict", true
	}
	return "", false
}

// runPluginEffect routes an effect stamped with a plugin id to that
// plugin's service, and reports whether it took it.
func (a *AppState) runPluginEffect(session *sheetSession, fx policy.Effect) bool {
	data, ok := fx.Data.(map[string]any)
	if !ok {
		return false
	}
	id, _ := data["plugin"].(string)
	if id == "" {
		return false
	}
	export, ok := serviceEffectName(fx.Kind)
	if !ok {
		return false
	}
	host := a.services
	if host == nil {
		return false
	}
	p := host.plugin(id)
	if p == nil {
		return false
	}
	if p.spec.storage {
		p.setStorage(a.serviceSheetsFor(id))
	}
	go func() {
		res, err := p.callExport(host, export, data)
		if err != nil {
			return
		}
		a.applyServiceResult(host, p, session, res)
	}()
	return true
}

// predictText asks the plugins which export predict, falling back to the
// host's checker when none does. The answer arrives through cb.
func (a *AppState) predictText(text string, at int, cb func(string), fallback func(string, int, func(string))) {
	host := a.services
	if host == nil || host.empty() {
		fallback(text, at, cb)
		return
	}
	go func() {
		p := host.predictPlugin()
		if p == nil {
			fallback(text, at, cb)
			return
		}
		if p.spec.storage {
			a.refreshServiceStorage(p)
		}
		res, err := p.callExport(host, "predict", map[string]any{"text": text, "at": at})
		if err != nil {
			fallback(text, at, cb)
			return
		}
		var out struct {
			Text string `json:"text"`
		}
		if !decodeServiceResult(res, &out) {
			fallback(text, at, cb)
			return
		}
		cb(out.Text)
	}()
}

type serviceEditResult struct {
	Sheet *int64        `json:"sheet,omitempty"`
	Edits []jsplugin.Op `json:"edits,omitempty"`
}

// refreshServiceStorage builds a plugin's storage snapshot on the UI
// thread, where the notebook is read, for calls that start elsewhere.
func (a *AppState) refreshServiceStorage(p *servicePlugin) bool {
	if p == nil || !p.spec.storage {
		return true
	}
	if a.closing.Load() {
		return false
	}
	done := make(chan struct{}, 1)
	a.onUI(func() {
		p.setStorage(a.serviceSheetsFor(p.spec.id))
		done <- struct{}{}
	})
	select {
	case <-done:
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

func (a *AppState) applyServiceResult(host *serviceHost, p *servicePlugin, fallback *sheetSession, res any) {
	if res == nil || p == nil {
		return
	}
	var out serviceEditResult
	if !decodeServiceResult(res, &out) || len(out.Edits) == 0 {
		return
	}
	id := p.spec.id
	a.onUI(func() {
		// A plugin changes the notebook only while it holds the storage
		// grant and is the runtime the host runs for it now: a result
		// from one since disabled, replaced or reloaded is stale.
		if !host.resultLive(p) {
			log.Printf("plugin %s: dropped edits from a runtime no longer live", id)
			return
		}
		session := fallback
		if session != nil {
			if current, ok := a.sessions[session.page]; !ok || current != session {
				session = nil
			}
		}
		if out.Sheet != nil {
			target, ok := a.sessionFor(library.SheetID(*out.Sheet))
			if !ok {
				return
			}
			session = target
		}
		if session == nil {
			return
		}
		a.applyServiceEdits(host, id, session, out.Edits)
	})
}

// resultLive reports whether p is still the runtime the host runs for its
// plugin, granted the storage that lets it propose edits. A result from a
// runtime since disabled, replaced or reloaded changes nothing.
func (h *serviceHost) resultLive(p *servicePlugin) bool {
	if p == nil || p.closed.Load() || !p.spec.storage {
		return false
	}
	return h.plugin(p.spec.id) == p
}

func (a *AppState) applyServiceEdits(host *serviceHost, id string, session *sheetSession, wire []jsplugin.Op) {
	engine, err := a.sessionEngine(session)
	if err != nil {
		log.Printf("plugin %s: opening page %d: %v", id, session.key, err)
		return
	}
	ops, err := host.decode(id, engine.Snapshot(), wire)
	if err != nil {
		log.Printf("plugin %s: edits: %v", id, err)
		return
	}
	if len(ops) == 0 {
		return
	}
	// A view of its own keeps the edit independent of where the writer's
	// caret stands, whatever selection the page shows.
	a.nextView++
	view := a.nextView
	engine.OpenView(view)
	defer engine.CloseView(view)
	if _, err := engine.Do(view, vocab.Input{
		Intent: vocab.Agent{Ops: ops},
		At:     time.Now(),
		Class:  doc.OriginAgent,
	}); err != nil {
		log.Printf("plugin %s: applying edits: %v", id, err)
	}
}

func decodeServiceResult(res any, into any) bool {
	raw, err := json.Marshal(res)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, into) == nil
}
