package jsplugin

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

func define(p Plugin) (*policy.Policy, error) {
	if p.ID == "" {
		return nil, errors.New("jsplugin: plugin has no id")
	}
	if _, err := moejs.Compile(p.ID+".js", p.Source); err != nil {
		return nil, fmt.Errorf("jsplugin: %s: %w", p.ID, err)
	}
	var settings []policy.Setting
	if p.Name != "" {
		settings = append(settings, policy.Label(p.Name))
	}
	return policy.Define("js."+p.ID, func(pol *policy.P) { b := newBridge(p); b.build(pol) }, settings...), nil
}

// modeValue is a plugin's view mode. policy.Modes requires a comparable
// value and JSON objects are not, so the bridge keeps the JSON text.
type modeValue struct{ JSON string }

// bridge is one Compile's sandbox and the declarations build(host) made.
type bridge struct {
	plugin   Plugin
	policyID string
	sb       *Sandbox
	// mu serialises calls: one sandbox runs one handler at a time, and
	// programs are shared by views.
	mu sync.Mutex
	// errs are declaration errors found while build(host) ran.
	errs []error
	// sealed closes the host once build(host) returns: later declarations
	// would change a policy that is already compiled.
	sealed bool

	decls Decls

	options map[string]bool
	facts   map[string]*policy.FactKind[any]
	factIDs map[policy.FactID]string
	// factOrder keeps the facts' declaration order for Ctx.Facts.
	factOrder []*policy.FactKind[any]

	// annos are the annotation kinds the plugin declared, and annoIDs the
	// handles their annotations cross as.
	annos   map[string]policy.AnnotationKind
	annoIDs *idspace

	hooks map[string]moejs.Hook
	ids   *idspace
}

func newBridge(p Plugin) *bridge {
	return &bridge{
		plugin:   p,
		policyID: "js." + p.ID,
		options:  map[string]bool{},
		facts:    map[string]*policy.FactKind[any]{},
		factIDs:  map[policy.FactID]string{},
		annos:    map[string]policy.AnnotationKind{},
		annoIDs:  idspaceFor(p.ID + "#annotations"),
		hooks:    map[string]moejs.Hook{},
		ids:      idspaceFor(p.ID),
	}
}

func (b *bridge) build(p *policy.P) {
	if err := b.collect(p); err != nil {
		p.Fail("plugin %s: %v", b.plugin.ID, err)
		return
	}
	b.register(p)
}

// collect creates the sandbox and runs build(host), recording what it
// declares. p is nil when the declarations are collected outside a policy
// compile; options then read their declared defaults.
func (b *bridge) collect(p *policy.P) error {
	host := b.host(p)
	sb, err := NewSandbox(b.plugin.ID+".js", b.plugin.Source, map[string]any{"host": host})
	if err != nil {
		return err
	}
	b.sb = sb
	sb.SetNow(0)
	hook, err := sb.Hook("build")
	if err != nil {
		return fmt.Errorf("build is not exported: %w", err)
	}
	if _, err := sb.Call(hook, host); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	b.sealed = true
	return nil
}

// native makes a host function that converts its result to a JS value.
func (b *bridge) native(fn func([]moejs.Value) (any, error)) moejs.NativeFunc {
	return func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		switch {
		case b.sb == nil:
			return moejs.Undefined(), errors.New("jsplugin: the host is not ready")
		case b.sealed:
			return moejs.Undefined(), errors.New("jsplugin: declarations are closed")
		}
		v, err := fn(args)
		if err != nil {
			return moejs.Undefined(), err
		}
		if v == nil {
			return moejs.Undefined(), nil
		}
		return b.sb.RT().FromGo(v)
	}
}

func (b *bridge) arg(args []moejs.Value, i int, into any) error {
	if b.sb == nil {
		return errors.New("jsplugin: the host is not ready")
	}
	if i >= len(args) || args[i].IsUndefined() || args[i].IsNull() {
		return nil
	}
	v, err := b.sb.RT().ToGo(args[i])
	if err != nil {
		return err
	}
	return decodeJSON(v, into)
}

// host is the object build(host) declares through: one function per
// policy.P surface.
func (b *bridge) host(p *policy.P) map[string]any {
	return map[string]any{
		"option": b.native(func(args []moejs.Value) (any, error) {
			var d OptionDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.option: %w", err)
			}
			b.decls.Options = append(b.decls.Options, d)
			v, err := b.addOption(p, d)
			if err != nil {
				b.errs = append(b.errs, fmt.Errorf("option %q: %w", d.ID, err))
				return nil, nil
			}
			return v, nil
		}),
		"facts": b.native(func(args []moejs.Value) (any, error) {
			var d FactDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.facts: %w", err)
			}
			b.decls.Facts = append(b.decls.Facts, d)
			return d.Name, nil
		}),
		"analyze": b.native(func(args []moejs.Value) (any, error) {
			var d AnalyzerDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.analyze: %w", err)
			}
			b.decls.Analyzers = append(b.decls.Analyzers, d)
			return nil, nil
		}),
		"on": b.native(func(args []moejs.Value) (any, error) {
			var d RuleDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.on: %w", err)
			}
			b.decls.Rules = append(b.decls.Rules, d)
			return nil, nil
		}),
		"rewrite": b.native(func(args []moejs.Value) (any, error) {
			var d RewriteDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.rewrite: %w", err)
			}
			b.decls.Rewrites = append(b.decls.Rewrites, d)
			return nil, nil
		}),
		"observe": b.native(func(args []moejs.Value) (any, error) {
			var d ObserverDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.observe: %w", err)
			}
			b.decls.Observers = append(b.decls.Observers, d)
			return nil, nil
		}),
		"command": b.native(func(args []moejs.Value) (any, error) {
			var d CommandDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.command: %w", err)
			}
			b.decls.Commands = append(b.decls.Commands, d)
			return nil, nil
		}),
		"showcase": b.native(func(args []moejs.Value) (any, error) {
			var d ShowcaseDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.showcase: %w", err)
			}
			b.decls.Showcase = &d
			return nil, nil
		}),
		"paint": b.native(func(args []moejs.Value) (any, error) {
			var d PaintDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.paint: %w", err)
			}
			b.decls.Paints = append(b.decls.Paints, d)
			return nil, nil
		}),
		"guide": b.native(func(args []moejs.Value) (any, error) {
			var id string
			if err := b.arg(args, 0, &id); err != nil {
				return nil, fmt.Errorf("host.guide: %w", err)
			}
			b.decls.Guides = append(b.decls.Guides, id)
			return nil, nil
		}),
		"annotation": b.native(func(args []moejs.Value) (any, error) {
			var d AnnotationDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.annotation: %w", err)
			}
			b.decls.Annotations = append(b.decls.Annotations, d)
			return d.Name, nil
		}),
		"service": b.native(func(args []moejs.Value) (any, error) {
			var d ServiceDecl
			if err := b.arg(args, 0, &d); err != nil {
				return nil, fmt.Errorf("host.service: %w", err)
			}
			d.Label = b.label(d.Label)
			b.decls.Services = append(b.decls.Services, d)
			return nil, nil
		}),
	}
}

// --- options -------------------------------------------------------------

// label namespaces a label, description or choice-label key the plugin
// declared with the policy's id, so the host's phrases overlay resolves it.
// A plugin declares short keys such as "title".
func (b *bridge) label(key string) string {
	if key == "" {
		return ""
	}
	return b.policyID + "." + key
}

func (b *bridge) addOption(p *policy.P, d OptionDecl) (any, error) {
	if d.ID == "" {
		return nil, errors.New("no id")
	}
	if b.options[d.ID] {
		return nil, errors.New("declared twice")
	}
	b.options[d.ID] = true
	var settings []policy.Setting
	if d.Label != "" {
		settings = append(settings, policy.Label(b.label(d.Label)))
	}
	if d.Description != "" {
		settings = append(settings, policy.Description(b.label(d.Description)))
	}
	if d.Group != "" {
		settings = append(settings, policy.Group(d.Group))
	}
	if d.Secret {
		settings = append(settings, policy.Secret())
	}
	switch d.Kind {
	case "bool":
		def, ok := d.Default.(bool)
		if !ok {
			return nil, fmt.Errorf("default is %T, not a bool", d.Default)
		}
		if p == nil {
			return def, nil
		}
		return policy.Get(p, policy.Bool(d.ID, def, settings...)), nil
	case "int":
		def, ok := intValue(d.Default)
		if !ok {
			return nil, errors.New("default is not an integer")
		}
		if d.Min > d.Max {
			return nil, fmt.Errorf("min %d is above max %d", d.Min, d.Max)
		}
		if def < d.Min || def > d.Max {
			return nil, fmt.Errorf("default %d is outside [%d, %d]", def, d.Min, d.Max)
		}
		if p == nil {
			return def, nil
		}
		return policy.Get(p, policy.Int(d.ID, def, d.Min, d.Max, settings...)), nil
	case "text":
		def, ok := d.Default.(string)
		if !ok {
			return nil, fmt.Errorf("default is %T, not a string", d.Default)
		}
		if p == nil {
			return def, nil
		}
		return policy.Get(p, policy.Text(d.ID, def, settings...)), nil
	case "enum":
		return b.addEnum(p, d, settings)
	case "list":
		return b.addList(p, d, settings)
	}
	return nil, fmt.Errorf("unknown kind %q", d.Kind)
}

func (b *bridge) addEnum(p *policy.P, d OptionDecl, settings []policy.Setting) (any, error) {
	if len(d.Choices) == 0 {
		return nil, errors.New("an enum needs choices")
	}
	allStrings, allInts := true, true
	for _, c := range d.Choices {
		if _, ok := c.Value.(string); !ok {
			allStrings = false
		}
		if _, ok := intValue(c.Value); !ok {
			allInts = false
		}
	}
	switch {
	case allStrings:
		def, ok := d.Default.(string)
		if !ok {
			return nil, errors.New("default is not a choice")
		}
		choices := make([]policy.Choice[string], 0, len(d.Choices))
		found := false
		for _, c := range d.Choices {
			v := c.Value.(string)
			found = found || v == def
			choices = append(choices, policy.Choice[string]{Value: v, Label: b.label(c.Label)})
		}
		if !found {
			return nil, fmt.Errorf("default %q is not a choice", def)
		}
		if p == nil {
			return def, nil
		}
		return policy.Get(p, policy.Enum(d.ID, def, choices, settings...)), nil
	case allInts:
		def, ok := intValue(d.Default)
		if !ok {
			return nil, errors.New("default is not a choice")
		}
		choices := make([]policy.Choice[int], 0, len(d.Choices))
		found := false
		for _, c := range d.Choices {
			v, _ := intValue(c.Value)
			found = found || v == def
			choices = append(choices, policy.Choice[int]{Value: v, Label: b.label(c.Label)})
		}
		if !found {
			return nil, fmt.Errorf("default %d is not a choice", def)
		}
		if p == nil {
			return def, nil
		}
		return policy.Get(p, policy.Enum(d.ID, def, choices, settings...)), nil
	}
	return nil, errors.New("choices must all be strings or all integers")
}

func (b *bridge) addList(p *policy.P, d OptionDecl, settings []policy.Setting) (any, error) {
	if len(d.Choices) == 0 {
		return nil, errors.New("a list needs a domain")
	}
	var defs []any
	if d.Default != nil {
		var ok bool
		defs, ok = d.Default.([]any)
		if !ok {
			return nil, errors.New("default is not a list")
		}
	}
	allStrings, allInts := true, true
	for _, c := range d.Choices {
		if _, ok := c.Value.(string); !ok {
			allStrings = false
		}
		if _, ok := intValue(c.Value); !ok {
			allInts = false
		}
	}
	switch {
	case allStrings:
		domain := make([]policy.Choice[string], 0, len(d.Choices))
		inDomain := map[string]bool{}
		for _, c := range d.Choices {
			v := c.Value.(string)
			inDomain[v] = true
			domain = append(domain, policy.Choice[string]{Value: v, Label: b.label(c.Label)})
		}
		def := make([]string, 0, len(defs))
		for _, v := range defs {
			s, ok := v.(string)
			if !ok || !inDomain[s] {
				return nil, fmt.Errorf("default %v is not in the domain", v)
			}
			def = append(def, s)
		}
		if p == nil {
			return def, nil
		}
		return policy.GetList(p, policy.List(d.ID, def, domain, settings...)), nil
	case allInts:
		domain := make([]policy.Choice[int], 0, len(d.Choices))
		inDomain := map[int]bool{}
		for _, c := range d.Choices {
			v, _ := intValue(c.Value)
			inDomain[v] = true
			domain = append(domain, policy.Choice[int]{Value: v, Label: b.label(c.Label)})
		}
		def := make([]int, 0, len(defs))
		for _, v := range defs {
			n, ok := intValue(v)
			if !ok || !inDomain[n] {
				return nil, fmt.Errorf("default %v is not in the domain", v)
			}
			def = append(def, n)
		}
		if p == nil {
			return def, nil
		}
		return policy.GetList(p, policy.List(d.ID, def, domain, settings...)), nil
	}
	return nil, errors.New("choices must all be strings or all integers")
}

func (b *bridge) hook(name string) (moejs.Hook, error) {
	if h, ok := b.hooks[name]; ok {
		return h, nil
	}
	h, err := b.sb.Hook(name)
	if err != nil {
		return moejs.Hook{}, err
	}
	b.hooks[name] = h
	return h, nil
}

// --- validation and installation -----------------------------------------

func (b *bridge) register(p *policy.P) {
	if errs := b.validate(); len(errs) > 0 {
		for _, err := range errs {
			p.Fail("%s", err)
		}
		return
	}
	b.install(p)
}

func (b *bridge) validate() []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	errs = append(errs, b.errs...)

	facts := map[string]bool{}
	for i, d := range b.decls.Facts {
		switch {
		case d.Name == "":
			add("fact %d: no name", i)
		case facts[d.Name]:
			add("fact %q declared twice", d.Name)
		default:
			facts[d.Name] = true
		}
		if d.Group != "" {
			if _, ok := groupNamed(d.Group); !ok {
				add("fact %q: unknown group %q", d.Name, d.Group)
			}
		}
	}

	need := func(what, handler string) {
		if handler == "" {
			add("%s: no handler", what)
			return
		}
		if _, err := b.hook(handler); err != nil {
			add("%s: handler %q: %v", what, handler, err)
		}
	}
	checkPlace := func(what string, place Place) {
		switch place.Kind {
		case "anywhere":
		case "fact":
			if !facts[place.Name] {
				add("%s: unknown fact kind %q", what, place.Name)
			}
		case "node":
			if _, ok := kindNamed(place.Name); !ok {
				add("%s: unknown node kind %q", what, place.Name)
			}
		case "role":
			if _, ok := roleIDs[place.Name]; !ok {
				add("%s: unknown role %q", what, place.Name)
			}
		default:
			add("%s: unknown place kind %q", what, place.Kind)
		}
	}

	for i, d := range b.decls.Analyzers {
		what := fmt.Sprintf("analyzer %d", i)
		if _, ok := granularityOf(d.Scope); !ok {
			add("%s: unknown scope %q", what, d.Scope)
		}
		need(what, d.Handler)
		for _, name := range d.Produces {
			if !facts[name] {
				add("%s: produces %q, which the plugin does not declare", what, name)
			}
		}
	}

	rules := map[string]bool{}
	for i, d := range b.decls.Rules {
		what := fmt.Sprintf("rule %q", d.Name)
		switch {
		case d.Name == "":
			add("rule %d: no name", i)
		case rules[d.Name]:
			add("rule %q declared twice", d.Name)
		default:
			rules[d.Name] = true
		}
		if _, ok := intentKindNamed(d.Intent); !ok {
			add("%s: unknown intent kind %q", what, d.Intent)
		}
		checkPlace(what, d.Place)
		need(what, d.Handler)
		for _, name := range d.Shapes {
			if _, ok := shapeNamed(name); !ok {
				add("%s: unknown shape %q", what, name)
			}
		}
		for _, name := range d.Conditions {
			if _, err := conditionOf(name); err != nil {
				add("%s: %v", what, err)
			}
		}
	}

	for i, d := range b.decls.Rewrites {
		what := fmt.Sprintf("rewrite %d", i)
		if _, ok := phaseOf(d.Phase); !ok {
			add("%s: unknown phase %q", what, d.Phase)
		}
		need(what, d.Handler)
		for _, op := range d.Produces {
			if _, ok := recordKindsOf(op); !ok {
				add("%s: unknown op %q", what, op)
			}
		}
		if d.Trigger != nil {
			if _, err := triggerOf(*d.Trigger); err != nil {
				add("%s: %v", what, err)
			}
		}
		if d.Extent != "" {
			if _, ok := extentNamed(d.Extent); !ok {
				add("%s: unknown extent %q", what, d.Extent)
			}
		}
		for _, name := range d.Spares {
			if _, ok := roleIDs[name]; !ok {
				add("%s: unknown role %q", what, name)
			}
		}
		for _, order := range [][]string{d.Before, d.After} {
			for _, name := range order {
				if name == "" {
					add("%s: empty policy id in the order", what)
				}
			}
		}
	}

	for i, d := range b.decls.Observers {
		what := fmt.Sprintf("observer %d", i)
		need(what, d.Handler)
		if d.Trigger != nil {
			if _, err := triggerOf(*d.Trigger); err != nil {
				add("%s: %v", what, err)
			}
		}
	}

	commands := map[string]bool{}
	for i, d := range b.decls.Commands {
		what := fmt.Sprintf("command %d", i)
		switch {
		case d.ID == "":
			add("%s: no id", what)
		case commands[d.ID]:
			add("command %q declared twice", d.ID)
		default:
			commands[d.ID] = true
		}
		if d.Label == "" {
			add("%s: no label", what)
		}
		if _, err := b.intentFromWire(d.Intent); err != nil {
			add("%s: %v", what, err)
		}
	}

	if s := b.decls.Showcase; s != nil {
		if s.HoldMS < 0 {
			add("showcase: negative hold")
		}
		for i, beat := range s.Beats {
			switch beat.Kind {
			case "type":
			case "wait":
				if beat.WaitMS < 0 {
					add("showcase beat %d: negative wait", i)
				}
			case "press":
				if beat.Intent == nil {
					add("showcase beat %d: press without an intent", i)
				} else if _, err := b.intentFromWire(*beat.Intent); err != nil {
					add("showcase beat %d: %v", i, err)
				}
			default:
				add("showcase beat %d: unknown kind %q", i, beat.Kind)
			}
		}
	}

	for i, d := range b.decls.Paints {
		what := fmt.Sprintf("paint %d", i)
		if _, ok := groupNamed(d.Group); !ok {
			add("%s: unknown group %q", what, d.Group)
		}
		checkPlace(what, d.Place)
	}
	for i, id := range b.decls.Guides {
		if id == "" {
			add("guide %d: no command", i)
		}
	}
	annos := map[string]bool{}
	for i, d := range b.decls.Annotations {
		what := fmt.Sprintf("annotation %d", i)
		switch {
		case d.Name == "":
			add("%s: no name", what)
		case annos[d.Name]:
			add("annotation %q declared twice", d.Name)
		default:
			annos[d.Name] = true
		}
		if d.Group != "" {
			if _, ok := groupNamed(d.Group); !ok {
				add("%s: unknown group %q", what, d.Group)
			}
		}
	}
	for i, d := range b.decls.Services {
		what := fmt.Sprintf("service %d", i)
		need(what, d.Handler)
		if d.EveryMS < 0 {
			add("%s: negative everyMs", what)
		}
	}
	return errs
}

func (b *bridge) install(p *policy.P) {
	for _, d := range b.decls.Facts {
		var opts []policy.FactOption
		if d.Group != "" {
			if g, ok := groupNamed(d.Group); ok {
				opts = append(opts, policy.Styles(g))
			}
		}
		k := policy.Facts[any](p, d.Name, opts...)
		b.facts[d.Name] = k
		b.factIDs[k.Kind()] = d.Name
		b.factOrder = append(b.factOrder, k)
	}

	sourceHash := sha256.Sum256([]byte(b.plugin.Source))
	for i, d := range b.decls.Analyzers {
		g, _ := granularityOf(d.Scope)
		kinds := make([]policy.FactID, 0, len(d.Produces))
		for _, name := range d.Produces {
			kinds = append(kinds, b.facts[name].Kind())
		}
		opts := []policy.AnalyzerOption{policy.Config(struct {
			Source [32]byte
			Index  int
		}{sourceHash, i})}
		if d.Where != nil {
			opts = append(opts, policy.Where(whereOf(d.Where)))
		}
		hook := b.hooks[d.Handler]
		p.Analyze(g, func(u *policy.Unit, e *policy.Emit) { b.analyze(u, e, hook) }, kinds, opts...)
	}

	for _, d := range b.decls.Annotations {
		kind := stableAnnotationKind(b.policyID, d.Name, d.Scoped)
		b.annos[d.Name] = kind
		p.Annotation(kind, func(doc.Reader, policy.Annotation) bool { return true })
		if d.Group != "" {
			if g, ok := groupNamed(d.Group); ok {
				p.Decorate(kind, g)
			}
		}
	}

	for _, d := range b.decls.Rules {
		b.installRule(p, d)
	}

	rewrites := map[string]int{}
	for _, d := range b.decls.Rewrites {
		base := d.Name
		if base == "" {
			base = d.Handler
		}
		name := base
		if n := rewrites[base]; n > 0 {
			name = fmt.Sprintf("%s.%d", base, n+1)
		}
		rewrites[base]++
		ph, _ := phaseOf(d.Phase)
		hook := b.hooks[d.Handler]
		rule := p.Rewrite(name, ph)
		if d.Trigger != nil {
			if t, err := triggerOf(*d.Trigger); err == nil {
				rule.Trigger(t)
			}
		}
		if d.Extent != "" {
			if e, ok := extentNamed(d.Extent); ok {
				rule.Extent(e)
			}
		}
		for _, role := range d.Spares {
			if id, ok := roleIDs[role]; ok {
				rule.Spares(id)
			}
		}
		var kinds []doc.RecordKind
		for _, op := range d.Produces {
			ks, _ := recordKindsOf(op)
			kinds = append(kinds, ks...)
		}
		if len(kinds) > 0 {
			rule.Produces(kinds...)
		}
		rule.Do(func(c *policy.Ctx, s policy.Site) policy.Result { return b.runRewrite(c, s, hook) })
	}
	for _, d := range b.decls.Rewrites {
		ph, _ := phaseOf(d.Phase)
		for _, other := range d.Before {
			p.RunsBefore(other, ph)
		}
		for _, other := range d.After {
			p.RunsAfter(other, ph)
		}
	}

	observers := map[string]int{}
	for _, d := range b.decls.Observers {
		name := d.Handler
		if n := observers[d.Handler]; n > 0 {
			name = fmt.Sprintf("%s.%d", d.Handler, n+1)
		}
		observers[d.Handler]++
		hook := b.hooks[d.Handler]
		var trigger policy.Trigger
		if d.Trigger != nil {
			trigger, _ = triggerOf(*d.Trigger)
		}
		p.Observe(name, trigger, func(c *policy.Ctx, records []doc.Record) policy.Result {
			return b.runObserver(c, records, hook)
		})
	}

	for _, d := range b.decls.Commands {
		in, err := b.intentFromWire(d.Intent)
		if err != nil {
			continue
		}
		var settings []policy.CommandSetting
		if d.Key != "" {
			settings = append(settings, policy.Key(d.Key))
		}
		p.Command(vocab.CommandID(d.ID), b.label(d.Label), in, settings...)
	}

	if s := b.decls.Showcase; s != nil {
		beats := make([]policy.Beat, 0, len(s.Beats))
		for _, beat := range s.Beats {
			switch beat.Kind {
			case "type":
				beats = append(beats, policy.Types(beat.Text))
			case "wait":
				beats = append(beats, policy.Waits(time.Duration(beat.WaitMS)*time.Millisecond))
			case "press":
				if in, err := b.intentFromWire(*beat.Intent); err == nil {
					beats = append(beats, policy.Presses(in))
				}
			}
		}
		p.Showcase(time.Duration(s.HoldMS)*time.Millisecond, beats...)
	}

	for _, d := range b.decls.Paints {
		g, ok := groupNamed(d.Group)
		if !ok {
			continue
		}
		where, err := b.somewhere(d.Place)
		if err != nil {
			continue
		}
		p.Paint(g, where)
	}
	for _, id := range b.decls.Guides {
		p.Guide(vocab.CommandID(id))
	}
}

func whereOf(w *Where) func(*policy.Unit) bool {
	return func(u *policy.Unit) bool {
		if w.Literal != nil && u.Spec.Literal != *w.Literal {
			return false
		}
		if w.HasMarks != nil && (u.Spec.Marks != nil) != *w.HasMarks {
			return false
		}
		return true
	}
}

func (b *bridge) somewhere(place Place) (policy.Somewhere, error) {
	switch place.Kind {
	case "anywhere":
		return policy.Slot.Inside(), nil
	case "fact":
		return b.facts[place.Name].Inside(), nil
	case "node":
		k, ok := kindNamed(place.Name)
		if !ok {
			return nil, fmt.Errorf("unknown node kind %q", place.Name)
		}
		return policy.Node(k).Inside(), nil
	case "role":
		r, ok := roleIDs[place.Name]
		if !ok {
			return nil, fmt.Errorf("unknown role %q", place.Name)
		}
		return policy.Role[any](vocab.Role[any]{ID: r}).Inside(), nil
	}
	return nil, fmt.Errorf("unknown place kind %q", place.Kind)
}

func (b *bridge) installRule(p *policy.P, d RuleDecl) {
	kind, _ := intentKindNamed(d.Intent)
	pat := policy.Kind(kind)
	hook := b.hooks[d.Handler]
	finish := func(rule *policy.Rule) {
		for _, name := range d.Shapes {
			if apply, ok := shapeNamed(name); ok {
				rule = apply(rule)
			}
		}
		for _, name := range d.Conditions {
			if cond, err := conditionOf(name); err == nil {
				rule.When(cond)
			}
		}
	}
	switch d.Place.Kind {
	case "anywhere":
		finish(policy.On(p, d.Name, pat, policy.Slot.Inside(),
			func(c *policy.Ctx, _ vocab.Intent, _ policy.At[doc.SlotRef]) policy.Result {
				return b.runRule(c, hook, nil)
			}))
	case "fact":
		fact := b.facts[d.Place.Name]
		finish(policy.On(p, d.Name, pat, fact.Inside(),
			func(c *policy.Ctx, _ vocab.Intent, at policy.At[any]) policy.Result {
				return b.runRule(c, hook, map[string]any{"kind": "fact", "name": d.Place.Name, "data": at.Data})
			}))
	case "node":
		k, _ := kindNamed(d.Place.Name)
		finish(policy.On(p, d.Name, pat, policy.Node(k).Inside(),
			func(c *policy.Ctx, _ vocab.Intent, at policy.At[*doc.Node]) policy.Result {
				place := map[string]any{"kind": "node", "name": d.Place.Name}
				if at.Data != nil {
					place["id"] = b.ids.handle(at.Data.ID())
				}
				return b.runRule(c, hook, place)
			}))
	case "role":
		r := roleIDs[d.Place.Name]
		finish(policy.On(p, d.Name, pat, policy.Role[any](vocab.Role[any]{ID: r}).Inside(),
			func(c *policy.Ctx, _ vocab.Intent, at policy.At[any]) policy.Result {
				place := map[string]any{"kind": "role", "name": d.Place.Name}
				if at.Node != nil {
					place["id"] = b.ids.handle(at.Node.ID())
				}
				return b.runRule(c, hook, place)
			}))
	}
}

func triggerOf(d TriggerDecl) (policy.Trigger, error) {
	var t policy.Trigger
	for _, name := range d.Kinds {
		k, ok := recordKindNamed(name)
		if !ok {
			return policy.Trigger{}, fmt.Errorf("unknown record kind %q", name)
		}
		t.Kinds = append(t.Kinds, k)
	}
	for _, name := range d.Classes {
		c, ok := originClassNamed(name)
		if !ok {
			return policy.Trigger{}, fmt.Errorf("unknown origin class %q", name)
		}
		t.Classes = append(t.Classes, c)
	}
	return t, nil
}

// conditionOf reads a rule condition: "rich", "prose", "takes:<kind>",
// "prevChar:<class>" or "nextChar:<class>".
func conditionOf(name string) (policy.Cond, error) {
	switch name {
	case "rich":
		return policy.Rich, nil
	case "prose":
		return policy.Prose, nil
	}
	head, arg, ok := strings.Cut(name, ":")
	if !ok {
		return policy.Cond{}, fmt.Errorf("unknown condition %q", name)
	}
	switch head {
	case "takes":
		k, ok := kindNamed(arg)
		if !ok {
			return policy.Cond{}, fmt.Errorf("condition %q: unknown node kind %q", name, arg)
		}
		return policy.Takes(k), nil
	case "prevChar", "nextChar":
		class, ok := charClassNamed(arg)
		if !ok {
			return policy.Cond{}, fmt.Errorf("condition %q: unknown character class %q", name, arg)
		}
		if head == "prevChar" {
			return policy.PrevChar(class), nil
		}
		return policy.NextChar(class), nil
	}
	return policy.Cond{}, fmt.Errorf("unknown condition %q", name)
}

// --- dispatch ------------------------------------------------------------

func (b *bridge) call(hook moejs.Hook, nowMS int64, args ...any) (any, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sb.SetNow(nowMS)
	return b.sb.Call(hook, args...)
}

func (b *bridge) report(what string, err error) {
	log.Printf("jsplugin %s: %s: %v", b.plugin.ID, what, err)
}

func (b *bridge) runRule(c *policy.Ctx, hook moejs.Hook, place any) policy.Result {
	return b.runHandler(c, hook, b.ctxFor(c, place))
}

func (b *bridge) runRewrite(c *policy.Ctx, s policy.Site, hook moejs.Hook) policy.Result {
	return b.runHandler(c, hook, b.rewriteCtx(c, s))
}

func (b *bridge) runObserver(c *policy.Ctx, records []doc.Record, hook moejs.Hook) policy.Result {
	ctx := b.ctxFor(c, nil)
	ctx.Records = b.recordsJSON(records)
	res := b.runHandler(c, hook, ctx)
	if len(res.Edits) > 0 || res.Selection != nil {
		b.report("observer", errors.New("an observer may not change the document or the selection"))
		res.Edits, res.Selection = nil, nil
	}
	return res
}

func (b *bridge) runHandler(c *policy.Ctx, hook moejs.Hook, ctx Ctx) policy.Result {
	out, err := b.call(hook, c.Now().UnixMilli(), ctx)
	if err != nil {
		b.report("handler", err)
		return policy.Pass
	}
	var res Result
	if err := decodeJSON(out, &res); err != nil {
		b.report("result", err)
		return policy.Pass
	}
	return b.toResult(c.Doc(), res)
}

func (b *bridge) toResult(r doc.Reader, res Result) policy.Result {
	if res.Pass {
		return policy.Pass
	}
	out := policy.Result{}
	if len(res.Edits) > 0 {
		ops, err := b.opsOf(r, res.Edits)
		if err != nil {
			b.report("edits", err)
			return policy.Pass
		}
		out.Edits = []vocab.Edit{vocab.Ops(ops...)}
	}
	if res.Selection != nil {
		sel, err := b.selectionOf(*res.Selection)
		if err != nil {
			b.report("selection", err)
			return policy.Pass
		}
		out.Selection = &sel
	}
	if res.Mode != nil {
		raw, err := json.Marshal(res.Mode)
		if err != nil {
			b.report("mode", err)
			return policy.Pass
		}
		out.Mode = modeValue{JSON: string(raw)}
	}
	out.DropMode = res.DropMode
	out.DropPending = res.DropPending
	if len(res.Pending) > 0 {
		pending, err := marksOf(r, res.Pending)
		if err != nil {
			b.report("pending", err)
			return policy.Pass
		}
		out.Pending = pending
	}
	for _, ms := range res.Deadlines {
		out.Deadlines = append(out.Deadlines, time.UnixMilli(ms))
	}
	if len(res.Effects) > 0 {
		effects, err := b.effectsOf(res.Effects)
		if err != nil {
			b.report("effects", err)
			return policy.Pass
		}
		out.Effects = effects
	}
	if res.Reveal {
		out.Effects = append(out.Effects, policy.Effect{Kind: policy.EffectReveal})
	}
	if len(res.Annotate) > 0 {
		annotations, err := b.annotatesOf(res.Annotate)
		if err != nil {
			b.report("annotate", err)
			return policy.Pass
		}
		out.Annotate = annotations
	}
	if len(res.DropKinds) > 0 {
		drops, err := b.dropKindsOf(res.DropKinds)
		if err != nil {
			b.report("dropKinds", err)
			return policy.Pass
		}
		out.DropKinds = drops
	}
	out.SeparateUndo = res.SeparateUndo
	return out
}

func (b *bridge) analyze(u *policy.Unit, e *policy.Emit, hook moejs.Hook) {
	out, err := b.call(hook, 0, b.analyzerUnit(u))
	if err != nil {
		b.report("analyzer", err)
		return
	}
	var spans []FactSpan
	if err := decodeJSON(out, &spans); err != nil {
		b.report("analyzer result", err)
		return
	}
	for _, sp := range spans {
		fact, ok := b.facts[sp.Kind]
		if !ok {
			b.report("analyzer", fmt.Errorf("unknown fact kind %q", sp.Kind))
			continue
		}
		from, to := sp.From, sp.To
		innerFrom, innerTo := from, to
		if sp.InnerFrom != nil {
			innerFrom = *sp.InnerFrom
		}
		if sp.InnerTo != nil {
			innerTo = *sp.InnerTo
		}
		if from < u.From || to > u.To || from > innerFrom || innerFrom > innerTo || innerTo > to {
			b.report("analyzer", fmt.Errorf("fact %s at %d..%d (%d..%d) is outside the unit", sp.Kind, from, to, innerFrom, innerTo))
			continue
		}
		data := sp.Data
		if data == nil {
			data = map[string]any{}
		}
		e.Fact(fact.Delimited(from, innerFrom, innerTo, to, data))
	}
}

func (b *bridge) ctxFor(c *policy.Ctx, place any) Ctx {
	head := c.Head()
	out := Ctx{
		Intent:      Intent{Kind: c.Intent().Kind().String(), Payload: b.payloadOf(c.Intent())},
		NowMS:       c.Now().UnixMilli(),
		Seq:         c.Seq(),
		Selection:   b.selectionJSON(c),
		Head:        b.caretJSON(head),
		Place:       place,
		Mode:        b.modeOf(c),
		Root:        b.ids.handle(c.Doc().Root().ID()),
		Node:        b.nodeInfo(c.Doc(), head.Pos.Node),
		Composition: b.compositionJSON(c),
		Suggestion:  b.suggestionJSON(c),
		Pending:     b.pendingJSON(c),
		TypedMarks:  b.marksJSON(c.Doc(), c.TypedMarks()),
		Annotations: b.annotationsJSON(c),
	}
	ref := head.Pos.Ref()
	if in, ok := c.Inline(ref); ok {
		out.Unit = b.unitJSON(c, ref, 0, in.Len())
		b.factsAt(c, ref, func(f policy.Fact) bool { return f.Holds(head) }, &out.Facts)
	}
	return out
}

func (b *bridge) rewriteCtx(c *policy.Ctx, s policy.Site) Ctx {
	out := b.ctxFor(c, nil)
	out.Unit = b.unitJSON(c, s.Slot, s.From, s.To)
	out.Facts = nil
	out.Records = b.recordsJSON(s.Records)
	out.Site = &Site{Slot: b.refJSON(s.Slot), From: s.From, To: s.To}
	b.factsAt(c, s.Slot, func(f policy.Fact) bool {
		return f.Outer.From.At <= s.To && s.From <= f.Outer.To.At
	}, &out.Facts)
	return out
}

func (b *bridge) factsAt(c *policy.Ctx, ref doc.SlotRef, keep func(policy.Fact) bool, into *[]FactSpan) {
	for _, k := range b.factOrder {
		name := b.factIDs[k.Kind()]
		for _, f := range c.Facts(ref, k.Kind()) {
			if keep(f) {
				*into = append(*into, factJSON(name, f))
			}
		}
	}
	sortFacts(*into)
}

func (b *bridge) modeOf(c *policy.Ctx) any { return wireMode(c.Mode(b.policyID)) }
