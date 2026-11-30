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
// realistic scenario, for review: the one marketplace card, a plugin's full
// page, and its access and options subpages. It only captures when
// INCIPIT_PLUGIN_SHOTS is set.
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
		readmes: map[string]string{
			"https://github.com/yunbi/cloud-sync": "## 云同步\n\n把笔记**自动**同步到云端，支持多台设备。\n\n- 实时上传改动\n- 保留三十天的版本\n\n[查看文档](https://sync.example.com/docs)",
			"https://github.com/zhineng/ai-write": "## AI 续写\n\n在光标处给出续写建议，按 Tab 接受。\n\n- 支持 GPT-4o、Claude 与本地模型\n- 可调整创造性",
		},
		installed: []plugins.Installed{
			{
				Manifest: plugins.Manifest{
					ID: "cloud-sync", Name: "云同步", Version: "1.2.0", Author: "云笔团队",
					License: "MIT", Homepage: "https://sync.example.com",
					AuthorURL: "https://sync.example.com/team", FundingURL: "https://sync.example.com/donate",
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
			{
				ID: "cloud-sync", Name: "云同步", Author: "云笔团队", Repo: "https://github.com/yunbi/cloud-sync",
				Stars: 2840, UpdatedAt: "2026-11-26T10:00:00Z",
				AuthorURL: "https://sync.example.com/team", FundingURL: "https://sync.example.com/donate",
				Description: "把笔记本同步到你的云端，多设备保持一致。",
				Versions: []plugins.Version{
					{Version: "1.2.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"+.sync.example.com"}, Storage: true}},
					{Version: "1.3.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"+.sync.example.com", "api.backup.example.com"}, Storage: true}},
				},
			},
			{
				ID: "ai-write", Name: "AI 续写", Author: "智能写作", Repo: "https://github.com/zhineng/ai-write",
				Stars: 960, UpdatedAt: "2026-11-18T10:00:00Z",
				Description: "在光标处给出续写建议，支持多种模型。",
				Versions: []plugins.Version{
					{Version: "0.9.0", API: jsplugin.API, Capabilities: plugins.Capabilities{Network: []string{"api.openai.com"}}},
				},
			},
			{
				ID: "word-count", Name: "字数统计", Author: "小工具", Repo: "https://github.com/tools/incipit-word-count",
				Stars: 320, UpdatedAt: "2026-11-12T10:00:00Z",
				Description: "实时统计字数与阅读时长。", Versions: []plugins.Version{
					{Version: "1.0.0", API: jsplugin.API},
				},
			},
		},
		discovered: []plugins.Entry{
			{
				ID: "outline", Name: "大纲导航", Author: "社区作者", Source: plugins.SourceGitHub,
				Repo: "https://github.com/example/incipit-outline", Stars: 88, UpdatedAt: "2026-11-08T10:00:00Z",
				Description: "在侧栏生成当前笔记的大纲，点击跳转到对应段落。",
				Versions:    []plugins.Version{{Version: "0.2.0", API: jsplugin.API}},
			},
			{
				ID: "daily-note", Name: "每日笔记", Author: "Lin", Source: plugins.SourceGitHub,
				Repo: "https://github.com/lin/incipit-daily", Stars: 45, UpdatedAt: "2026-10-30T10:00:00Z",
				Description: "按日期自动创建并整理每日笔记。",
				Versions:    []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
			},
		},
	}
	product, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cardsWidth(920, appsettings.Plugins), 960, 3200)
	tester.Frame()
	if !tester.HasText(locales.PluginsMarket()) || !tester.HasText("云同步") {
		t.Fatalf("management is missing the market entry or the installed plugin: %v", tester.Texts())
	}
	shootPlugins(t, tester, "zh-plugins-management")

	openPageMarket(t, tester)
	shootPlugins(t, tester, "zh-plugins-market-empty")
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, want := range []string{"字数统计", "大纲导航", "每日笔记", locales.PluginsInstalledBadge()} {
		if !slices.Contains(tester.Texts(), want) {
			t.Fatalf("market is missing %q: %v", want, tester.Texts())
		}
	}
	shootPlugins(t, tester, "zh-plugins-market")

	state.Query = "同步"
	tester.Frame()
	if !slices.Contains(tester.Texts(), "云同步") || slices.Contains(tester.Texts(), "字数统计") {
		t.Fatalf("market search did not narrow: %v", tester.Texts())
	}
	shootPlugins(t, tester, "zh-plugins-market-search")
	state.Query = ""
	tester.Frame()

	openPagePlugin(t, tester, "大纲导航")
	shootPlugins(t, tester, "zh-plugin-market-detail")
	if !slices.Contains(tester.Texts(), locales.PluginsMarket()) {
		t.Fatalf("the market detail has no way back to the market: %v", tester.Texts())
	}
	clickPluginButton(t, tester, locales.PluginsMarket())
	closePageMarket(t, tester)

	openPagePlugin(t, tester, "云同步")
	texts := tester.Texts()
	for _, want := range []string{locales.PluginsServices(), locales.PluginsRunNow()} {
		if !slices.Contains(texts, want) {
			t.Fatalf("plugin detail is missing %q: %v", want, texts)
		}
	}
	shootPlugins(t, tester, "zh-plugin-detail-sync")

	if access, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsAccess()); ok {
		tester.ClickAt(access.Bounds.X+access.Bounds.W/2, access.Bounds.Y+access.Bounds.H/2)
		tester.Advance(time.Second)
		tester.Frame()
		shootPlugins(t, tester, "zh-plugin-access")
		tester.Key(0, ui.KeyEscape)
		tester.Advance(time.Second)
		tester.Frame()
	}
	if options, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOptions()); ok {
		tester.ClickAt(options.Bounds.X+options.Bounds.W/2, options.Bounds.Y+options.Bounds.H/2)
		tester.Advance(time.Second)
		tester.Frame()
		shootPlugins(t, tester, "zh-plugin-options")
		if !slices.Contains(tester.Texts(), "MCP token") {
			t.Fatalf("options page is missing the text option: %v", tester.Texts())
		}
		tester.Key(0, ui.KeyEscape)
		tester.Advance(time.Second)
		tester.Frame()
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
	shootPlugins(t, tester, "zh-plugin-detail-ai")

	state.Apply(appsettings.ClosePlugin())
	host.config.Enabled = false
	state.Data = product.Data()
	riskTester := ui.NewTester(state.cardsWidth(920, appsettings.Plugins), 960, 3200)
	riskTester.Frame()
	if riskTester.HasText(locales.PluginsMarket()) || riskTester.HasText("云同步") {
		t.Fatalf("the disabled category shows more than the master: %v", riskTester.Texts())
	}
	master, ok := riskTester.AccessByRole(ui.RoleSwitch, locales.PluginsEnable())
	if !ok {
		t.Fatalf("no master switch: %#v", riskTester.AccessAll())
	}
	riskTester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	riskTester.Frame()
	shootPlugins(t, riskTester, "zh-plugin-risk")
	if err := riskTester.Click(locales.PluginsRiskConfirm()); err != nil {
		t.Fatal(err)
	}
	riskTester.Frame()
	shootPlugins(t, riskTester, "zh-plugin-risk-confirmed")
}
