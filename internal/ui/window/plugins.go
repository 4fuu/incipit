package window

import (
	"log"
	"maps"
	"path/filepath"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo"
)

// openPluginService opens the computer's plugin store. The manifest takes
// the enabled plugins' policies before the saved settings compile, so the
// restored program already includes them.
func openPluginService(userData string) *plugins.ServiceImpl {
	if userData == "" {
		return nil
	}
	service, err := plugins.New(filepath.Join(userData, "plugins"))
	if err != nil {
		log.Printf("plugin store: %v", err)
		return nil
	}
	manifest.Plugins, _ = service.Policies()
	return service
}

// syncPlugins refreshes the manifest's plugin policies and recompiles the
// program after a plugin change. A program that does not compile falls
// back to the built-ins alone, so a broken plugin never takes the editor
// down.
func (a *AppState) syncPlugins() {
	service := a.Product.Plugins
	if service == nil {
		return
	}
	policies, errs := service.Policies()
	for _, err := range errs {
		log.Printf("plugin: %v", err)
	}
	manifest.Plugins = policies
	prog, err := manifest.Compile(maps.Clone(a.Product.Policy), false)
	if err != nil {
		log.Printf("plugins do not compile, running built-ins alone: %v", err)
		manifest.Plugins = nil
		fallback, ferr := manifest.Compile(maps.Clone(a.Product.Policy), false)
		if ferr != nil {
			a.fail(locales.PluginsLoadFailed(), ferr)
			return
		}
		prog = fallback
		if a.Notices != nil {
			a.Notices.Post(Notice{
				ID:          "plugins.compile",
				Kind:        NoticeWarning,
				Title:       locales.PluginsLoadFailed(),
				Description: err.Error(),
			})
		}
	}
	a.Product.Program = prog
	a.Settings.Languages = mygo.App.Languages()
	a.syncPluginServices()
}

func isPluginChange(kind appsettings.ChangeKind) bool {
	switch kind {
	case appsettings.ChangePluginsEnabled, appsettings.ChangePluginEnabled,
		appsettings.ChangePluginRemove, appsettings.ChangePluginInstall, appsettings.ChangePluginLoad,
		appsettings.ChangePluginInstalled:
		return true
	}
	return false
}
