package jsplugin

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const probe = `
	export const stamp = () => ({
		now: Date.now(),
		fresh: new Date().getTime(),
		proto: (() => { try { return Object.getPrototypeOf(Date).now(); } catch (e) { return e.constructor.name; } })(),
		ctor: (() => { try { return Object.getPrototypeOf(Date.prototype).constructor.now(); } catch (e) { return e.constructor.name; } })(),
		evalNow: (0, eval)("Date.now()"),
		intl: new Intl.DateTimeFormat("en-US", { hour: "numeric", minute: "numeric", second: "numeric", hour12: false, timeZone: "UTC" }).format(),
		rand: [Math.random(), Math.random()],
		instanceof: new Date() instanceof Date,
		explicit: new Date(0).toISOString(),
	});
	export const spin = () => { try { while (true) {} } catch (e) { return "escaped"; } }
`

func TestSandboxClockIsHostSuppliedAndUnescapable(t *testing.T) {
	call := func(nowMS int64) map[string]any {
		s, err := NewSandbox("probe.js", probe, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.SetNow(nowMS)
		h, err := s.Hook("stamp")
		if err != nil {
			t.Fatal(err)
		}
		out, err := s.Call(h)
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)
	}
	a, b := call(1700000000000), call(1700000000000)
	num := func(v any) float64 {
		switch n := v.(type) {
		case int64:
			return float64(n)
		case float64:
			return n
		}
		t.Fatalf("not a number: %T", v)
		return 0
	}
	for k, want := range map[string]any{
		"now":        float64(1700000000000),
		"fresh":      float64(1700000000000),
		"proto":      "TypeError",
		"ctor":       "TypeError",
		"evalNow":    float64(1700000000000),
		"intl":       "22:13:20",
		"instanceof": true,
		"explicit":   "1970-01-01T00:00:00.000Z",
	} {
		got := a[k]
		if w, ok := want.(float64); ok {
			if num(got) != w {
				t.Errorf("%s = %v, want %v", k, got, want)
			}
		} else if got != want {
			t.Errorf("%s = %v, want %v", k, got, want)
		}
		if fmt.Sprint(a[k]) != fmt.Sprint(b[k]) {
			t.Errorf("%s differs across sandboxes: %v vs %v", k, a[k], b[k])
		}
	}
	c := call(0)
	if num(c["now"]) != 0 || c["intl"] != "00:00:00" {
		t.Errorf("clock does not follow SetNow: %v", c)
	}
}

func TestSandboxStopsRunawayPlugin(t *testing.T) {
	s, err := NewSandbox("spin.js", probe, nil)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := s.Hook("spin")
	_, err = s.Call(h)
	if err == nil || strings.Contains(err.Error(), "escaped") {
		t.Fatalf("runaway plugin not stopped: %v", err)
	}
}

func TestSandboxBoundsModuleInitialization(t *testing.T) {
	old := callTimeout
	callTimeout = 100 * time.Millisecond
	t.Cleanup(func() { callTimeout = old })

	start := time.Now()
	_, err := NewSandbox("hang.js", "while (true) {}", nil)
	if err == nil {
		t.Fatal("NewSandbox accepted a module that never finishes its top level")
	}
	if !strings.Contains(err.Error(), "initializing hang.js") {
		t.Fatalf("error = %v, want an initialization error", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("initialization took %v, want it bounded by %v", elapsed, callTimeout)
	}
}
