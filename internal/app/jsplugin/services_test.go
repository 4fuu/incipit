package jsplugin

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MoeForge/moejs"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
)

const serviceSource = `
export function build(host) {
	host.service({ handler: "poll", everyMs: 2500 });
	host.service({ handler: "once" });
}

export async function fetchJSON(req) {
	const res = await fetch(req.url);
	if (!res.ok) {
		throw new Error("status " + res.status);
	}
	return await res.json();
}

export function echo(req) {
	return { ok: true, got: req.n };
}

export function hang() {
	return new Promise(() => {});
}

export function clock() {
	return Date.now();
}

export function readStorage() {
	return { name: storage.name, sheet: JSON.parse(storage.snapshot()).id };
}

export function boom() {
	return Promise.reject(new Error("nope"));
}

export function later() {
	setTimeout(() => {}, 60000);
	return "scheduled";
}

export function delayed() {
	return new Promise((resolve) => setTimeout(() => resolve("done"), 10));
}

export function tick() {
	setInterval(() => {}, 60000);
	return "ticking";
}

export function poll() {
	return "polled";
}

export function once() {
	return "once";
}
`

// testClient trusts srv's certificate for example.com and dials srv for
// every host, so a fetch of a wildcard hostname reaches the test server.
func testClient(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	tr, ok := srv.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the test server's client has a %T transport", srv.Client().Transport)
	}
	clone := tr.Clone()
	cfg := &tls.Config{}
	if clone.TLSClientConfig != nil {
		cfg = clone.TLSClientConfig.Clone()
	}
	cfg.ServerName = "example.com"
	clone.TLSClientConfig = cfg
	addr := srv.Listener.Addr().String()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	clone.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, addr)
	}
	return &http.Client{Transport: clone}
}

func jsonServer(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"hello":"world","path":"`+r.URL.Path+`"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func mustRuntime(t *testing.T, network []string, storage map[string]any, client *http.Client) *ServiceRuntime {
	t.Helper()
	r, err := newServiceRuntime(Plugin{ID: "svc", Source: serviceSource}, network, storage, client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func fetchResult(t *testing.T, out any) map[string]any {
	t.Helper()
	got, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("the service returned %T, want an object", out)
	}
	return got
}

func TestServiceRuntimeFetchesAnAllowedHost(t *testing.T) {
	var hits int32
	srv := jsonServer(t, &hits)
	r := mustRuntime(t, []string{"127.0.0.1"}, nil, testClient(t, srv))

	if !r.Has("fetchJSON") || !r.Has("build") || r.Has("missing") {
		t.Fatalf("Has: fetchJSON %v, build %v, missing %v", r.Has("fetchJSON"), r.Has("build"), r.Has("missing"))
	}
	out, err := r.Call(context.Background(), "fetchJSON", map[string]any{"url": srv.URL + "/data"})
	if err != nil {
		t.Fatal(err)
	}
	got := fetchResult(t, out)
	if got["hello"] != "world" || got["path"] != "/data" {
		t.Fatalf("the async export returned %+v", got)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("the server saw %d requests, want 1", n)
	}
}

func TestServiceRuntimeRefusesAnUnlistedHost(t *testing.T) {
	var hits int32
	srv := jsonServer(t, &hits)
	r := mustRuntime(t, []string{"api.example.com"}, nil, testClient(t, srv))

	_, err := r.Call(context.Background(), "fetchJSON", map[string]any{"url": srv.URL + "/data"})
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("the fetch of an unlisted host returned %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("the server saw %d requests, want none", n)
	}
}

func TestServiceRuntimeRefusesPlainHTTP(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		io.WriteString(w, `{}`)
	}))
	defer srv.Close()
	r := mustRuntime(t, []string{"127.0.0.1"}, nil, nil)

	_, err := r.Call(context.Background(), "fetchJSON", map[string]any{"url": srv.URL + "/data"})
	if err == nil || !strings.Contains(err.Error(), "https only") {
		t.Fatalf("the plain http fetch returned %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("the server saw %d requests, want none", n)
	}
}

func TestServiceRuntimeWildcardCoversSubdomainsOnly(t *testing.T) {
	var hits int32
	srv := jsonServer(t, &hits)
	r := mustRuntime(t, []string{"*.example.com"}, nil, testClient(t, srv))
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	out, err := r.Call(context.Background(), "fetchJSON",
		map[string]any{"url": fmt.Sprintf("https://sub.example.com:%d/data", port)})
	if err != nil {
		t.Fatal(err)
	}
	if got := fetchResult(t, out); got["hello"] != "world" {
		t.Fatalf("the wildcard fetch returned %+v", got)
	}
	if _, err := r.Call(context.Background(), "fetchJSON",
		map[string]any{"url": fmt.Sprintf("https://example.com:%d/apex", port)}); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("the wildcard allowed the apex host: %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("the server saw %d requests, want 1", n)
	}
}

func TestServiceRuntimeCancelStopsAHangingCall(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	started := time.Now()
	if _, err := r.Call(ctx, "hang", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the hanging call returned %v, want the context's error", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("the call took %v to stop", elapsed)
	}
	out, err := r.Call(context.Background(), "echo", map[string]any{"n": 7})
	if err != nil {
		t.Fatalf("the runtime is not usable after the cancelled call: %v", err)
	}
	if got := fetchResult(t, out); got["ok"] != true || got["got"] != int64(7) {
		t.Fatalf("echo after the cancel returned %+v", got)
	}
}

func TestServiceRuntimeLeavesAPendingTimerBehind(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	for export, want := range map[string]string{"later": "scheduled", "tick": "ticking"} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		started := time.Now()
		out, err := r.Call(ctx, export, nil)
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", export, err)
		}
		if out != want {
			t.Fatalf("%s returned %v", export, out)
		}
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Fatalf("%s blocked for %v on its pending timer", export, elapsed)
		}
	}
	if _, err := r.Call(context.Background(), "echo", map[string]any{"n": 2}); err != nil {
		t.Fatalf("the runtime is not usable after a call that left a timer: %v", err)
	}
	out, err := r.Call(context.Background(), "delayed", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out != "done" {
		t.Fatalf("a promise settled by a timer returned %v", out)
	}
}

func TestServiceRuntimeReportsARejectionAndStaysUsable(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	_, err := r.Call(context.Background(), "boom", nil)
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("the rejection returned %v", err)
	}
	if _, err := r.Call(context.Background(), "echo", map[string]any{"n": 1}); err != nil {
		t.Fatalf("the runtime is not usable after the rejection: %v", err)
	}
}

func TestServiceRuntimeUsesTheRealClock(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	before := time.Now().UnixMilli()
	out, err := r.Call(context.Background(), "clock", nil)
	after := time.Now().UnixMilli()
	if err != nil {
		t.Fatal(err)
	}
	ms, ok := out.(int64)
	if !ok {
		t.Fatalf("the clock returned %T", out)
	}
	if ms < before || ms > after {
		t.Fatalf("the service clock read %d, outside [%d, %d]", ms, before, after)
	}
}

func TestServiceRuntimeInstallsStorageGlobals(t *testing.T) {
	snapshot := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return moejs.String(`{"id":"s1","title":"Notes"}`), nil
	})
	storage := map[string]any{"storage": map[string]any{"name": "notebook", "snapshot": snapshot}}
	r := mustRuntime(t, nil, storage, nil)

	out, err := r.Call(context.Background(), "readStorage", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := fetchResult(t, out)
	if got["name"] != "notebook" || got["sheet"] != "s1" {
		t.Fatalf("the storage global read %+v", got)
	}

	bare := mustRuntime(t, nil, nil, nil)
	if _, err := bare.Call(context.Background(), "readStorage", nil); err == nil {
		t.Fatal("the storage global exists without being granted")
	}
}

func TestServiceRuntimeSerializesCalls(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := int64(0); i < 8; i++ {
		wg.Add(1)
		go func(n int64) {
			defer wg.Done()
			out, err := r.Call(context.Background(), "echo", map[string]any{"n": n})
			if err != nil {
				errs <- err
				return
			}
			got, ok := out.(map[string]any)
			if !ok || got["got"] != n {
				errs <- fmt.Errorf("echo(%d) returned %+v", n, out)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestServiceRuntimeCloseIsFinal(t *testing.T) {
	r := mustRuntime(t, nil, nil, nil)
	r.Close()
	r.Close()
	if _, err := r.Call(context.Background(), "echo", map[string]any{"n": 1}); err == nil {
		t.Fatal("a closed runtime ran a call")
	}
}

func TestServiceDeclsCollectsEveryMs(t *testing.T) {
	decls, err := ServiceDecls(Plugin{ID: "svc", Source: serviceSource})
	if err != nil {
		t.Fatal(err)
	}
	if len(decls) != 2 {
		t.Fatalf("declared %+v, want two services", decls)
	}
	if decls[0].Handler != "poll" || decls[0].EveryMS != 2500 {
		t.Fatalf("the scheduled service is %+v", decls[0])
	}
	if decls[1].Handler != "once" || decls[1].EveryMS != 0 {
		t.Fatalf("the manual service is %+v", decls[1])
	}

	// The dispatch bridge knows host.service too: the same source compiles
	// as a policy, and its services stay out of dispatch.
	compilePlugin(t, serviceSource, nil, false)
}

func TestServiceDeclsChecksTheHandler(t *testing.T) {
	_, err := ServiceDecls(Plugin{ID: "svc", Source: `export function build(host) { host.service({ handler: "absent" }); }`})
	if err == nil || !strings.Contains(err.Error(), "absent") {
		t.Fatalf("a missing service handler returned %v", err)
	}
}

func TestDecodeOpsRoundTripsAnEditText(t *testing.T) {
	snap, err := profile.EmptyPage(1, 5, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	para := snap.Root().Slot(0).Child(0)
	handle := idspaceFor("svc-decode").handle(para.ID())
	ops := []Op{{
		Op:    "editText",
		At:    &SlotRef{Node: handle, Slot: 0},
		From:  1,
		To:    3,
		Items: []Item{{Text: "hi"}},
	}}
	decoded, err := DecodeOps("svc-decode", snap, ops)
	if err != nil {
		t.Fatal(err)
	}
	edit, ok := decoded[0].(doc.EditText)
	if !ok {
		t.Fatalf("decoded %T", decoded[0])
	}
	if edit.At != (doc.SlotRef{Node: para.ID(), Slot: 0}) || edit.From != 1 || edit.To != 3 {
		t.Fatalf("the edit landed at %+v %d..%d", edit.At, edit.From, edit.To)
	}
	if len(edit.Items) != 1 || edit.Items[0].Text != "hi" {
		t.Fatalf("the edit's items are %+v", edit.Items)
	}
	if _, err := DecodeOps("svc-decode", snap, []Op{{Op: "remove", IDs: []uint64{0xbeef}}}); err == nil {
		t.Fatal("an unknown handle decoded")
	}
}

func TestEffectsCarryThePluginID(t *testing.T) {
	src := `
	export function build(host) {
		host.on({ name: "fx", intent: "PickTag", place: { kind: "anywhere" }, handler: "fx" });
	}
	export function fx(ctx) {
		return { effects: [
			{ kind: "lookUp", data: { text: "word" } },
			{ kind: "beep" },
		] };
	}`
	pg := openProgram(t, compilePlugin(t, src, nil, false))
	pg.typeText("ab")
	out := pg.send(profile.PickTag{Name: "x"})

	lookUp, ok := effectOf(out.Effects, policy.EffectLookUp)
	if !ok {
		t.Fatalf("effects %+v", out.Effects)
	}
	data, ok := lookUp.Data.(map[string]any)
	if !ok || data["plugin"] != "test" || data["text"] != "word" {
		t.Fatalf("the effect data is %+v", lookUp.Data)
	}
	if beep, ok := effectOf(out.Effects, policy.EffectBeep); !ok || beep.Data != nil {
		t.Fatalf("the beep is %+v", beep)
	}
}

func TestTypedEffectDataIsNotStamped(t *testing.T) {
	b := newBridge(Plugin{ID: "test"})
	want := profile.LearnWord{Word: "x"}
	effects, err := b.effectsOf([]EffectDecl{{Kind: "learnWord", Data: want}})
	if err != nil {
		t.Fatal(err)
	}
	if effects[0].Data != want {
		t.Fatalf("typed effect data became %#v", effects[0].Data)
	}
}

func TestServiceRuntimePlusCoversAnyDepth(t *testing.T) {
	var hits int32
	srv := jsonServer(t, &hits)
	r := mustRuntime(t, []string{"+.example.com"}, nil, testClient(t, srv))
	port := srv.Listener.Addr().(*net.TCPAddr).Port

	for _, host := range []string{"api.example.com", "a.b.example.com"} {
		out, err := r.Call(context.Background(), "fetchJSON",
			map[string]any{"url": fmt.Sprintf("https://%s:%d/data", host, port)})
		if err != nil {
			t.Fatalf("%s: %v", host, err)
		}
		if got := fetchResult(t, out); got["hello"] != "world" {
			t.Fatalf("%s returned %+v", host, got)
		}
	}
	if _, err := r.Call(context.Background(), "fetchJSON",
		map[string]any{"url": fmt.Sprintf("https://example.com:%d/apex", port)}); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("+. allowed the apex host: %v", err)
	}
	if n := atomic.LoadInt32(&hits); n != 2 {
		t.Fatalf("the server saw %d requests, want 2", n)
	}
}

func TestServiceStorageSnapshotIsCallable(t *testing.T) {
	src := `export async function read() {
		const sheets = storage.snapshot();
		return { count: sheets.length, first: sheets[0] && sheets[0].title };
	}`
	r, err := newServiceRuntime(Plugin{ID: "store", Source: src}, nil,
		map[string]any{"storage": map[string]any{
			"snapshot": func() any {
				return []map[string]any{{"id": 1, "title": "Notes"}}
			},
		}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out, err := r.Call(context.Background(), "read", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := fetchResult(t, out)
	if got["count"] != int64(1) || got["first"] != "Notes" {
		t.Fatalf("storage.snapshot returned %+v", got)
	}
}

func TestHandleSeedsThePluginIdSpace(t *testing.T) {
	h := Handle("handle-plugin", 9001)
	if h == 0 || h == 9001 {
		t.Fatalf("handle = %d, want a small seeded value", h)
	}
	if again := Handle("handle-plugin", 9001); again != h {
		t.Fatalf("handle not stable: %d then %d", h, again)
	}
	ops, err := DecodeOps("handle-plugin", nil, []Op{{Op: "remove", IDs: []uint64{h}}})
	if err != nil || len(ops) != 1 {
		t.Fatalf("DecodeOps via seeded handle: %v %v", ops, err)
	}
}
