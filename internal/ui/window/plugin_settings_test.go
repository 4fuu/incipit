package window

import (
	"testing"

	"github.com/caelyreth/incipit/internal/app/manifest"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policy"
)

func TestPluginSettingsCarryEffectiveValues(t *testing.T) {
	before := manifest.Plugins
	t.Cleanup(func() { manifest.Plugins = before })
	manifest.Plugins = []*policy.Policy{policy.Define("js.settings", func(p *policy.P) {
		policy.Get(p, policy.Text("token", "default"))
		policy.Get(p, policy.Bool("auto", true))
	})}
	values := policy.Values{"js.settings.token": "chosen"}
	program, err := manifest.Compile(values, false)
	if err != nil {
		t.Fatal(err)
	}
	app := &AppState{Product: appsettings.State{Program: program, Policy: values}}
	got := app.pluginSettings("settings")
	if got["token"] != "chosen" {
		t.Fatalf("token = %#v", got["token"])
	}
	if got["auto"] != true {
		t.Fatalf("auto = %#v", got["auto"])
	}
	if _, ok := got["enabled"]; ok {
		t.Fatalf("the switch leaked into settings: %#v", got)
	}
}
