package settings

import (
	"math"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

func (s *State) pluginLogCard(c *ui.Context, semantic theme.Theme, id string) {
	components.SectionHeader{Label: locales.PluginsRunLogs()}.View(c, semantic)
	components.SettingGroup{Key: "plugin-log", Label: locales.PluginsRunLogs(), Children: func() {
		scale := s.Theme.UIFontSize
		ui.Row(c).Padding(theme.Space12.DIPs(scale)).Gap(theme.Space08.DIPs(scale)).Wrap().Children(func() {
			components.Button{
				Key: "view", Label: locales.PluginsViewLog(), Style: components.OutlinedButton,
				Size: components.CompactButton, Animate: s.motion(c), Action: func() {
					s.pluginLogScroll = ui.ScrollState{}
					s.pluginLogOpen = true
				},
			}.View(c, semantic)
			s.pluginLogExportButton(c, semantic, id, s.PluginLog(id) == "")
		})
	}}.View(c, semantic)
}

func (s *State) pluginLogExportButton(c *ui.Context, semantic theme.Theme, id string, empty bool) {
	components.Button{
		Key: "export", Label: locales.Export(), Style: components.OutlinedButton,
		Size: components.CompactButton, Animate: s.motion(c), Disabled: empty || s.ExportPluginLog == nil,
		Action: func() { s.ExportPluginLog(id) },
	}.View(c, semantic)
}

func (s *State) pluginLogBody(c *ui.Context, semantic theme.Theme, id string) {
	scale := s.Theme.UIFontSize
	text := s.PluginLog(id)
	ui.Column(c).WidthPercent(100).Grow(1).MinHeight(0).Padding(theme.Space16.DIPs(scale)).Gap(theme.Space08.DIPs(scale)).Children(func() {
		ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
			components.Button{
				Key: "back", Label: locales.Back(), Style: components.OutlinedButton,
				Size: components.CompactButton, Animate: s.motion(c), Action: func() { s.pluginLogOpen = false },
			}.View(c, semantic)
			s.pluginLogExportButton(c, semantic, id, text == "")
		})
		if s.pluginLogScroll.Y >= s.pluginLogScroll.MaxY {
			s.pluginLogScroll.Y = math.MaxFloat32
		}
		ui.Scroll(c.Key("plugin-log-text")).WidthPercent(100).Grow(1).MinHeight(0).Selectable().
			Background(semantic.Surface.Inset).Radius(theme.Space08.DIPs(scale)).
			TrackScroll(&s.pluginLogScroll).Children(func() {
			if text == "" {
				text = locales.PluginsLogEmpty()
			}
			components.Label(c, text, theme.TextSmall, semantic.Text.Default).Font(theme.MonoFontFamily).
				Padding(theme.Space12.DIPs(scale)).WidthPercent(100).MinWidth(0).Shrink(0)
		})
	})
}
