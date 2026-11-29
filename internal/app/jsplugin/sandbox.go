// Package jsplugin runs JavaScript plugins as editor policies. A plugin
// is an ES module whose build(host) declares what a policy.Define build
// declares; the bridge registers one policy per plugin, and dispatch
// calls the module's exported handlers through a moejs sandbox.
//
// The sandbox has no IO: a plugin reaches only the host functions the
// bridge installs, and every call runs under a memory limit and a
// timeout it cannot catch. Time is host-supplied, so a replay of the
// intent log replays the plugin identically.
package jsplugin

import (
	"context"
	"fmt"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
)

// API is the bridge protocol version a plugin's manifest declares.
const API = 1

const memoryLimit = 16 << 20

// callTimeout bounds one call and the module initialization that precedes
// it. A variable so tests can shrink it.
var callTimeout = 2 * time.Second

// bootstrap pins every clock read to the host function __clockNow and
// seeds Math.random, so plugin code is deterministic across runs.
//
// The patch replaces the global Date with a plain-function wrapper and
// reassigns Date.prototype.constructor: a subclass would leave the real
// constructor reachable through Object.getPrototypeOf(Date), and
// Intl.DateTimeFormat's default argument reads the clock inside the
// engine, so both format methods are pinned too.
//
// TODO(MoeForge/moejs#17): drop this whole patch for a native host clock
// option once moejs ships one; keep MutableIntrinsics only until then.
const bootstrap = `(function () {
	const RealDate = Date;
	function FrozenDate(...a) {
		const d = a.length ? new RealDate(...a) : new RealDate(__clockNow());
		return new.target ? d : d.toString();
	}
	FrozenDate.prototype = RealDate.prototype;
	RealDate.prototype.constructor = FrozenDate;
	FrozenDate.now = () => __clockNow();
	FrozenDate.parse = RealDate.parse;
	FrozenDate.UTC = RealDate.UTC;
	globalThis.Date = FrozenDate;

	if (globalThis.Intl && Intl.DateTimeFormat) {
		const p = Intl.DateTimeFormat.prototype;
		const d = Object.getOwnPropertyDescriptor(p, "format");
		Object.defineProperty(p, "format", { ...d,
			get() { const f = d.get.call(this); return (x) => f(x === undefined ? __clockNow() : x); } });
		const ftp = p.formatToParts;
		p.formatToParts = function (x) { return ftp.call(this, x === undefined ? __clockNow() : x); };
	}
	let s = 42;
	Math.random = () => (s = (s * 1664525 + 1013904223) >>> 0) / 2**32;
})();`

// Sandbox is one plugin's VM: its module, the host functions installed
// on it, and the clock every call reads. One goroutine uses it at a time.
type Sandbox struct {
	rt    *moejs.Runtime
	mod   *moejs.Module
	nowMS int64
}

// NewSandbox compiles source as the plugin's module and loads it into a
// fresh VM with the bootstrap and the clock installed. Host functions
// must be set with SetGlobal before NewSandbox runs the module. Compiling
// and evaluating the module share the call timeout, so a module that
// never finishes its top level fails initialization instead of blocking
// startup.
func NewSandbox(name, source string, globals map[string]any) (*Sandbox, error) {
	s := &Sandbox{rt: moejs.NewRuntime(moejs.Options{
		MutableIntrinsics: true,
		TimeZone:          time.UTC,
		MemoryLimit:       memoryLimit,
	})}
	clock := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return engine.NumberValue(float64(s.nowMS)), nil
	})
	if err := s.rt.SetGlobal("__clockNow", clock); err != nil {
		return nil, fmt.Errorf("jsplugin: initializing %s: %w", name, err)
	}
	for global, v := range globals {
		if err := s.rt.SetGlobal(global, v); err != nil {
			return nil, fmt.Errorf("jsplugin: initializing %s: %w", name, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()

	script, err := moejs.CompileScriptWith("bootstrap.js", bootstrap, moejs.CompileOptions{Context: ctx})
	if err != nil {
		return nil, fmt.Errorf("jsplugin: initializing %s: bootstrap: %w", name, err)
	}
	if err := s.rt.RunContext(ctx, func(rt *moejs.Runtime) error {
		_, err := rt.RunScript(script)
		return err
	}); err != nil {
		return nil, fmt.Errorf("jsplugin: initializing %s: bootstrap: %w", name, err)
	}
	mod, err := moejs.CompileWith(name, source, moejs.CompileOptions{Context: ctx})
	if err != nil {
		return nil, fmt.Errorf("jsplugin: initializing %s: %w", name, err)
	}
	if err := s.rt.RunContext(ctx, func(rt *moejs.Runtime) error {
		return rt.Load(mod)
	}); err != nil {
		return nil, fmt.Errorf("jsplugin: initializing %s: %w", name, err)
	}
	s.mod = mod
	return s, nil
}

// SetNow sets the time the sandbox's clock reads, in milliseconds. The
// bridge sets it from the intent's explicit time before every call.
func (s *Sandbox) SetNow(ms int64) { s.nowMS = ms }

// Hook looks up an exported function once; the lookup is reused per call.
func (s *Sandbox) Hook(export string) (moejs.Hook, error) { return s.mod.Hook(export) }

// Call runs an exported function under the call timeout. Arguments and
// results cross as JSON-ready Go values (maps, slices, scalars).
func (s *Sandbox) Call(h moejs.Hook, args ...any) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var out any
	err := s.rt.RunContext(ctx, func(rt *moejs.Runtime) error {
		vals := make([]moejs.Value, len(args))
		for i, a := range args {
			v, err := rt.FromGo(a)
			if err != nil {
				return err
			}
			vals[i] = v
		}
		res, err := rt.Call(h, vals...)
		if err != nil {
			return err
		}
		out, err = rt.ToGo(res)
		return err
	})
	return out, err
}

// RT exposes the runtime for host functions the bridge installs. It
// must not be used to weaken the bootstrap or the limits.
func (s *Sandbox) RT() *moejs.Runtime { return s.rt }
