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
	// pluginsPanelPrefix keys one plugin's card, and the detail page it
	// opens: both are the same section, so the field keeps its place.
	pluginsPanelPrefix = "plugin-"
)

// pluginsSections are the Plugins category's cards: the master switch, one
// card per plugin known, and the developer folder loader. The field's own
// words filter them, as they filter every other section.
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
	if detail := data.Detail; detail != nil {
		// An open page is the category: words do not hide the only way
		// back to the cards.
		add(pluginsPanelPrefix+detailKey(detail), pluginDetailName(detail), locales.PluginsDetailDescription(), func() bool { return true })
		return
	}
	master := category + " " + locales.PluginsEnable() + " " + locales.PluginsEnableDescription() + " " +
		locales.PluginsRefresh() + " " + locales.PluginsKeywords()
	add(pluginsKey, locales.PluginsEnable(), locales.PluginsEnableDescription(), func() bool {
		return query == "" || containsFold(master, query)
	})
	for _, listing := range data.Listings {
		listing := listing
		add(pluginCardKey(listing), listing.Name(), listing.Entry.Description, func() bool {
			return listing.Matches(query)
		})
	}
	developer := category + " " + locales.PluginsLoadFromFolder() + " " + locales.PluginsDeveloperDescription() + " " +
		locales.PluginsFolder() + " " + locales.PluginsFolderDescription() + " " + locales.PluginsLoad()
	add(pluginsDeveloperKey, locales.PluginsLoadFromFolder(), locales.PluginsDeveloperDescription(), func() bool {
		return query == "" || containsFold(developer, query)
	})
}

func (s *State) pluginsSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	switch {
	case !data.Available:
		s.pluginsUnavailable(c, semantic, sec)
	case data.Detail != nil:
		s.pluginDetailPage(c, semantic, data.Detail)
	case sec.Key == pluginsDeveloperKey:
		s.pluginsDeveloperCard(c, semantic, sec)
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

// pluginsMasterCard turns the plugin host on and fetches the sources. The
// first enable asks first, in a warning row, because a plugin runs code of
// its own.
func (s *State) pluginsMasterCard(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	risk := pluginApprovalOf(data.Pending, appsettings.PluginApprovalEnable)
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeSettings, appsettings.PluginNoticeBrowse,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable)
	discover := pluginNoticeOf(data.DiscoverNotice, appsettings.PluginNoticeDiscover)
	empty := len(data.Listings) == 0 && !data.Loading
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsEnable(),
			Description: locales.PluginsEnableDescription(),
			Last:        risk == nil && !empty,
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
				s.pluginRefreshRow(c, semantic, data)
				s.pluginNotice(c, semantic, notice)
				s.pluginNotice(c, semantic, discover)
			},
		}.View(c, semantic)
		if empty {
			components.SettingRow{
				Label: locales.PluginsNone(), Description: locales.PluginsNoneDescription(), Last: true,
			}.View(c, semantic)
		}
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

// pluginsCard is one plugin's card: what it is, its badges, its switch and
// its install, and the way to its full page.
func (s *State) pluginsCard(c *ui.Context, semantic theme.Theme, sec Section, listing appsettings.PluginListing) {
	data := s.Data.Plugins
	scale := s.Theme.UIFontSize
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && (approval.Entry.Origin != listing.Entry.Origin || approval.ID != listing.Entry.ID) {
		approval = nil
	}
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       listing.Name(),
			Description: listing.Entry.Description,
			LabelText: func() {
				s.pluginCardName(c, semantic, listing)
			},
			Control: func() {
				s.pluginCardActions(c, semantic, listing, data)
			},
			Footer: func() {
				if listing.Installed && !data.Enabled {
					components.Label(c, locales.PluginsTurnOnToEnable(), theme.TextXSmall, semantic.Text.Muted).
						Padding(0, theme.Space16.DIPs(scale), theme.Space12.DIPs(scale), theme.Space16.DIPs(scale)).
						WidthPercent(100).MinWidth(0)
				}
			},
		}.View(c, semantic)
		components.SettingRow{
			Label:       locales.PluginsCardAbout(),
			Description: pluginCardMeta(listing),
			Last:        approval == nil,
			Control: func() {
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
				if s.pluginLast == listing.Key() {
					fresh := ui.Local(open, "focus", func() bool { return true })
					if *fresh {
						open.Focus()
						*fresh = false
					}
				}
			},
		}.View(c, semantic)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, true, data.Loading)
		}
	})
}

func (s *State) pluginCardName(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing) {
	scale := s.Theme.UIFontSize
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		Gap(theme.Space04.DIPs(scale)).Children(func() {
		components.Label(c, listing.Name(), theme.TextDefault, semantic.Text.Default).MinWidth(0)
		if listing.Installed {
			s.pluginBadge(c, semantic, locales.PluginsInstalledBadge(),
				semantic.Accent.Foreground, semantic.Accent.Tint)
			if !listing.Verified {
				s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
					semantic.Text.Muted, semantic.Surface.Inset)
			}
		}
		if listing.Update {
			s.pluginBadge(c, semantic, locales.PluginsUpdate(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
		if listing.Entry.Source == plugins.SourceGitHub {
			s.pluginBadge(c, semantic, locales.PluginsUnreviewed(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
		if listing.Version.Yanked {
			s.pluginBadge(c, semantic, locales.PluginsWithdrawn(),
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		}
	})
}

// pluginCardActions offers the install or update the release allows, and
// the switch for an installed plugin while the host runs.
func (s *State) pluginCardActions(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, data appsettings.PluginsData) {
	scale := s.Theme.UIFontSize
	ui.Row(c).AlignItems(ui.Center).Wrap().Gap(theme.Space08.DIPs(scale)).Children(func() {
		if listing.Version.Version != "" && !listing.Version.Yanked && (!listing.Installed || listing.Update) {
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
		if listing.Installed && data.Enabled {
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
	})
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
