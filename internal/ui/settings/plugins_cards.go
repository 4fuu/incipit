package settings

import (
	"strings"

	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

const (
	pluginsKey     = "plugins"
	pluginsMoreKey = "plugins-more"
	// pluginsPanelPrefix keys one plugin's management card.
	pluginsPanelPrefix = "plugin-"
)

func (s *State) pluginsSections(add func(key, title, description string, match func() bool), query string) {
	data := s.Data.Plugins
	category := locales.CategoryPlugins() + " " + locales.CategoryPluginsDescription()
	if !data.Available {
		words := category + " " + locales.PluginsUnavailable() + " " +
			locales.PluginsUnavailableDescription() + " " + locales.PluginsKeywords()
		add(pluginsKey, locales.PluginsUnavailable(), locales.PluginsUnavailableDescription(), func() bool {
			return query == "" || containsFold(words, query)
		})
		return
	}
	master := category + " " + locales.PluginsEnable() + " " + locales.PluginsEnableDescription() + " " +
		locales.PluginsKeywords()
	addMaster := func() {
		add(pluginsKey, locales.PluginsEnable(), locales.PluginsEnableDescription(), func() bool {
			return query == "" || containsFold(master, query)
		})
	}
	if !data.Enabled {
		addMaster()
		return
	}
	addMaster()
	for _, listing := range data.Listings {
		if !listing.Installed {
			continue
		}
		listing := listing
		add(pluginCardKey(listing), listing.Name(), listing.Entry.Description, func() bool {
			return listing.Matches(query)
		})
	}
	more := category + " " + locales.PluginsMore() + " " + locales.PluginsMoreDescription() + " " +
		locales.PluginsFolder() + " " + locales.PluginsFolderDescription() + " " + locales.PluginsLoad() + " " +
		locales.PluginsMarket() + " " + locales.PluginsMarketDescription() + " " +
		locales.PluginsMarketBrowse() + " " + locales.PluginsKeywords()
	add(pluginsMoreKey, locales.PluginsMore(), locales.PluginsMoreDescription(), func() bool {
		return query == "" || containsFold(more, query)
	})
}

func (s *State) pluginsSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	switch {
	case !data.Available:
		s.pluginsUnavailable(c, semantic, sec)
	case sec.Key == pluginsMoreKey:
		s.pluginsMoreCard(c, semantic, sec)
	case sec.Key == pluginsKey:
		s.pluginsMasterCard(c, semantic, sec)
	default:
		if listing, ok := pluginCardListing(data, sec.Key); ok {
			s.pluginsCard(c, semantic, sec, listing)
		}
	}
}

func (s *State) pluginsUnavailable(c *ui.Context, semantic theme.Theme, sec Section) {
	s.section(c, semantic, sec, func() {
		s.pluginNotice(c, semantic, &appsettings.PluginNotice{
			Title: locales.PluginsUnavailable(), Detail: locales.PluginsUnavailableDescription(),
		})
	})
}

// pluginsMasterCard turns the plugin host on and off. The first enable asks
// first, in a warning row, because a plugin runs code of its own. With the
// host off this is the category's only card.
func (s *State) pluginsMasterCard(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	risk := pluginApprovalOf(data.Pending, appsettings.PluginApprovalEnable)
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeSettings,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable)
	description := ""
	if data.Enabled {
		count := 0
		for _, listing := range data.Listings {
			if listing.Installed && listing.Enabled {
				count++
			}
		}
		description = locales.PluginsEnabledCount(count)
	}
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label: locales.PluginsRuntime(), Description: description, Last: risk == nil, Compact: true,
			Control: func() {
				components.Switch{
					Key:      "plugins-enabled",
					Label:    locales.PluginsRuntime(),
					Selected: data.Enabled,
					Animate:  s.motion(c),
					Action: func(on bool) {
						if on {
							s.apply(appsettings.EnablePlugins())
							return
						}
						s.apply(appsettings.SetPluginsEnabled(false))
					},
				}.View(c, semantic)
			},
			Footer: func() {
				s.pluginNotice(c, semantic, notice)
			},
		}.View(c, semantic)
		if risk != nil {
			s.pluginRisk(c, semantic, risk)
		}
	})
}

// pluginRisk is the warning the first enable waits for: what plugins may
// do, and the choice to turn them on or leave them off.
func (s *State) pluginRisk(c *ui.Context, semantic theme.Theme, risk *appsettings.PluginApproval) {
	scale := s.Theme.UIFontSize
	warning := semantic.Status.Warning
	ui.Column(c).WidthPercent(100).MinWidth(0).Role(ui.RoleAlert).
		Background(warning.Background).Children(func() {
		components.SettingRow{
			Label:       locales.PluginsRiskTitle(),
			Description: locales.PluginsRiskBody(),
			Last:        true,
			LabelText: func() {
				ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).
					Gap(theme.Space06.DIPs(scale)).Children(func() {
					ui.Icon(c, components.IconWarning.SVG()).
						FontSize(14 * scale / theme.DefaultUIFontSize).
						TextColor(warning.Foreground).Shrink(0)
					components.Label(c, locales.PluginsRiskTitle(), theme.TextDefault, warning.Foreground).
						FontWeight(600).MinWidth(0)
				})
			},
			Control: func() {
				ui.Row(c).AlignItems(ui.Center).Wrap().Gap(theme.Space08.DIPs(scale)).Children(func() {
					components.Button{
						Key:     "plugin-risk-cancel",
						Label:   locales.Cancel(),
						Style:   components.SubtleButton,
						Size:    components.MediumButton,
						Animate: s.motion(c),
						Action: func() {
							s.apply(appsettings.CancelPlugin())
						},
					}.View(c, semantic)
					components.Button{
						Key:     "plugin-risk-confirm",
						Label:   locales.PluginsRiskConfirm(),
						Style:   components.PrimaryButton,
						Size:    components.MediumButton,
						Animate: s.motion(c),
						Action: func() {
							s.apply(appsettings.ConfirmPlugin(*risk))
						},
					}.View(c, semantic)
				})
			},
		}.View(c, semantic)
	})
}

// pluginsMoreCard loads a developer plugin from a folder, and opens the
// market where plugins can be browsed and installed.
func (s *State) pluginsMoreCard(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalLoad)
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeLoad)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsFolder(),
			Description: locales.PluginsFolderDescription(),
			Last:        false,
			Footer: func() {
				ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).
					Padding(0, inset, theme.Space12.DIPs(scale), inset).
					Gap(theme.Space08.DIPs(scale)).Children(func() {
					path := s.pluginPath
					if path == "" {
						path = locales.ChooseFolderEllipsis()
					}
					folder := ui.ButtonBase(c.Key("plugin-folder")).Label(locales.ChooseFolder()).
						Height(theme.DefaultControls.Scaled(scale).Height).Grow(1).MinWidth(0).
						AlignItems(ui.Center).Justify(ui.Start).Gap(theme.Space06.DIPs(scale)).PaddingX(theme.Space08.DIPs(scale)).
						Radius(theme.DefaultControls.Scaled(scale).Radius).Border(1, semantic.Border.Variant).
						Background(semantic.Surface.Inset).Cursor(ui.CursorPointer)
					folder.Children(func() {
						ui.Icon(c, components.IconFolder.SVG()).FontSize(theme.TextDefault.Size(scale)).TextColor(semantic.Icon.Muted).Shrink(0)
						components.Label(c, path, theme.TextSmall, semantic.Text.Muted).SingleLine().MinWidth(0)
					})
					if folder.Clicked() && s.ChoosePluginFolder != nil {
						s.ChoosePluginFolder(s.pluginPath, func(path string) { s.pluginPath = path })
					}
					components.Button{
						Key: "plugin-load", Label: locales.PluginsLoad(), Style: components.OutlinedButton,
						Size: components.MediumButton, Disabled: s.pluginPath == "", Animate: s.motion(c),
						Action: func() { s.apply(appsettings.LoadPluginDir(s.pluginPath)) },
					}.View(c, semantic)
				})
			},
		}.View(c, semantic)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, false, data.Loading)
		}
		s.pluginNotice(c, semantic, notice)
		components.SettingRow{
			Label: locales.PluginsMarket(), Last: true, Compact: true,
			Control: func() {
				components.Button{
					Key: "plugin-market-open", Label: locales.PluginsMarketBrowse(), Style: components.OutlinedButton,
					Size: components.MediumButton, Animate: s.motion(c),
					Disabled: data.Loading && !s.pluginMarketOpened,
					Action: func() {
						s.pluginMarket = true
						if !s.pluginMarketOpened {
							s.pluginMarketOpened = true
							s.apply(appsettings.BrowsePlugins())
						}
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)
	})
}

func (s *State) pluginsCard(c *ui.Context, semantic theme.Theme, sec Section, listing appsettings.PluginListing) {
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label: locales.PluginsInfo(), Description: pluginCardMeta(listing), Compact: true,
			DescriptionText: func() {
				components.Label(c, pluginCardMeta(listing), theme.TextSmall, semantic.Text.Muted).WidthPercent(100)
				s.pluginCardBadges(c, semantic, listing, false)
			},
			Control: func() { s.pluginSwitch(c, semantic, listing, s.Data.Plugins) },
		}.View(c, semantic)
		components.SettingRow{
			Label: locales.PluginsAbout(), Last: true, Compact: true,
			Control: func() {
				components.Button{
					Key: "plugin-open-" + pluginCardKey(listing), Label: locales.PluginsDetails(),
					Style: components.OutlinedButton, Size: components.MediumButton, Animate: s.motion(c),
					Action: func() { s.openPluginDetail(listing) },
				}.View(c, semantic).Label(locales.PluginsOpenNamed(listing.Name()))
			},
		}.View(c, semantic)
	})
}

// pluginCardHasBadges reports whether a plugin card carries any badge.
func pluginCardHasBadges(listing appsettings.PluginListing, market bool) bool {
	return (market && listing.Installed) || (listing.Installed && !listing.Verified) ||
		listing.Update || listing.Entry.Source == plugins.SourceGitHub || listing.Version.Yanked
}

// pluginCardBadges are a plugin card's badges. The market marks what is
// installed; a management card is installed already. It reports whether
// any stood.
func (s *State) pluginCardBadges(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, market bool) bool {
	scale := s.Theme.UIFontSize
	installed := market && listing.Installed
	developer := listing.Installed && !listing.Verified
	unreviewed := listing.Entry.Source == plugins.SourceGitHub
	withdrawn := listing.Version.Yanked
	if !pluginCardHasBadges(listing, market) {
		return false
	}
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		Gap(theme.Space04.DIPs(scale)).Children(func() {
		if installed {
			s.pluginBadge(c, semantic, locales.PluginsInstalledBadge(),
				semantic.Accent.Foreground, semantic.Accent.Tint)
		}
		if developer {
			s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
				semantic.Text.Muted, semantic.Surface.Inset)
		}
		if listing.Update {
			s.pluginBadge(c, semantic, locales.PluginsUpdate(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
		if unreviewed {
			s.pluginBadge(c, semantic, locales.PluginsUnreviewed(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
		if withdrawn {
			s.pluginBadge(c, semantic, locales.PluginsWithdrawn(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
	})
	return true
}

// pluginSwitch turns an installed plugin on or off.
func (s *State) pluginSwitch(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData) {
	if !listing.Installed || !data.Enabled {
		return
	}
	components.Switch{
		Key:      "plugin-enabled-" + pluginCardKey(listing),
		Label:    locales.PluginsEnableNamed(listing.Name()),
		Selected: listing.Enabled,
		Animate:  s.motion(c),
		Action: func(on bool) {
			s.apply(appsettings.SetPluginEnabled(listing.Entry.ID, on))
		},
	}.View(c, semantic)
}

// pluginCardKey names one plugin's management card among the sections.
func pluginCardKey(listing appsettings.PluginListing) string {
	return pluginsPanelPrefix + listing.Entry.ID + "@" + listing.Entry.Origin
}

func pluginCardListing(data appsettings.PluginsData, key string) (appsettings.PluginListing, bool) {
	for _, listing := range data.Listings {
		if pluginCardKey(listing) == key {
			return listing, true
		}
	}
	return appsettings.PluginListing{}, false
}

// pluginCardMeta is a card's author, stars, update time and versions, in
// one quiet line.
func pluginCardMeta(listing appsettings.PluginListing) string {
	var parts []string
	if listing.Entry.Author != "" {
		parts = append(parts, locales.PluginsBy(listing.Entry.Author))
	}
	if listing.Entry.Stars > 0 {
		parts = append(parts, locales.PluginsStars(listing.Entry.Stars))
	}
	if updated := pluginUpdatedAt(listing.Entry.UpdatedAt); updated != "" {
		parts = append(parts, locales.PluginsUpdated(updated))
	}
	if listing.Version.Version != "" {
		parts = append(parts, locales.PluginsVersion(listing.Version.Version))
	}
	if listing.Installed && listing.InstalledVersion != "" {
		parts = append(parts, locales.PluginsInstalledVersion(listing.InstalledVersion))
	}
	return strings.Join(parts, " · ")
}
