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
	pluginsKey          = "plugins"
	pluginsDeveloperKey = "plugins-developer"
	pluginsMarketKey    = "plugins-market"
	// pluginsPanelPrefix keys one plugin's card, and the detail page it
	// opens: both are the same section, so the field keeps its place.
	pluginsPanelPrefix = "plugin-"
)

// pluginsSections are the Plugins category's cards: the master switch, one
// card per installed plugin, the developer folder loader, and the way to
// the market. The field's own words filter them, as they filter every
// other section. With the host off, only the master switch stands.
func (s *State) pluginsSections(add func(key, title, description string, match func() bool), only, query string) {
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
	if detail := data.Detail; detail != nil {
		// An open page is the category: words do not hide the only way
		// back to the cards.
		add(pluginsPanelPrefix+detailKey(detail), pluginDetailName(detail), locales.PluginsDetailDescription(), func() bool { return true })
		return
	}
	if data.Market {
		add(pluginsMarketKey, locales.PluginsMarket(), locales.PluginsMarketDescription(), func() bool { return true })
		return
	}
	addMaster()
	for _, listing := range data.Listings {
		if !listing.Installed {
			continue
		}
		listing := listing
		add(pluginCardKey(listing), listing.Name(), "", func() bool {
			return listing.Matches(query)
		})
	}
	developer := category + " " + locales.PluginsLoadFromFolder() + " " + locales.PluginsDeveloperDescription() + " " +
		locales.PluginsFolder() + " " + locales.PluginsFolderDescription() + " " + locales.PluginsLoad()
	add(pluginsDeveloperKey, locales.PluginsLoadFromFolder(), locales.PluginsDeveloperDescription(), func() bool {
		return query == "" || containsFold(developer, query)
	})
	market := category + " " + locales.PluginsMarket() + " " + locales.PluginsMarketDescription() + " " +
		locales.PluginsMarketBrowse() + " " + locales.PluginsKeywords()
	add(pluginsMarketKey, locales.PluginsMarket(), locales.PluginsMarketDescription(), func() bool {
		return query == "" || containsFold(market, query)
	})
}

func (s *State) pluginsSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	switch {
	case !data.Available:
		s.pluginsUnavailable(c, semantic, sec)
	case !data.Enabled:
		s.pluginsMasterCard(c, semantic, sec)
	case data.Detail != nil:
		s.pluginDetailPage(c, semantic, data.Detail)
	case data.Market:
		s.pluginsMarketPage(c, semantic)
	case sec.Key == pluginsDeveloperKey:
		s.pluginsDeveloperCard(c, semantic, sec)
	case sec.Key == pluginsKey:
		s.pluginsMasterCard(c, semantic, sec)
	case sec.Key == pluginsMarketKey:
		s.pluginsMarketEntryCard(c, semantic, sec)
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
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsEnable(),
			Description: locales.PluginsEnableDescription(),
			Last:        risk == nil,
			Control: func() {
				components.Switch{
					Key:      "plugins-enabled",
					Label:    locales.PluginsEnable(),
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

// pluginRefreshRow fetches the sources again, and offers the running fetch
// a way to stop.
func (s *State) pluginRefreshRow(c *ui.Context, semantic theme.Theme, data appsettings.PluginsData) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	ui.Row(c).WidthPercent(100).MinWidth(0).Padding(0, inset, theme.Space12.DIPs(scale), inset).
		AlignItems(ui.Center).Wrap().Gap(theme.Space08.DIPs(scale)).Busy(data.Loading).Children(func() {
		components.Button{
			Key:      "plugins-refresh",
			Label:    locales.PluginsRefresh(),
			Style:    components.OutlinedButton,
			Size:     components.MediumButton,
			Disabled: data.Loading,
			Animate:  s.motion(c),
			Action: func() {
				s.apply(appsettings.BrowsePlugins())
			},
		}.View(c, semantic)
		if data.Loading {
			components.Label(c, locales.PluginsFetching(), theme.TextSmall, semantic.Text.Muted).Shrink(0)
			components.Button{
				Key:     "plugins-cancel",
				Label:   locales.Cancel(),
				Style:   components.OutlinedButton,
				Size:    components.MediumButton,
				Animate: s.motion(c),
				Action: func() {
					s.apply(appsettings.CancelPlugin())
				},
			}.View(c, semantic)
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

// pluginsMarketEntryCard is the way from the category's management cards to
// the plugins available to install.
func (s *State) pluginsMarketEntryCard(c *ui.Context, semantic theme.Theme, sec Section) {
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label: locales.PluginsMarketBrowse(),
			Last:  true,
			Control: func() {
				open := components.IconButton{
					Key:     "plugin-market-open",
					Label:   locales.PluginsMarketBrowse(),
					Icon:    components.IconChevronRight.SVG(),
					Style:   components.SubtleButton,
					Size:    components.CompactButton,
					Animate: s.motion(c),
					Action: func() {
						s.pluginLast = pluginsMarketKey
						s.apply(appsettings.OpenPluginMarket())
					},
				}.View(c, semantic)
				s.pluginFocus(open, s.pluginLast == pluginsMarketKey)
			},
		}.View(c, semantic)
	})
}

// pluginsMarketPage is the market: the plugins the sources offer, filtered
// by the field's own words, each with its install and its way to its full
// page.
func (s *State) pluginsMarketPage(c *ui.Context, semantic theme.Theme) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	animate := s.motion(c)
	s.pluginBack(c, semantic, "plugin-market-back", locales.CategoryPlugins(), animate, func() {
		s.pluginLast = pluginsMarketKey
		s.apply(appsettings.ClosePluginMarket())
	})
	ui.Column(c).WidthPercent(100).PaddingX(inset).Gap(theme.Space04.DIPs(scale)).Children(func() {
		ui.Text(c, locales.PluginsMarket()).Font(theme.UIFontFamily).
			FontSize(theme.HeadlineXLarge.Size(scale)).
			FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
			TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
		components.Label(c, locales.PluginsMarketDescription(), theme.TextSmall, semantic.Text.Muted).
			WidthPercent(100).MinWidth(0)
	})
	s.pluginRefreshRow(c, semantic, data)
	s.pluginNotice(c, semantic, pluginNoticeOf(data.Notice,
		appsettings.PluginNoticeBrowse, appsettings.PluginNoticeInstall,
		appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable))
	s.pluginNotice(c, semantic, pluginNoticeOf(data.DiscoverNotice, appsettings.PluginNoticeDiscover))

	available := make([]appsettings.PluginListing, 0, len(data.Browse))
	for _, listing := range data.Browse {
		if listing.Matches(s.Query) {
			available = append(available, listing)
		}
	}
	ui.Column(c).WidthPercent(100).MinWidth(0).
		Padding(theme.Space16.DIPs(scale), inset, 0, inset).
		Gap(theme.Space16.DIPs(scale)).Children(func() {
		for _, listing := range available {
			s.pluginsMarketCard(c, semantic, listing, data)
		}
	})
	if len(available) == 0 && !data.Loading {
		label, description := locales.PluginsMarketEmpty(), locales.PluginsMarketEmptyDescription()
		if strings.TrimSpace(s.Query) != "" {
			label, description = locales.PluginsMarketNoMatches(), ""
		}
		ui.Column(c).WidthPercent(100).MinWidth(0).
			Padding(theme.Space16.DIPs(scale), inset, 0, inset).Children(func() {
			components.SettingGroup{
				Key: "settings-group-plugins-market-empty", Label: label,
				Children: func() {
					components.SettingRow{Label: label, Description: description, Last: true}.View(c, semantic)
				},
			}.View(c, semantic)
		})
	}
	if c.Shortcut(0, ui.KeyEscape) {
		s.pluginLast = pluginsMarketKey
		s.apply(appsettings.ClosePluginMarket())
	}
}

// pluginsMarketCard is one available plugin's card in the market: what it
// is, its badges, its install or update, and its way to its full page.
func (s *State) pluginsMarketCard(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData) {
	scale := s.Theme.UIFontSize
	approval := pluginInstallApproval(data, listing)
	ui.Column(c).WidthPercent(100).MinWidth(0).Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{Label: listing.Name()}.View(c, semantic)
		components.SettingGroup{
			Key: "settings-group-" + pluginCardKey(listing), Label: listing.Name(),
			Children: func() {
				s.pluginCardRows(c, semantic, listing, data, true)
				if approval != nil {
					s.pluginApproval(c, semantic, approval, true, data.Loading)
				}
			},
		}.View(c, semantic)
	})
}

// pluginsCard is one installed plugin's management card: what it is, its
// badges, its switch, and the way to its full page.
func (s *State) pluginsCard(c *ui.Context, semantic theme.Theme, sec Section, listing appsettings.PluginListing) {
	data := s.Data.Plugins
	approval := pluginInstallApproval(data, listing)
	s.section(c, semantic, sec, func() {
		s.pluginCardRows(c, semantic, listing, data, false)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, true, data.Loading)
		}
	})
}

// pluginCardRows is a plugin card's body, as management and market share
// it: the badges and the description with the switch or the install, then
// the facts and the way to the full page.
func (s *State) pluginCardRows(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData, market bool) {
	components.SettingRow{
		Label:       listing.Name(),
		Description: listing.Entry.Description,
		LabelText: func() {
			s.pluginCardBadges(c, semantic, listing, market)
		},
		Control: func() {
			if market {
				s.pluginInstallAction(c, semantic, listing, data)
				return
			}
			s.pluginSwitch(c, semantic, listing, data)
		},
	}.View(c, semantic)
	components.SettingRow{
		Label:       locales.PluginsDetails(),
		Description: pluginCardMeta(listing),
		Last:        pluginInstallApproval(data, listing) == nil,
		Control: func() {
			s.pluginOpenAction(c, semantic, listing)
		},
	}.View(c, semantic)
}

// pluginCardBadges are a plugin card's badges. The market marks what is
// installed; a management card is installed already.
func (s *State) pluginCardBadges(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, market bool) {
	scale := s.Theme.UIFontSize
	installed := market && listing.Installed
	developer := listing.Installed && !listing.Verified
	unreviewed := listing.Entry.Source == plugins.SourceGitHub
	withdrawn := listing.Version.Yanked
	if !installed && !developer && !listing.Update && !unreviewed && !withdrawn {
		return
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

// pluginInstallAction offers the install or update the release allows.
func (s *State) pluginInstallAction(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData) {
	if listing.Version.Version == "" || listing.Version.Yanked || (listing.Installed && !listing.Update) {
		return
	}
	label, key := locales.PluginsInstall(), "plugin-install-"+pluginCardKey(listing)
	style := components.OutlinedButton
	if listing.Installed {
		label, key, style = locales.PluginsUpdate(), "plugin-update-"+pluginCardKey(listing), components.PrimaryButton
	}
	components.Button{
		Key:      key,
		Label:    label,
		Style:    style,
		Size:     components.MediumButton,
		Disabled: data.Loading,
		Animate:  s.motion(c),
		Action: func() {
			s.apply(appsettings.InstallPlugin(listing.Entry, listing.Version))
		},
	}.View(c, semantic)
}

// pluginOpenAction opens a plugin's full page, and takes the focus back
// when the page closes.
func (s *State) pluginOpenAction(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing) {
	open := components.IconButton{
		Key:     "plugin-open-" + pluginCardKey(listing),
		Label:   locales.PluginsOpenNamed(listing.Name()),
		Icon:    components.IconChevronRight.SVG(),
		Style:   components.SubtleButton,
		Size:    components.CompactButton,
		Animate: s.motion(c),
		Action: func() {
			s.pluginLast = listing.Key()
			s.apply(appsettings.OpenPlugin(listing.Key()))
		},
	}.View(c, semantic)
	s.pluginFocus(open, s.pluginLast == listing.Key())
}

// pluginFocus gives a returned-to control the keyboard once.
func (s *State) pluginFocus(element ui.Element, wanted bool) {
	if !wanted {
		return
	}
	fresh := ui.Local(element, "focus", func() bool { return true })
	if *fresh {
		element.Focus()
		*fresh = false
	}
}

func pluginInstallApproval(data appsettings.PluginsData, listing appsettings.PluginListing) *appsettings.PluginApproval {
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && (approval.Entry.Origin != listing.Entry.Origin || approval.ID != listing.Entry.ID) {
		return nil
	}
	return approval
}

// pluginsDeveloperCard loads a plugin from a folder on this computer.
func (s *State) pluginsDeveloperCard(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalLoad)
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeLoad)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsFolder(),
			Description: locales.PluginsFolderDescription(),
			Last:        approval == nil && notice == nil,
			Footer: func() {
				ui.Row(c).WidthPercent(100).MinWidth(0).
					Padding(0, inset, theme.Space12.DIPs(scale), inset).
					AlignItems(ui.Center).Wrap().Gap(theme.Space08.DIPs(scale)).Children(func() {
					ui.Box(c).Grow(1).Basis(220 * scale / theme.DefaultUIFontSize).MinWidth(0).Children(func() {
						components.TextField{
							Key:         "plugin-folder",
							Label:       locales.PluginsFolder(),
							Placeholder: locales.PluginsFolderPlaceholder(),
							Value:       &s.pluginPath,
							ClearIcon:   components.IconClose.SVG(),
							Animate:     s.motion(c),
						}.View(c, semantic)
					})
					components.Button{
						Key:      "plugin-load",
						Label:    locales.PluginsLoad(),
						Style:    components.OutlinedButton,
						Size:     components.MediumButton,
						Disabled: strings.TrimSpace(s.pluginPath) == "",
						Animate:  s.motion(c),
						Action: func() {
							s.apply(appsettings.LoadPluginDir(strings.TrimSpace(s.pluginPath)))
						},
					}.View(c, semantic)
				})
			},
		}.View(c, semantic)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, notice == nil, data.Loading)
		}
		s.pluginNotice(c, semantic, notice)
	})
}

// pluginCardKey names one plugin's card among the sections, and its detail
// page with it.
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
