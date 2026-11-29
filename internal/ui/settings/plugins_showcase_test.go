package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

func pluginDir(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func syncPolicy() *policy.Policy {
	return policy.Define("js.cloud-sync", func(p *policy.P) {
		auto := policy.Bool("auto", true, policy.Label("自动同步"), policy.Description("更改后自动上传到云端"))
		policy.Get(p, auto)
		freq := policy.Enum("interval", "realtime", []policy.Choice[string]{
			{Value: "realtime", Label: "实时"},
			{Value: "minute", Label: "每分钟"},
			{Value: "manual", Label: "仅手动"},
		}, policy.Label("同步频率"))
		policy.Get(p, freq)
		token := policy.Text("token", "", policy.Label("MCP token"), policy.Description("The raw Weiyun MCP token."))
		policy.Get(p, token)
	}, policy.Label("云同步"), policy.Description("把笔记本同步到云端"))
}

func aiPolicy() *policy.Policy {
	return policy.Define("js.ai-write", func(p *policy.P) {
		model := policy.Enum("model", "gpt", []policy.Choice[string]{
			{Value: "gpt", Label: "GPT-4o"},
			{Value: "claude", Label: "Claude"},
			{Value: "local", Label: "本地模型"},
		}, policy.Label("模型"))
		policy.Get(p, model)
		temp := policy.Int("temperature", 70, 0, 100, policy.Label("创造性"), policy.Description("数值越高，续写越发散"))
		policy.Get(p, temp)
	}, policy.Label("AI 续写"), policy.Description("在光标处给出续写建议"))
}

// TestShowcaseChinesePlugins renders the real Plugins UI in Chinese with a
// realistic scenario, for review. It only captures when INCIPIT_PLUGIN_SHOTS
// is set.
func TestShowcaseChinesePlugins(t *testing.T) {
	if os.Getenv("INCIPIT_PLUGIN_SHOTS") == "" {
		t.Skip("set INCIPIT_PLUGIN_SHOTS to capture")
	}
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
	before := manifest.Plugins
	manifest.Plugins = []*policy.Policy{syncPolicy(), aiPolicy()}
	t.Cleanup(func() { manifest.Plugins = before })

	syncDir := pluginDir(t, `export function build(host) {
  host.option({ id: "token", kind: "text", default: "", label: "MCP token", description: "The raw Weiyun MCP token." });
  host.service({ handler: "sync", everyMs: 30000, whileHidden: true, label: "Sync now", timeoutMs: 300000 });
}
export async function sync() {}`)
	aiDir := pluginDir(t, `export function build(host) {}
export async function predict(req) { return { text: "" }; }`)

	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{
			{
				Manifest: plugins.Manifest{
					ID: "cloud-sync", Name: "云同步", Version: "1.2.0", Author: "云笔团队",
					License: "MIT", Homepage: "https://sync.example.com",
					Description: "把笔记本同步到你的云端，多设备保持一致。", Entry: "index.js",
				},
				Enabled: true, Verified: true, Dir: syncDir,
				Granted: plugins.Capabilities{Network: []string{"+.sync.example.com"}, Storage: true},
			},
			{
				Manifest: plugins.Manifest{
					ID: "ai-write", Name: "AI 续写", Version: "0.9.0", Author: "智能写作",
					License: "Apache-2.0", Homepage: "https://ai.example.com",
					Description: "在光标处给出续写建议，支持多种模型。", Entry: "index.js",
				},
				Enabled: true, Verified: true, Dir: aiDir,
				Granted: plugins.Capabilities{Network: []string{"api.openai.com"}},
			},
		},
		entries: []plugins.Entry{
			{ID: "cloud-sync", Name: "云同步", Author: "云笔团队", Versions: []plugins.Version{
				{Version: "1.2.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"+.sync.example.com"}, Storage: true}},
				{Version: "1.3.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"+.sync.example.com", "api.backup.example.com"}, Storage: true}},
			}},
			{ID: "ai-write", Name: "AI 续写", Author: "智能写作", Versions: []plugins.Version{
				{Version: "0.9.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"api.openai.com"}}},
			}},
			{ID: "word-count", Name: "字数统计", Author: "小工具", Repo: "https://github.com/tools/incipit-word-count",
				Description: "实时统计字数与阅读时长。", Versions: []plugins.Version{
					{Version: "1.0.0", API: jsplugin.API},
				}},
		},
		discovered: []plugins.Entry{
			{
				ID: "outline", Name: "大纲导航", Author: "社区作者", Source: plugins.SourceGitHub,
				Repo:        "https://github.com/example/incipit-outline",
				Description: "在侧栏生成当前笔记的大纲，点击跳转到对应段落。",
				Versions:    []plugins.Version{{Version: "0.2.0", API: jsplugin.API}},
			},
			{
				ID: "daily-note", Name: "每日笔记", Author: "Lin", Source: plugins.SourceGitHub,
				Repo:        "https://github.com/lin/incipit-daily",
				Description: "按日期自动创建并整理每日笔记。",
				Versions:    []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
			},
		},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 680, 2600)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	shootPlugins(t, tester, "zh-plugins-list")

	if err := tester.Click(locales.PluginsOpenNamed("云同步")); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	texts := tester.Texts()
	for _, want := range []string{"MCP token", locales.PluginsServices(), locales.PluginsRunNow()} {
		if !slices.Contains(texts, want) {
			t.Fatalf("plugin panel is missing %q: %v", want, texts)
		}
	}
	shootPlugins(t, tester, "zh-plugin-panel-sync")

	if access, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsAccess()); ok {
		tester.ClickAt(access.Bounds.X+access.Bounds.W/2, access.Bounds.Y+access.Bounds.H/2)
		tester.Advance(time.Second)
		tester.Frame()
		shootPlugins(t, tester, "zh-plugin-access")
		if back, ok := tester.AccessByRole(ui.RoleButton, "云同步"); ok {
			tester.ClickAt(back.Bounds.X+back.Bounds.W/2, back.Bounds.Y+back.Bounds.H/2)
			tester.Advance(time.Second)
			tester.Frame()
		}
	}

	if err := tester.Click(locales.PluginsBackToList()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.PluginsOpenNamed("AI 续写")); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	shootPlugins(t, tester, "zh-plugin-panel-ai")

	if err := tester.Click(locales.PluginsBackToList()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	shootPlugins(t, tester, "zh-plugin-update")
}
