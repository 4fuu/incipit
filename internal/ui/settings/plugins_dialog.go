package settings

import (
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// PluginDialog draws the active plugin window without changing the settings query.
func (s *State) PluginDialog(c *ui.Context, semantic theme.Theme) {
	data := s.Data.Plugins
	detail := data.Details[s.pluginDetail]
	if !data.Enabled || (detail == nil && !s.pluginMarket) {
		s.pluginLogOpen = false
		return
	}
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	w, h := c.Size()
	w, h = min(1016*k, w-48*k), min(620*k, h-48*k)
	open := true
	ui.DialogBase(c.Key("plugins-dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(semantic.Surface.Backdrop)
		title := locales.PluginsMarket()
		if detail != nil {
			title = pluginDetailName(detail)
			if s.pluginLogOpen {
				title = locales.PluginsRunLogs()
			}
		}
		panel.Column().Label(title).Width(w).Height(h).Clip().Radius(14*k).
			Background(semantic.Surface.Panel).Border(1, semantic.Border.Variant).
			Shadow(0, 12*k, 36*k, 0, semantic.Surface.Backdrop)
		ui.Row(c).Key("plugin-dialog-header").WidthPercent(100).Height(44 * k).Shrink(0).
			AlignItems(ui.Center).PaddingX(16 * k).Gap(8 * k).Children(func() {
			components.Label(c, title, theme.TextDefault, semantic.Text.Heading).
				FontWeight(600).SingleLine().Grow(1).MinWidth(0)
			if detail == nil {
				components.TextField{
					Key: "plugin-search", Label: locales.Search(), Placeholder: locales.Search(),
					Icon: components.IconSearch.SVG(), ClearIcon: components.IconClose.SVG(),
					Value: &s.pluginSearch, Animate: s.motion(c), AutoFocus: true,
				}.View(c, semantic).Width(280 * k)
			}
			if detail == nil && data.Loading {
				components.Button{
					Key: "plugins-cancel", Label: locales.Cancel(), Style: components.OutlinedButton,
					Size: components.MediumButton, Animate: s.motion(c),
					Action: func() { s.apply(appsettings.CancelPlugin()) },
				}.View(c, semantic)
			} else if detail == nil {
				components.Button{
					Key: "plugins-refresh", Label: locales.PluginsRefresh(), Style: components.OutlinedButton,
					Size: components.MediumButton, Animate: s.motion(c),
					Action: func() { s.apply(appsettings.RefreshPlugins()) },
				}.View(c, semantic)
			}
			components.IconButton{
				Key: "plugin-dialog-close", Label: locales.Close(), Icon: components.IconClose.SVG(),
				Style: components.SubtleButton, Size: components.MediumButton, Animate: s.motion(c),
				Action: func() { open = false },
			}.View(c, semantic)
		})
		components.HorizontalDivider(c, semantic, components.VariantDivider)
		if detail == nil {
			s.pluginMarketBody(c, semantic, w/k)
		} else if s.pluginLogOpen {
			s.pluginLogBody(c, semantic, detail.Entry.ID)
		} else {
			s.pluginDetailBody(c, semantic, detail, w/k)
		}
	})
	if !open {
		s.pluginUninstall = false
		s.pluginLogOpen = false
		if detail != nil {
			s.pluginDetail = ""
		} else {
			s.pluginMarket = false
			s.pluginSearch = ""
		}
	} else if s.pluginUninstall && detail != nil && detail.Installed {
		s.pluginUninstallDialog(c, semantic, detail)
	}
}

func (s *State) pluginUninstallDialog(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	k := s.Theme.UIFontSize / theme.DefaultUIFontSize
	w, _ := c.Size()
	title := locales.PluginsUninstallTitle(pluginDetailName(detail))
	ui.DialogBase(c.Key("plugin-uninstall-dialog"), &s.pluginUninstall, func(backdrop, panel ui.Element) {
		backdrop.Background(semantic.Surface.Backdrop)
		panel.Column().Role(ui.RoleAlertDialog).Label(title).Width(min(380*k, w-48*k)).
			Padding(20*k).Gap(16*k).Radius(12*k).Background(semantic.Surface.Panel).
			Border(1, semantic.Border.Variant).Shadow(0, 10*k, 32*k, 0, semantic.Surface.Backdrop)
		components.Label(c, title, theme.TextDefault, semantic.Text.Heading).FontWeight(600).WidthPercent(100)
		ui.Row(c).WidthPercent(100).Justify(ui.End).Wrap().Gap(8 * k).Children(func() {
			components.Button{
				Key: "cancel", Label: locales.Cancel(), Style: components.OutlinedButton,
				Animate: s.motion(c), Action: func() { s.pluginUninstall = false },
			}.View(c, semantic).AutoFocus()
			components.Button{
				Key: "confirm", Label: locales.PluginsUninstall(), Style: components.DestructiveButton,
				Animate: s.motion(c), Action: func() {
					s.pluginUninstall = false
					s.apply(appsettings.RemovePlugin(detail.Entry.ID))
					if listing := s.Data.Plugins.Details[s.pluginDetail]; listing == nil || !listing.Installed {
						s.pluginDetail = ""
					}
				},
			}.View(c, semantic)
		})
	})
}

func (s *State) openPluginDetail(listing appsettings.PluginListing) {
	s.pluginDetail = listing.Key()
	s.pluginUninstall = false
	s.pluginLogOpen = false
	s.apply(appsettings.InspectPlugin(s.pluginDetail))
}

func (s *State) pluginMarketBody(c *ui.Context, semantic theme.Theme, width float32) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	query := fold(s.pluginSearch)
	columns := 1
	if width >= 530 {
		columns = 2
	}
	if width >= 780 {
		columns = 3
	}
	gap := theme.Space12.DIPs(scale)
	ui.Scroll(c.Key("plugin-market-scroll")).Grow(1).MinHeight(0).WidthPercent(100).Busy(data.Loading).Children(func() {
		ui.Column(c).WidthPercent(100).Padding(theme.Space16.DIPs(scale)).Gap(gap).Children(func() {
			s.pluginNotice(c, semantic, pluginNoticeOf(data.Notice,
				appsettings.PluginNoticeBrowse, appsettings.PluginNoticeInstall,
				appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable))
			s.pluginNotice(c, semantic, data.DiscoverNotice)
			if data.Loading {
				components.Label(c, locales.PluginsFetching(), theme.TextSmall, semantic.Text.Muted)
			}
			count := 0
			ui.Grid(c).WidthPercent(100).Columns(columns).Gap(gap).Children(func() {
				for _, listing := range data.Browse {
					if listing.Matches(query) {
						count++
						s.pluginMarketCard(c, semantic, listing)
					}
				}
			})
			if count == 0 && !data.Loading && (query != "" || data.DiscoverNotice == nil) {
				label, description := locales.PluginsMarketEmpty(), locales.PluginsMarketEmptyDescription()
				if query != "" {
					label, description = locales.PluginsMarketNoMatches(), ""
				}
				components.SectionHeader{Label: label, Description: description}.View(c, semantic)
			}
		})
	})
}

func (s *State) pluginMarketCard(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing) {
	scale := s.Theme.UIFontSize
	card := ui.ButtonBase(c.Key("market-"+listing.Key())).Label(locales.PluginsOpenNamed(listing.Name())).
		Column().MinWidth(0).AlignItems(ui.Stretch).Justify(ui.Start).Gap(theme.Space06.DIPs(scale)).
		Padding(theme.Space12.DIPs(scale)).Radius(theme.Space08.DIPs(scale)).
		Border(1, semantic.Border.Variant).Cursor(ui.CursorPointer)
	card.Background(components.Blend(semantic.Surface.Page, semantic.GhostElement.Hover,
		components.HoverAmount(card, card.Hovered(), s.motion(c))))
	card.Children(func() {
		components.Label(c, listing.Name(), theme.TextDefault, semantic.Text.Heading).FontWeight(600).SingleLine()
		components.Label(c, listing.Entry.Description, theme.TextSmall, semantic.Text.Default).MaxLines(2)
		components.Label(c, pluginCardMeta(listing), theme.TextXSmall, semantic.Text.Muted).MaxLines(2)
		s.pluginCardBadges(c, semantic, listing, true)
	})
	if card.Clicked() {
		s.openPluginDetail(listing)
	}
}
