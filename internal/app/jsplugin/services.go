package jsplugin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/webapi"

	"github.com/caelyreth/incipit/internal/editor/doc"
)

// The service runtime runs a plugin's async exports OUTSIDE the
// deterministic dispatch: a second moejs VM per plugin with an event
// loop and webapi fetch, reaching only the granted network hosts, on the
// real clock, under its own memory limit and call timeout. Dispatch
// stays sealed; a service's result enters the engine as data (an Agent
// intent or a suggestion), so a replay reproduces it without the network.
//
// Storage, when granted, arrives as host globals the window builds from
// the notebook: "storage" with snapshot() returning the sheets as JSON
// ({id, title, text, updatedMs} per sheet). A service proposes changes
// by returning {edits: [Op...]} in the wire protocol's op shapes; the
// window applies them as vocab.Agent with Class OriginAgent.

const (
	serviceMemoryLimit = 32 << 20
	serviceCallTimeout = 30 * time.Second
)

// ServiceRuntime is one plugin's service VM. One call runs at a time;
// calls are safe from any goroutine.
type ServiceRuntime struct {
	id string

	// mu serializes calls: one call's task runs on the loop at a time.
	mu sync.Mutex

	loop    *eventloop.Loop
	rt      *moejs.Runtime
	mod     *moejs.Module
	api     *webapi.API
	await   moejs.Value
	exports map[string]bool
	closed  bool
}

// NewServiceRuntime loads the plugin's module into a service VM. network
// is the granted host allowlist (empty: fetch is not installed); storage
// holds the host globals to install when storage is granted (nil: none).
func NewServiceRuntime(p Plugin, network []string, storage map[string]any) (*ServiceRuntime, error) {
	return newServiceRuntime(p, network, storage, nil)
}

// newServiceRuntime is NewServiceRuntime with the HTTP client fetch uses,
// for a host that supplies its own, as tests do.
func newServiceRuntime(p Plugin, network []string, storage map[string]any, client *http.Client) (*ServiceRuntime, error) {
	if p.ID == "" {
		return nil, errors.New("jsplugin: plugin has no id")
	}
	mod, err := moejs.Compile(p.ID+".js", p.Source)
	if err != nil {
		return nil, fmt.Errorf("jsplugin: %s: %w", p.ID, err)
	}
	r := &ServiceRuntime{
		id:      p.ID,
		rt:      moejs.NewRuntime(moejs.Options{MemoryLimit: serviceMemoryLimit}),
		mod:     mod,
		exports: map[string]bool{},
	}
	loop, err := eventloop.New(r.rt, eventloop.Options{
		OnError: func(err error) {
			log.Printf("jsplugin %s: service: %v", p.ID, err)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("jsplugin: service %s: %w", p.ID, err)
	}
	r.loop = loop
	await, err := moejs.CompileFunction("service-await.js", "p, ok, fail", "Promise.resolve(p).then(ok, fail);", moejs.FunctionOptions{})
	if err != nil {
		return nil, fmt.Errorf("jsplugin: service %s: %w", p.ID, err)
	}
	err = loop.Run(func(rt *moejs.Runtime) error {
		if len(network) > 0 {
			if client == nil {
				client = http.DefaultClient
			}
			api, err := webapi.Install(loop, webapi.Options{Client: client, Allow: serviceAllow(network)})
			if err != nil {
				return err
			}
			r.api = api
		}
		for name, v := range storage {
			if err := rt.SetGlobal(name, storageValue(rt, v)); err != nil {
				return fmt.Errorf("storage global %s: %w", name, err)
			}
		}
		fn, err := rt.RunScript(await)
		if err != nil {
			return err
		}
		r.await = fn
		if err := rt.Load(mod); err != nil {
			return err
		}
		// A top-level timer would keep the run alive; the loop owns it
		// from the next call on.
		loop.StopNoWait()
		return nil
	})
	if err != nil {
		if r.api != nil {
			r.api.Close()
		}
		loop.Terminate()
		return nil, fmt.Errorf("jsplugin: service %s: %w", p.ID, err)
	}
	for _, name := range mod.Exports() {
		r.exports[name] = true
	}
	return r, nil
}

// serviceAllow bounds service fetch to the granted hosts, over https.
func serviceAllow(network []string) func(*http.Request) error {
	return func(req *http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("jsplugin: service fetch allows https only, not %q", req.URL.Scheme)
		}
		host := req.URL.Hostname()
		if !HostCovered(host, network) {
			return fmt.Errorf("jsplugin: service fetch of %q is not allowed", host)
		}
		return nil
	}
}

// HostCovered reports whether a granted pattern reaches host: the exact
// name, "*.suffix" over exactly one more label, or "+.suffix" over any
// depth of subdomains. The install-time subset check reads it too, so a
// grant means the same thing at install and at fetch.
func HostCovered(host string, patterns []string) bool {
	if host == "" {
		return false
	}
	for _, pattern := range patterns {
		if pattern == host {
			return true
		}
	}
	if strings.ContainsAny(host, "*+") {
		return false
	}
	for _, pattern := range patterns {
		if suffix, ok := strings.CutPrefix(pattern, "*."); ok {
			label, rest, ok := strings.Cut(host, ".")
			if ok && label != "" && rest == suffix {
				return true
			}
		}
		if suffix, ok := strings.CutPrefix(pattern, "+."); ok {
			if strings.HasSuffix(host, "."+suffix) && len(host) > len(suffix)+1 {
				return true
			}
		}
	}
	return false
}

// Has reports whether the module exports the named function.
func (r *ServiceRuntime) Has(export string) bool { return r.exports[export] }

// startLoop starts the service loop if it is not running. It is called
// with mu held, so no other call posts to the loop meanwhile.
func (r *ServiceRuntime) startLoop() error {
	if err := r.loop.Start(); err != nil && !errors.Is(err, eventloop.ErrRunning) {
		return err
	}
	return nil
}

// Call runs an exported async function with a JSON-ready request and
// returns its JSON-ready result. The context cancels the call.
func (r *ServiceRuntime) Call(ctx context.Context, export string, req any) (any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, errors.New("jsplugin: service runtime is closed")
	}
	if !r.exports[export] {
		return nil, fmt.Errorf("jsplugin: service %s: no export %q", r.id, export)
	}
	hook, err := r.mod.Hook(export)
	if err != nil {
		return nil, fmt.Errorf("jsplugin: service %s: %s: %w", r.id, export, err)
	}
	timeout := serviceCallTimeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = time.Until(deadline)
	}
	if timeout <= 0 {
		timeout = serviceCallTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if r.api != nil {
		r.api.SetContext(ctx)
	}
	r.rt.ClearInterrupt()
	if err := r.startLoop(); err != nil {
		return nil, fmt.Errorf("jsplugin: service %s: %w", export, err)
	}

	type outcome struct {
		value any
		err   error
	}
	out := make(chan outcome, 1)
	var canceled atomic.Bool
	defer canceled.Store(true)
	settled := false
	settle := func(v any, err error) {
		if settled || canceled.Load() {
			return
		}
		settled = true
		out <- outcome{value: v, err: err}
	}
	posted := r.loop.RunOnLoop(func(rt *moejs.Runtime) {
		if canceled.Load() {
			return
		}
		rt.ResetAllocation()
		arg := moejs.Undefined()
		if req != nil {
			v, err := rt.FromGo(req)
			if err != nil {
				settle(nil, fmt.Errorf("jsplugin: service %s: request: %w", export, err))
				return
			}
			arg = v
		}
		ok := rt.Function("serviceSettle", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			v, err := rt.ToGo(moejs.Arg(args, 0))
			if err != nil {
				settle(nil, fmt.Errorf("jsplugin: service %s: result: %w", export, err))
			} else {
				settle(v, nil)
			}
			return moejs.Undefined(), nil
		})
		fail := rt.Function("serviceFail", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			settle(nil, serviceThrown(rt, export, moejs.Arg(args, 0)))
			return moejs.Undefined(), nil
		})
		res, err := rt.Call(hook, arg)
		if err != nil {
			settle(nil, fmt.Errorf("jsplugin: service %s: %w", export, err))
			return
		}
		if _, err := rt.CallFunction(r.await, moejs.Undefined(), res, ok, fail); err != nil {
			settle(nil, fmt.Errorf("jsplugin: service %s: %w", export, err))
		}
	})
	if !posted {
		return nil, errors.New("jsplugin: service runtime is closed")
	}

	select {
	case res := <-out:
		if res.err != nil && ctx.Err() != nil {
			return nil, fmt.Errorf("jsplugin: service %s: %w", export, ctx.Err())
		}
		return res.value, res.err
	case <-ctx.Done():
		canceled.Store(true)
		r.loop.Interrupt(context.Cause(ctx))
		r.loop.Stop()
		r.rt.ClearInterrupt()
		return nil, fmt.Errorf("jsplugin: service %s: %w", export, ctx.Err())
	}
}

// serviceThrown turns a rejected promise's reason into an error.
func serviceThrown(rt *moejs.Runtime, export string, v moejs.Value) error {
	exc := &moejs.Exception{Value: v}
	text := exc.Error()
	if stack := rt.StackTrace(exc); stack != "" {
		text = stack
	}
	if cause, err := rt.Get(v, "cause"); err == nil && !cause.IsUndefined() && !cause.IsNull() {
		if c := (&moejs.Exception{Value: cause}).Error(); c != "" {
			text += "; cause: " + c
		}
	}
	return fmt.Errorf("jsplugin: service %s: %s", export, text)
}

// Close stops the loop and frees the VM.
func (r *ServiceRuntime) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.api != nil {
		r.api.Close()
	}
	r.loop.Terminate()
	r.loop, r.rt, r.mod, r.api, r.await = nil, nil, nil, nil, moejs.Value{}
}

// ServiceDecls runs the module's build(host) once to collect its service
// declarations, for the host's background scheduler.
func ServiceDecls(p Plugin) ([]ServiceDecl, error) {
	if p.ID == "" {
		return nil, errors.New("jsplugin: plugin has no id")
	}
	b := newBridge(p)
	if err := b.collect(nil); err != nil {
		return nil, fmt.Errorf("jsplugin: %s: %w", p.ID, err)
	}
	for i, d := range b.decls.Services {
		if d.Handler == "" {
			return nil, fmt.Errorf("jsplugin: %s: service %d: no handler", p.ID, i)
		}
		if d.EveryMS < 0 {
			return nil, fmt.Errorf("jsplugin: %s: service %q: negative everyMs", p.ID, d.Handler)
		}
		if d.TimeoutMS < 0 {
			return nil, fmt.Errorf("jsplugin: %s: service %q: negative timeoutMs", p.ID, d.Handler)
		}
		if _, err := b.hook(d.Handler); err != nil {
			return nil, fmt.Errorf("jsplugin: %s: service %q: %w", p.ID, d.Handler, err)
		}
	}
	return b.decls.Services, nil
}

// DecodeOps converts wire ops to doc primitives in a plugin's id space,
// for the host applying a service's result as an Agent intent.
func DecodeOps(pluginID string, r doc.Reader, ops []Op) ([]doc.Op, error) {
	b := newBridge(Plugin{ID: pluginID})
	return b.opsOf(r, ops)
}

// Handle returns the plugin's stable handle for a document id, seeding
// the shared id space. The host uses it to put node handles into a
// plugin's storage snapshot, so a service can author node-addressed ops
// that DecodeOps translates back through the same space.
func Handle(pluginID string, id uint64) uint64 {
	return idspaceFor(pluginID).handle(doc.ID(id))
}

// storageValue adapts a host storage global for moejs: maps recurse, and
// a Go func leaf becomes a callable NativeFunc (a raw func is not
// callable in the VM). Arguments and results cross as JSON-ready values.
func storageValue(rt *moejs.Runtime, v any) any {
	if m, ok := v.(map[string]any); ok {
		out := make(map[string]any, len(m))
		for k, val := range m {
			out[k] = storageValue(rt, val)
		}
		return out
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Func {
		return v
	}
	fn := rv
	return moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		in := make([]reflect.Value, fn.Type().NumIn())
		for i := range in {
			a := r.ToGo(moejs.Arg(args, i))
			if a == nil {
				in[i] = reflect.Zero(fn.Type().In(i))
			} else {
				in[i] = reflect.ValueOf(a)
			}
		}
		var out []reflect.Value
		var callErr error
		func() {
			defer func() {
				if r := recover(); r != nil {
					callErr = fmt.Errorf("jsplugin: storage call %s: %v", fn.Type(), r)
				}
			}()
			out = fn.Call(in)
		}()
		if callErr != nil {
			return moejs.Undefined(), callErr
		}
		n := len(out)
		if n > 0 && fn.Type().Out(n-1) == errorType {
			if !out[n-1].IsNil() {
				return moejs.Undefined(), out[n-1].Interface().(error)
			}
			n--
		}
		if n == 0 {
			return moejs.Undefined(), nil
		}
		return r.FromGo(out[0].Interface())
	})
}

var errorType = reflect.TypeOf((*error)(nil)).Elem()
