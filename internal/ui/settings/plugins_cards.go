package settings

import (
	"strings"

	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/text/query"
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
	// pluginScopePrefix names a plugin's scope in the query, as
	// $in:Plugin:<id>@<origin>.
	pluginScopePrefix = "Plugin:"
	// pluginMarketScope names the market's scope in the query.
	pluginMarketScope = "PluginMarket"
)

// pluginsSections are the Plugins category's cards: the master switch, one
// card per installed plugin, and the card that loads a folder or opens the
// market. The market and every plugin are scopes of their own, reached by
// their ribbon. The field's own words filter them, as they filter every
// other section.
func (s *State) pluginsSections(add func(key, title, description string, match func() bool),
	addIn func(cat SectionCategory, key, title, description string, match func() bool), query string) {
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
	addIn(SectionCategory{
		Category: appsettings.Plugins, Scope: pluginMarketScope, ScopeTitle: locales.PluginsMarket(),
	}, "market", locales.PluginsMarket(), locales.PluginsMarketDescription(), func() bool { return true })
	for _, listing := range data.Listings {
		listing := listing
		addIn(SectionCategory{
			Category: appsettings.Plugins, Scope: pluginScopeKey(listing), ScopeTitle: listing.Name(),
		}, "detail", listing.Name(), listing.Entry.Description, func() bool { return true })
	}
}

func (s *State) pluginsSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	switch {
	case !data.Available:
		s.pluginsUnavailable(c, semantic, sec)
	case sec.Category.Scope == pluginMarketScope:
		s.pluginsMarketScope(c, semantic, sec)
	case strings.HasPrefix(sec.Category.Scope, pluginScopePrefix):
		s.pluginScope(c, semantic, sec)
	case !data.Enabled:
		s.pluginsMasterCard(c, semantic, sec)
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
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label: locales.PluginsRuntime(),
			Last:  risk == nil,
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
				ui.Column(c).WidthPercent(100).MinWidth(0).
					Padding(0, inset, theme.Space12.DIPs(scale), inset).
					Gap(theme.Space08.DIPs(scale)).Children(func() {
					components.TextField{
						Key:         "plugin-folder",
						Label:       locales.PluginsFolder(),
						Placeholder: locales.PluginsFolderPlaceholder(),
						Value:       &s.pluginPath,
						ClearIcon:   components.IconClose.SVG(),
						Animate:     s.motion(c),
					}.View(c, semantic).MarginEnd(inset)
					ui.Row(c).WidthPercent(100).MinWidth(0).Justify(ui.End).Children(func() {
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
						ui.Box(c).Width(theme.Space32.DIPs(scale) + theme.Space16.DIPs(scale)).Shrink(0)
					})
				})
			},
		}.View(c, semantic)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, false, data.Loading)
		}
		s.pluginNotice(c, semantic, notice)
		s.pluginNavRow(c, semantic, "plugin-market-open", locales.PluginsMarketBrowse(),
			locales.PluginsMarketDescription(), locales.PluginsMarketBrowse(), true, func() {
				s.openScope(pluginMarketScope)
			})
	})
}

// pluginsMarketScope is the market: the plugins the sources offer, filtered
// by the field's own words, each with its install and its way to its scope.
func (s *State) pluginsMarketScope(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	components.SectionHeader{Label: sec.Title, Description: sec.Description}.View(c, semantic)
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
}

// pluginsMarketCard is one available plugin's card in the market: what it
// is, its badges, its install or update, and its way to its scope.
func (s *State) pluginsMarketCard(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData) {
	scale := s.Theme.UIFontSize
	approval := pluginInstallApproval(data, listing)
	open := func() { s.openPluginScope(listing) }
	ui.Column(c).WidthPercent(100).MinWidth(0).Gap(theme.Space08.DIPs(scale)).Children(func() {
		s.pluginCardHeader(c, semantic, listing.Name(), listing.Entry.Description, open)
		components.SettingGroup{
			Key: "settings-group-" + pluginCardKey(listing), Label: listing.Name(),
			Children: func() {
				row := components.SettingRow{
					Label:       locales.PluginsInfo(),
					Description: pluginCardMeta(listing),
					Footer: func() {
						ui.Row(c).WidthPercent(100).MinWidth(0).
							PaddingStart(theme.Space16.DIPs(scale)).Children(func() {
							s.pluginInstallAction(c, semantic, listing, data)
						})
					},
				}
				if pluginCardHasBadges(listing, true) {
					row.LabelText = func() { s.pluginCardBadges(c, semantic, listing, true) }
				}
				row.View(c, semantic)
				s.pluginNavRow(c, semantic, "plugin-open-"+pluginCardKey(listing),
					locales.PluginsDetails(), "", locales.PluginsOpenNamed(listing.Name()), approval == nil, open)
				if approval != nil {
					s.pluginApproval(c, semantic, approval, true, data.Loading)
				}
			},
		}.View(c, semantic)
	})
}

// pluginsCard is one installed plugin's management card: what it is, its
// badges, its switch over the facts about it, and its way to its scope.
func (s *State) pluginsCard(c *ui.Context, semantic theme.Theme, sec Section, listing appsettings.PluginListing) {
	data := s.Data.Plugins
	approval := pluginInstallApproval(data, listing)
	open := func() { s.openPluginScope(listing) }
	s.pluginCardHeader(c, semantic, sec.Title, sec.Description, open)
	components.SettingGroup{
		Key: "settings-group-" + pluginCardKey(listing), Label: sec.Title,
		Children: func() {
			s.pluginCardInfoRow(c, semantic, listing, false, func() {
				s.pluginSwitch(c, semantic, listing, data)
			})
			s.pluginNavRow(c, semantic, "plugin-open-"+pluginCardKey(listing),
				locales.PluginsDetails(), "", locales.PluginsOpenNamed(listing.Name()), approval == nil, open)
			if approval != nil {
				s.pluginApproval(c, semantic, approval, true, data.Loading)
			}
		},
	}.View(c, semantic)
}

// pluginScope is one plugin's scope: its name and description over its
// about, README, access, options and services cards.
func (s *State) pluginScope(c *ui.Context, semantic theme.Theme, sec Section) {
	listing, detail, ok := pluginScopeListing(s.Data.Plugins, sec.Category.Scope)
	if !ok || detail == nil {
		components.SectionHeader{Label: sec.Title, Description: sec.Description}.View(c, semantic)
		components.SettingGroup{
			Key: "settings-group-" + sec.ID(), Label: sec.Title,
			Children: func() {
				components.SettingRow{Label: locales.PluginsScopeMissing(), Last: true}.View(c, semantic)
			},
		}.View(c, semantic)
		return
	}
	s.pluginScopeBody(c, semantic, listing, detail)
}

// pluginCardHeader is a plugin card's heading: its name and description,
// pressed to open the plugin's scope.
func (s *State) pluginCardHeader(c *ui.Context, semantic theme.Theme, title, description string, open func()) {
	header := components.SectionHeader{Label: title, Description: description}.View(c, semantic)
	if open != nil {
		header.Cursor(ui.CursorPointer).OnClick(open)
	}
}

// pluginCardInfoRow is a plugin card's first row: its badges over the
// facts about it, the author, stars, update time and versions, and the
// switch or the install beside them.
func (s *State) pluginCardInfoRow(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, market bool, control func()) {
	row := components.SettingRow{
		Label:       locales.PluginsInfo(),
		Description: pluginCardMeta(listing),
		Control:     control,
	}
	if pluginCardHasBadges(listing, market) {
		row.LabelText = func() { s.pluginCardBadges(c, semantic, listing, market) }
	}
	row.View(c, semantic)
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

// pluginNavRow is a row that opens a scope: its title, what it holds, and
// the chevron every settings row that opens another uses.
func (s *State) pluginNavRow(c *ui.Context, semantic theme.Theme, key, label, description, accessLabel string, last bool, action func()) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	lead := inset
	if accessLabel == "" {
		accessLabel = label
	}
	ui.Column(c).Shrink(0).WidthPercent(100).MinWidth(0).Children(func() {
		btn := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(accessLabel).
			WidthPercent(100).MinWidth(0).
			MinHeight(theme.DefaultControls.Scaled(scale).Row+theme.Space12.DIPs(scale)).
			AlignItems(ui.Center).Wrap().Justify(ui.SpaceBetween).
			Gap(theme.Space16.DIPs(scale)).
			Padding(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), lead).
			FocusRing(false).KeepFocus().Cursor(ui.CursorPointer)
		hover := components.HoverAmount(btn, btn.Hovered(), s.motion(c))
		btn.Background(components.Blend(semantic.GhostElement.Background, semantic.GhostElement.Hover, hover))
		btn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(180 * scale / theme.DefaultUIFontSize).
				MaxWidthPercent(100).Gap(theme.Space02.DIPs(scale)).Children(func() {
				components.Label(c, label, theme.TextDefault, semantic.Text.Default).MinWidth(0)
				if description != "" {
					components.Label(c, description, theme.TextSmall, semantic.Text.Muted).
						WidthPercent(100).MinWidth(0)
				}
			})
			ui.Icon(c, components.IconChevronRight.SVG()).
				FontSize(12 * scale / theme.DefaultUIFontSize).
				TextColor(semantic.Icon.Muted).Shrink(0)
		})
		if btn.Clicked() {
			action()
		}
		if !last {
			ui.Row(c).WidthPercent(100).PaddingStart(lead).Children(func() {
				components.HorizontalDivider(c, semantic, components.VariantDivider)
			})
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

// openPluginScope opens one plugin's scope, its README fetched as it comes.
func (s *State) openPluginScope(listing appsettings.PluginListing) {
	s.apply(appsettings.InspectPlugin(listing.Key()))
	s.openScope(pluginScopeKey(listing))
}

// openScope narrows the settings to a scope, as a category row does.
func (s *State) openScope(scope string) {
	if s.Find == nil {
		return
	}
	key, ok := query.KeyNamed("in")
	if !ok {
		return
	}
	s.Find((&query.Condition{Key: key, Value: scope}).String())
}

// pluginScopeKey names one publisher's plugin scope: $in:Plugin:<id>@<origin>.
func pluginScopeKey(listing appsettings.PluginListing) string {
	return pluginScopePrefix + listing.Entry.ID + "@" + listing.Entry.Origin
}

// pluginScopeListing is the listing a scope names, with its detail.
func pluginScopeListing(data appsettings.PluginsData, scope string) (appsettings.PluginListing, *appsettings.PluginDetail, bool) {
	for _, listing := range data.Listings {
		if pluginScopeKey(listing) != scope {
			continue
		}
		detail := data.Details[listing.Key()]
		if detail == nil {
			detail = &appsettings.PluginDetail{
				Entry: listing.Entry, Release: listing.Version,
				Installed: listing.Installed, InstalledVersion: listing.InstalledVersion,
				Update: listing.Update, Enabled: listing.Enabled, Verified: listing.Verified,
			}
		}
		return listing, detail, true
	}
	return appsettings.PluginListing{}, nil, false
}

func pluginInstallApproval(data appsettings.PluginsData, listing appsettings.PluginListing) *appsettings.PluginApproval {
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && (approval.Entry.Origin != listing.Entry.Origin || approval.ID != listing.Entry.ID) {
		return nil
	}
	return approval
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
