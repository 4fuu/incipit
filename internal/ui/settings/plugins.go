package settings

import (
	"slices"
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
	pluginsInstalledKey = "installed"
	pluginsBrowseKey    = "browse"
	pluginsDeveloperKey = "developer"
	// pluginsPanelPrefix keys one installed plugin's panel.
	pluginsPanelPrefix = "plugin-"
)

// pluginsSections are the Plugins sections, with what each is found by:
// its title, description and what it lists. A build without a plugin host
// shows the one section that says so.
func (s *State) pluginsSections(add func(key, title, description string, match func() bool), only, query string) {
	data := s.Data.Plugins
	if !data.Available {
		words := locales.CategoryPlugins() + " " + locales.CategoryPluginsDescription() + " " +
			locales.PluginsSection() + " " + locales.PluginsUnavailable() + " " + locales.PluginsUnavailableDescription() +
			" " + locales.PluginsKeywords()
		add(pluginsKey, locales.PluginsSection(), locales.PluginsSectionDescription(), func() bool {
			return query == "" || containsFold(words, query)
		})
		return
	}
	if detail := data.Detail; detail != nil {
		// An open panel is the category: words do not hide the only way
		// back to the list.
		add(pluginsPanelPrefix+detail.ID, detail.Name, locales.PluginsPanelDescription(), func() bool { return true })
		return
	}
	installedWords := locales.PluginsInstalled() + " " + locales.PluginsInstalledDescription() +
		" " + locales.PluginsNone() + " " + locales.PluginsNoneDescription()
	for _, item := range data.Installed {
		installedWords += " " + item.Manifest.Name + " " + item.Manifest.ID + " " +
			item.Manifest.Author + " " + item.Manifest.Version + " " + item.Manifest.Description + " " +
			strings.Join(item.Granted.Network, " ")
	}
	browseWords := locales.PluginsBrowse() + " " + locales.PluginsBrowseDescription() +
		" " + locales.PluginsNoSources() + " " + locales.PluginsNoSourcesDescription() +
		" " + locales.PluginsBrowseEmpty() + " " + locales.PluginsBrowseEmptyDescription() +
		" " + locales.PluginsDiscovered() + " " + locales.PluginsDiscoveredDescription() +
		" " + locales.PluginsUnreviewed() + " " + locales.PluginsDiscoverEmpty() +
		" " + locales.PluginsDiscoverEmptyDescription() + " " + locales.PluginsDiscoverNothing() +
		" " + locales.PluginsDiscoverNothingDescription() + " " + locales.PluginsDiscoverFailed() +
		" " + locales.PluginsRefresh()
	for _, item := range slices.Concat(data.Browse, data.Discovered) {
		browseWords += " " + item.Entry.Name + " " + item.Entry.ID + " " + item.Entry.Author + " " +
			item.Entry.Description + " " + item.Entry.Repo + " " + item.Version.Version
	}
	developerWords := locales.PluginsDeveloper() + " " + locales.PluginsDeveloperDescription() + " " +
		locales.PluginsFolder() + " " + locales.PluginsFolderDescription() + " " +
		locales.PluginsLoad() + " " + locales.PluginsKeywords()
	if pending := data.Pending; pending != nil {
		words := " " + pending.Name + " " + pending.ID + " " + strings.Join(pending.Network, " ") + " " + locales.PluginsAccess()
		if pending.Kind == appsettings.PluginApprovalInstall {
			browseWords += words
		} else {
			developerWords += words
		}
	}
	items := []sectionInfo{
		{
			key:         pluginsKey,
			title:       locales.PluginsSection(),
			description: locales.PluginsSectionDescription(),
			words: locales.CategoryPlugins() + " " + locales.CategoryPluginsDescription() + " " +
				locales.PluginsSection() + " " + locales.PluginsSectionDescription() + " " +
				locales.PluginsEnable() + " " + locales.PluginsEnableDescription() + " " + locales.PluginsKeywords(),
		},
		{
			key:         pluginsInstalledKey,
			title:       locales.PluginsInstalled(),
			description: locales.PluginsInstalledDescription(),
			words:       installedWords,
		},
		{
			key:         pluginsBrowseKey,
			title:       locales.PluginsBrowse(),
			description: locales.PluginsBrowseDescription(),
			words:       browseWords,
		},
		{
			key:         pluginsDeveloperKey,
			title:       locales.PluginsDeveloper(),
			description: locales.PluginsDeveloperDescription(),
			words:       developerWords,
		},
	}
	for _, item := range items {
		if only != "" && item.key != only {
			continue
		}
		item := item
		add(item.key, item.title, item.description, func() bool {
			return query == "" || containsFold(item.words, query)
		})
	}
}

func (s *State) pluginsSection(c *ui.Context, semantic theme.Theme, sec Section) {
	switch {
	case sec.Key == pluginsInstalledKey:
		s.pluginsInstalled(c, semantic, sec)
	case sec.Key == pluginsBrowseKey:
		s.pluginsBrowseSection(c, semantic, sec)
	case sec.Key == pluginsDeveloperKey:
		s.pluginsDeveloperSection(c, semantic, sec)
	case strings.HasPrefix(sec.Key, pluginsPanelPrefix):
		s.pluginPanel(c, semantic, sec)
	default:
		s.pluginsMaster(c, semantic, sec)
	}
}

func (s *State) pluginsMaster(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	if !data.Available {
		s.section(c, semantic, sec, func() {
			s.pluginNotice(c, semantic, &appsettings.PluginNotice{
				Title: locales.PluginsUnavailable(), Detail: locales.PluginsUnavailableDescription(),
			})
		})
		return
	}
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeSettings)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsEnable(),
			Description: locales.PluginsEnableDescription(),
			Last:        notice == nil,
			Control: func() {
				components.Switch{
					Key:      "plugins-enabled",
					Label:    locales.PluginsEnable(),
					Selected: data.Enabled,
					Animate:  s.motion(c),
					Action: func(on bool) {
						s.apply(appsettings.SetPluginsEnabled(on))
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)
		s.pluginNotice(c, semantic, notice)
	})
}

func (s *State) pluginsInstalled(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	notice := pluginNoticeOf(data.Notice,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable)
	s.section(c, semantic, sec, func() {
		if len(data.Installed) == 0 {
			components.SettingRow{
				Label:       locales.PluginsNone(),
				Description: locales.PluginsNoneDescription(),
				Last:        notice == nil,
			}.View(c, semantic)
		}
		for index, item := range data.Installed {
			item := item
			manifest := item.Manifest
			name := manifest.Name
			if name == "" {
				name = manifest.ID
			}
			last := index == len(data.Installed)-1 && notice == nil
			scale := s.Theme.UIFontSize
			components.SettingRow{
				Label: name,
				Last:  last,
				LabelText: func() {
					open := ui.ButtonBase(c.Key("plugin-open-" + manifest.ID)).
						Role(ui.RoleButton).Label(locales.PluginsOpenNamed(name)).
						Grow(1).MinWidth(0).AlignItems(ui.Center).
						Gap(theme.Space08.DIPs(scale)).Cursor(ui.CursorPointer)
					open.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(theme.Space02.DIPs(scale)).Children(func() {
							ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).
								Gap(theme.Space04.DIPs(scale)).Children(func() {
								components.Label(c, name, theme.TextDefault, semantic.Text.Default).MinWidth(0)
								if item.Verified {
									s.pluginBadge(c, semantic, locales.PluginsVerified(),
										semantic.Status.Success.Foreground, semantic.Status.Success.Background)
								} else {
									s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
										semantic.Text.Muted, semantic.Surface.Inset)
								}
							})
							s.pluginMeta(c, semantic, manifest.Author, manifest.Version)
							if manifest.Description != "" {
								components.Label(c, manifest.Description, theme.TextSmall, semantic.Text.Muted).
									WidthPercent(100).MinWidth(0)
							}
							s.pluginGranted(c, semantic, item.Granted)
						})
						ui.Icon(c, components.IconChevronRight.SVG()).
							FontSize(12 * scale / theme.DefaultUIFontSize).
							TextColor(semantic.Icon.Muted).Shrink(0).IgnoreInput(true)
					})
					if open.Clicked() {
						s.apply(appsettings.OpenPlugin(manifest.ID))
					}
				},
				Control: func() {
					ui.Row(c).AlignItems(ui.Center).Gap(theme.Space08.DIPs(s.Theme.UIFontSize)).Children(func() {
						components.Switch{
							Key:      "plugin-enabled-" + manifest.ID,
							Label:    locales.PluginsEnableNamed(name),
							Selected: item.Enabled,
							Disabled: !data.Enabled,
							Animate:  s.motion(c),
							Action: func(on bool) {
								s.apply(appsettings.SetPluginEnabled(manifest.ID, on))
							},
						}.View(c, semantic)
						components.IconButton{
							Key:     "plugin-remove-" + manifest.ID,
							Label:   locales.PluginsRemoveNamed(name),
							Tooltip: locales.PluginsRemove(),
							Icon:    components.IconTrash.SVG(),
							Style:   components.SubtleButton,
							Size:    components.MediumButton,
							Animate: s.motion(c),
							Action: func() {
								s.apply(appsettings.RemovePlugin(manifest.ID))
							},
						}.View(c, semantic)
					})
				},
			}.View(c, semantic)
		}
		s.pluginNotice(c, semantic, notice)
	})
}

// pluginPanel is one installed plugin's own page: what it is, what it may
// reach, and the options its policy declares, drawn as the Editor's card
// draws them.
func (s *State) pluginPanel(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	detail := data.Detail
	if detail == nil {
		return
	}
	scale := s.Theme.UIFontSize
	name := detail.Name
	if name == "" {
		name = detail.ID
	}
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeEnable, appsettings.PluginNoticeRemove)
	inset := theme.Space04.DIPs(scale)
	animate := s.motion(c)

	if data.DetailAccess {
		s.pluginAccessPage(c, semantic, detail, animate)
		return
	}

	ui.Row(c).WidthPercent(100).PaddingX(inset).Children(func() {
		components.Button{
			Key:     "plugin-back",
			Label:   locales.PluginsBackToList(),
			Style:   components.SubtleButton,
			Size:    components.MediumButton,
			Animate: animate,
			Action:  func() { s.apply(appsettings.ClosePlugin()) },
		}.View(c, semantic)
	})
	s.pluginNotice(c, semantic, notice)

	// The header sits outside any card: the plugin is the page's subject,
	// its name a headline, the enable switch and remove beside it, and the
	// metadata and description a step down. Sections follow as their own
	// cards, so the panel reads as levels rather than one flat list.
	ui.Column(c).WidthPercent(100).PaddingX(inset).Gap(theme.Space04.DIPs(scale)).Children(func() {
		ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Gap(theme.Space16.DIPs(scale)).Children(func() {
			ui.Text(c, name).Font(theme.UIFontFamily).
				FontSize(theme.HeadlineXLarge.Size(scale)).
				FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
				TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
			ui.Row(c).AlignItems(ui.Center).Gap(theme.Space08.DIPs(scale)).Shrink(0).Children(func() {
				components.Switch{
					Key:      "plugin-panel-enabled-" + detail.ID,
					Label:    locales.PluginsEnableNamed(name),
					Selected: detail.Enabled,
					Disabled: !data.Enabled,
					Animate:  animate,
					Action:   func(on bool) { s.apply(appsettings.SetPluginEnabled(detail.ID, on)) },
				}.View(c, semantic)
				components.MenuButton{
					Key:     "plugin-panel-more-" + detail.ID,
					Label:   locales.PluginsRemoveNamed(name),
					Icon:    components.IconMore.SVG(),
					Animate: animate,
					Build: func(m *ui.Menu) {
						if components.MenuItem(m.Item(locales.PluginsRemove()), components.IconTrash).Danger().Chosen() {
							s.apply(appsettings.RemovePlugin(detail.ID))
						}
					},
				}.View(c, semantic)
			})
		})
		meta := locales.PluginsByAuthor(detail.Author, detail.Version)
		if detail.License != "" {
			meta += " · " + detail.License
		}
		components.Label(c, meta, theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
		if detail.Description != "" {
			components.Label(c, detail.Description, theme.TextDefault, semantic.Text.Default).WidthPercent(100).MinWidth(0)
		}
		if detail.Homepage != "" {
			s.pluginHomepage(c, semantic, detail.Homepage)
		}
	})

	sectionGap := theme.Space16.DIPs(scale)
	ui.Column(c).WidthPercent(100).Padding(sectionGap, 0, 0, 0).Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{Label: locales.PluginsAccess()}.View(c, semantic)
		components.SettingGroup{
			Key: "plugin-access-" + detail.ID, Label: locales.PluginsAccess(),
			Children: func() {
				components.SettingRow{
					Label:       locales.PluginsAccess(),
					Description: pluginAccessSummary(detail),
					Last:        true,
					Control: func() {
						components.IconButton{
							Key:     "plugin-access-open-" + detail.ID,
							Label:   locales.PluginsAccess(),
							Icon:    components.IconChevronRight.SVG(),
							Style:   components.SubtleButton,
							Size:    components.CompactButton,
							Animate: animate,
							Action:  func() { s.apply(appsettings.OpenPluginAccess()) },
						}.View(c, semantic)
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)
	})

	if len(detail.Options) > 0 {
		ui.Column(c).WidthPercent(100).Padding(sectionGap, 0, 0, 0).Gap(theme.Space08.DIPs(scale)).Children(func() {
			components.SectionHeader{Label: locales.PluginsOptions()}.View(c, semantic)
			components.SettingGroup{
				Key: "plugin-options-" + detail.ID, Label: locales.PluginsOptions(),
				Children: func() {
					for i, option := range detail.Options {
						host := "option-" + option.Key
						label := s.spell(option.Label)
						components.SettingRow{
							Label: label, Last: i == len(detail.Options)-1,
							LabelText: func() {
								s.phrase(c, semantic, host, option.Label, theme.TextDefault, semantic.Text.Default)
							},
							DescriptionText: func() {
								if option.Description != "" {
									s.phrase(c, semantic, host, option.Description, theme.TextSmall, semantic.Text.Muted)
								}
							},
							Control: func() { s.optionControl(c, semantic, option, label, animate) },
						}.View(c, semantic)
					}
				},
			}.View(c, semantic)
		})
	}

	if len(detail.Services) > 0 {
		ui.Column(c).WidthPercent(100).Padding(sectionGap, 0, 0, 0).Gap(theme.Space08.DIPs(scale)).Children(func() {
			components.SectionHeader{Label: locales.PluginsServices()}.View(c, semantic)
			components.SettingGroup{
				Key: "plugin-services-" + detail.ID, Label: locales.PluginsServices(),
				Children: func() {
					for i, service := range detail.Services {
						label := service.Label
						if label == "" {
							label = service.Handler
						}
						description := ""
						if service.RunsWhileHidden {
							description = locales.PluginsRunsWhileHidden()
						}
						components.SettingRow{
							Label: label, Description: description, Last: i == len(detail.Services)-1,
							Control: func() {
								components.Button{
									Key:      "plugin-service-run-" + detail.ID + "-" + service.Handler,
									Label:    locales.PluginsRunNow(),
									Style:    components.OutlinedButton,
									Size:     components.CompactButton,
									Disabled: !detail.Enabled,
									Animate:  animate,
									Action: func() {
										s.apply(appsettings.RunPluginService(detail.ID, service.Handler))
									},
								}.View(c, semantic)
							},
						}.View(c, semantic)
					}
				},
			}.View(c, semantic)
		})
	}

	if detail.Showcase != nil {
		ui.Column(c).WidthPercent(100).Padding(sectionGap, 0, 0, 0).Children(func() {
			s.policyShowcase(c, semantic, appsettings.Policy{
				ID: "js." + detail.ID, Enabled: detail.Enabled, Showcase: detail.Showcase,
			})
		})
	}
}

// pluginAccessPage is the selected plugin's access subpage: a back action
// to the panel, the access heading, and the granted capabilities as rows.
func (s *State) pluginAccessPage(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	inset := theme.Space04.DIPs(scale)
	ui.Row(c).WidthPercent(100).PaddingX(inset).Children(func() {
		components.Button{
			Key:     "plugin-access-back",
			Label:   detail.Name,
			Style:   components.SubtleButton,
			Size:    components.MediumButton,
			Animate: animate,
			Action:  func() { s.apply(appsettings.ClosePluginAccess()) },
		}.View(c, semantic)
	})
	ui.Column(c).WidthPercent(100).PaddingX(inset).Gap(theme.Space04.DIPs(scale)).Children(func() {
		ui.Text(c, locales.PluginsAccess()).Font(theme.UIFontFamily).
			FontSize(theme.HeadlineXLarge.Size(scale)).
			FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
			TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
		components.Label(c, detail.Name, theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	})
	ui.Column(c).WidthPercent(100).Padding(theme.Space16.DIPs(scale), 0, 0, 0).Children(func() {
		components.SettingGroup{
			Key: "plugin-access-page-" + detail.ID, Label: locales.PluginsAccess(),
			Children: func() {
				rows := pluginAccessRows(detail)
				for i, row := range rows {
					components.SettingRow{Label: row, Last: i == len(rows)-1}.View(c, semantic)
				}
			},
		}.View(c, semantic)
	})
}

// pluginAccessRows lists the granted capabilities as full sentences.
func pluginAccessRows(detail *appsettings.PluginDetail) []string {
	var rows []string
	if len(detail.Granted.Network) > 0 {
		rows = append(rows, locales.PluginsGrantedNetwork(strings.Join(detail.Granted.Network, ", ")))
	}
	if detail.Granted.Storage {
		rows = append(rows, locales.PluginsGrantedStorage())
	}
	if detail.RunsWhileHidden {
		rows = append(rows, locales.PluginsRunsWhileHidden())
	}
	if len(rows) == 0 {
		rows = append(rows, locales.PluginsNoAccess())
	}
	return rows
}

// pluginAccessSummary is the short value beside the access row.
func pluginAccessSummary(detail *appsettings.PluginDetail) string {
	if len(detail.Granted.Network) > 0 {
		return strings.Join(detail.Granted.Network, ", ")
	}
	if detail.Granted.Storage {
		return locales.PluginsGrantedStorage()
	}
	return locales.PluginsNoAccess()
}

// pluginHomepage is the plugin's homepage as an accent link-button on its
// own row, with the external-link mark, so the way out to the plugin's
// pages is a destination rather than a line of metadata.
func (s *State) pluginHomepage(c *ui.Context, semantic theme.Theme, homepage string) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	label := locales.PluginsOpenHomepage()
	ui.Row(c).WidthPercent(100).MinWidth(0).Margin(theme.Space04.DIPs(scale), 0, 0, 0).Children(func() {
		link := ui.ButtonBase(c.Key("plugin-homepage")).Role(ui.RoleLink).Label(label).
			Height(metrics.Height).
			Padding(0, theme.Space16.DIPs(scale), 0, theme.Space12.DIPs(scale)).
			Radius(metrics.Radius).AlignItems(ui.Center).
			Gap(theme.Space08.DIPs(scale)).KeepFocus().Shrink(0)
		hover := components.HoverAmount(link, link.Hovered(), s.motion(c))
		link.Background(components.Blend(semantic.Accent.Tint, semantic.Accent.Foreground, 0.12*hover))
		link.Children(func() {
			ui.Icon(c, components.IconExternalLink.SVG()).FontSize(metrics.RowIcon).
				TextColor(semantic.Accent.Foreground).Shrink(0)
			components.CenteredLabel(c, label, theme.TextDefault, semantic.Accent.Foreground).Shrink(0)
		})
		if link.Clicked() && s.UpdateOpenURL != nil {
			s.UpdateOpenURL(homepage)
		}
	})
}

func (s *State) pluginsBrowseSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeBrowse)
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && approval.Entry.Source == plugins.SourceGitHub {
		// A discovered entry's approval belongs under its own subsection.
		approval = nil
	}
	s.section(c, semantic, sec, func() {
		rows := len(data.Browse)
		components.SettingRow{
			Label:       locales.PluginsBrowseAvailable(),
			Description: locales.PluginsBrowseAvailableDescription(),
			Control: func() {
				components.Button{
					Key:     "plugins-refresh",
					Label:   locales.PluginsRefresh(),
					Style:   components.OutlinedButton,
					Size:    components.MediumButton,
					Animate: s.motion(c),
					Action: func() {
						s.apply(appsettings.BrowsePlugins())
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)
		if data.Sources == 0 {
			components.SettingRow{
				Label:       locales.PluginsNoSources(),
				Description: locales.PluginsNoSourcesDescription(),
				Last:        notice == nil,
			}.View(c, semantic)
			s.pluginNotice(c, semantic, notice)
			return
		}
		if approval != nil {
			s.pluginApproval(c, semantic, approval, rows == 0 && notice == nil)
		}
		switch {
		case rows > 0 || notice != nil:
		case !data.Browsed:
			components.SettingRow{
				Label:       locales.PluginsBrowseEmpty(),
				Description: locales.PluginsBrowseEmptyDescription(),
				Last:        true,
			}.View(c, semantic)
		default:
			components.SettingRow{
				Label:       locales.PluginsBrowseNothing(),
				Description: locales.PluginsBrowseNothingDescription(),
				Last:        true,
			}.View(c, semantic)
		}
		for index, item := range data.Browse {
			s.pluginListingRow(c, semantic, item, index == len(data.Browse)-1 && notice == nil, approval)
		}
		s.pluginNotice(c, semantic, notice)
	})
	s.pluginsCommunitySection(c, semantic, data)
}

// pluginsCommunitySection is Browse's second tier: the plugins a GitHub
// scan found, marked unreviewed, under their own heading and card.
func (s *State) pluginsCommunitySection(c *ui.Context, semantic theme.Theme, data appsettings.PluginsData) {
	scale := s.Theme.UIFontSize
	notice := pluginNoticeOf(data.DiscoverNotice, appsettings.PluginNoticeDiscover)
	approval := pluginApprovalOf(data.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && approval.Entry.Source != plugins.SourceGitHub {
		approval = nil
	}
	ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space08.DIPs(scale), 0, 0, 0).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{
			Label:       locales.PluginsDiscovered(),
			Description: locales.PluginsDiscoveredDescription(),
		}.View(c, semantic)
		components.SettingGroup{
			Key: "settings-group-plugins-community", Label: locales.PluginsDiscovered(),
			Children: func() {
				if len(data.Discovered) == 0 && notice == nil && approval == nil {
					label, description := locales.PluginsDiscoverEmpty(), locales.PluginsDiscoverEmptyDescription()
					if data.Browsed {
						label, description = locales.PluginsDiscoverNothing(), locales.PluginsDiscoverNothingDescription()
					}
					components.SettingRow{Label: label, Description: description, Last: true}.View(c, semantic)
					return
				}
				if approval != nil {
					s.pluginApproval(c, semantic, approval, len(data.Discovered) == 0 && notice == nil)
				}
				for index, item := range data.Discovered {
					s.pluginListingRow(c, semantic, item, index == len(data.Discovered)-1 && notice == nil, approval)
				}
				s.pluginNotice(c, semantic, notice)
			},
		}.View(c, semantic)
	})
}

// pluginListingRow is one registry or discovered entry: its name, badges,
// metadata, repository, and the install or update it offers.
func (s *State) pluginListingRow(c *ui.Context, semantic theme.Theme, item appsettings.PluginListing, last bool, approval *appsettings.PluginApproval) {
	name := item.Entry.Name
	if name == "" {
		name = item.Entry.ID
	}
	withdrawn := item.Version.Yanked
	components.SettingRow{
		Label: name,
		Last:  last,
		LabelText: func() {
			components.Label(c, name, theme.TextDefault, semantic.Text.Default).MinWidth(0)
			if item.Installed {
				s.pluginBadge(c, semantic, locales.PluginsInstalledBadge(),
					semantic.Accent.Foreground, semantic.Accent.Tint)
			}
			if item.Entry.Source == plugins.SourceGitHub {
				s.pluginBadge(c, semantic, locales.PluginsUnreviewed(),
					semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
			}
			if withdrawn {
				s.pluginBadge(c, semantic, locales.PluginsWithdrawn(),
					semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
			}
		},
		DescriptionText: func() {
			s.pluginMeta(c, semantic, item.Entry.Author, item.Version.Version)
			if item.Entry.Description != "" {
				components.Label(c, item.Entry.Description, theme.TextSmall, semantic.Text.Muted).
					WidthPercent(100).MinWidth(0)
			}
			s.pluginRepo(c, semantic, item.Entry.ID, item.Entry.Repo)
			if withdrawn {
				components.Label(c, locales.PluginsWithdrawnDescription(), theme.TextXSmall,
					semantic.Status.Warning.Foreground).WidthPercent(100).MinWidth(0)
			}
		},
		Control: func() {
			if withdrawn || (approval != nil && approval.ID == item.Entry.ID) {
				return
			}
			label := locales.PluginsInstall()
			key := "plugin-install-" + item.Entry.ID
			if item.Installed {
				if !item.Update {
					return
				}
				label = locales.PluginsUpdate()
				key = "plugin-update-" + item.Entry.ID
			}
			components.Button{
				Key:     key,
				Label:   label,
				Style:   components.OutlinedButton,
				Size:    components.MediumButton,
				Animate: s.motion(c),
				Action: func() {
					s.apply(appsettings.InstallPlugin(item.Entry, item.Version))
				},
			}.View(c, semantic)
		},
	}.View(c, semantic)
}

// pluginRepo is a listing's repository as a small external link under its
// description.
func (s *State) pluginRepo(c *ui.Context, semantic theme.Theme, id, repo string) {
	if repo == "" {
		return
	}
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	label := locales.PluginsOpenRepo(displayRepo(repo))
	ui.Row(c).WidthPercent(100).MinWidth(0).Children(func() {
		link := ui.ButtonBase(c.Key("plugin-repo-" + id)).Role(ui.RoleLink).Label(label).
			Height(metrics.InlineHeight).Padding(0).Gap(theme.Space04.DIPs(scale)).
			AlignItems(ui.Center).KeepFocus().Cursor(ui.CursorPointer).Shrink(0)
		hover := components.HoverAmount(link, link.Hovered(), s.motion(c))
		ink := semantic.Text.Muted.Mix(semantic.Accent.Foreground, hover)
		link.Children(func() {
			ui.Icon(c, components.IconExternalLink.SVG()).FontSize(metrics.InlineIcon).
				TextColor(ink).Shrink(0)
			components.CenteredLabel(c, displayRepo(repo), theme.TextXSmall, ink).Shrink(0)
		})
		if link.Clicked() && s.UpdateOpenURL != nil {
			s.UpdateOpenURL(repo)
		}
	})
}

// displayRepo is a repository URL as a listing shows it: no scheme, no
// trailing slash.
func displayRepo(repo string) string {
	repo = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(repo, "https://"), "http://"), "/")
	return strings.TrimPrefix(repo, "www.")
}

func (s *State) pluginsDeveloperSection(c *ui.Context, semantic theme.Theme, sec Section) {
	notice := pluginNoticeOf(s.Data.Plugins.Notice, appsettings.PluginNoticeLoad)
	approval := pluginApprovalOf(s.Data.Plugins.Pending, appsettings.PluginApprovalLoad)
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	animate := s.motion(c)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsFolder(),
			Description: locales.PluginsFolderDescription(),
			Last:        notice == nil && approval == nil,
			Footer: func() {
				ui.Row(c).WidthPercent(100).MinWidth(0).
					Padding(0, inset, theme.Space12.DIPs(scale), inset).
					AlignItems(ui.Center).Gap(theme.Space08.DIPs(scale)).Children(func() {
					ui.Box(c).Grow(1).MinWidth(0).Children(func() {
						components.TextField{
							Key:         "plugin-folder",
							Label:       locales.PluginsFolder(),
							Placeholder: locales.PluginsFolderPlaceholder(),
							Value:       &s.pluginPath,
							ClearIcon:   components.IconClose.SVG(),
							Animate:     animate,
						}.View(c, semantic)
					})
					components.Button{
						Key:      "plugin-load",
						Label:    locales.PluginsLoad(),
						Style:    components.PrimaryButton,
						Size:     components.MediumButton,
						Disabled: strings.TrimSpace(s.pluginPath) == "",
						Animate:  animate,
						Action: func() {
							s.apply(appsettings.LoadPluginDir(strings.TrimSpace(s.pluginPath)))
						},
					}.View(c, semantic)
				})
			},
		}.View(c, semantic)
		if approval != nil {
			s.pluginApproval(c, semantic, approval, notice == nil)
		}
		s.pluginNotice(c, semantic, notice)
	})
}

// pluginGranted names what an installed plugin was granted, as a compact
// line under its description.
func (s *State) pluginGranted(c *ui.Context, semantic theme.Theme, granted plugins.Capabilities) {
	if len(granted.Network) > 0 {
		components.Label(c, locales.PluginsGrantedNetwork(strings.Join(granted.Network, ", ")),
			theme.TextXSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	}
	if granted.Storage {
		components.Label(c, locales.PluginsGrantedStorage(), theme.TextXSmall,
			semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	}
}

// pluginApproval asks the person to approve what a plugin would be
// granted: the network hosts it may reach, the notebook it may read, and
// the decision.
func (s *State) pluginApproval(c *ui.Context, semantic theme.Theme, approval *appsettings.PluginApproval, last bool) {
	name := approval.Name
	if name == "" {
		name = approval.ID
	}
	badge := locales.PluginsAccess()
	if approval.Update {
		badge = locales.PluginsUpdate()
	}
	components.SettingRow{
		Label: name,
		Last:  last,
		LabelText: func() {
			components.Label(c, name, theme.TextDefault, semantic.Text.Default).MinWidth(0)
			s.pluginBadge(c, semantic, badge,
				semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
		},
		DescriptionText: func() {
			if approval.Version != "" {
				s.pluginMeta(c, semantic, "", approval.Version)
			}
			hosts := strings.Join(approval.Network, ", ")
			switch {
			case approval.Update && len(approval.Network) > 0:
				components.Label(c, locales.PluginsUpdateAccessNetwork(hosts),
					theme.TextSmall, semantic.Text.Default).WidthPercent(100).MinWidth(0)
			case len(approval.Network) > 0:
				components.Label(c, locales.PluginsAccessNetwork(hosts),
					theme.TextSmall, semantic.Text.Default).WidthPercent(100).MinWidth(0)
			}
			if approval.Storage {
				text := locales.PluginsAccessStorage()
				if approval.Update {
					text = locales.PluginsUpdateAccessStorage()
				}
				components.Label(c, text, theme.TextSmall,
					semantic.Text.Default).WidthPercent(100).MinWidth(0)
			}
		},
		Control: func() {
			ui.Row(c).AlignItems(ui.Center).Gap(theme.Space08.DIPs(s.Theme.UIFontSize)).Children(func() {
				components.Button{
					Key:     "plugin-approval-cancel",
					Label:   locales.Cancel(),
					Style:   components.SubtleButton,
					Size:    components.MediumButton,
					Animate: s.motion(c),
					Action: func() {
						s.apply(appsettings.CancelPlugin())
					},
				}.View(c, semantic)
				components.Button{
					Key:     "plugin-approval-confirm",
					Label:   locales.PluginsConfirm(),
					Style:   components.PrimaryButton,
					Size:    components.MediumButton,
					Animate: s.motion(c),
					Action: func() {
						s.apply(appsettings.ConfirmPlugin(*approval))
					},
				}.View(c, semantic)
			})
		},
	}.View(c, semantic)
}

func pluginApprovalOf(pending *appsettings.PluginApproval, kind appsettings.PluginApprovalKind) *appsettings.PluginApproval {
	if pending == nil || pending.Kind != kind {
		return nil
	}
	return pending
}

func (s *State) pluginMeta(c *ui.Context, semantic theme.Theme, author, version string) {
	meta := locales.PluginsVersion(version)
	if author != "" {
		meta = locales.PluginsByAuthor(author, version)
	}
	components.Label(c, meta, theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
}

func (s *State) pluginBadge(c *ui.Context, semantic theme.Theme, label string, foreground, background ui.Color) {
	components.BadgeFrame(ui.Row(c), s.Theme.UIFontSize).Background(background).Children(func() {
		components.CenteredLabel(c, label, theme.TextXSmall, foreground)
	})
}

func (s *State) pluginNotice(c *ui.Context, semantic theme.Theme, notice *appsettings.PluginNotice) {
	if notice == nil {
		return
	}
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	ui.Column(c).Key("plugin-notice-"+notice.Title).Role(ui.RoleAlert).
		WidthPercent(100).MinWidth(0).
		Padding(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), inset).
		Gap(theme.Space04.DIPs(scale)).
		Background(semantic.Status.Danger.Background).Children(func() {
		ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).
			Gap(theme.Space06.DIPs(scale)).Children(func() {
			ui.Icon(c, components.IconWarning.SVG()).
				FontSize(14 * scale / theme.DefaultUIFontSize).
				TextColor(semantic.Status.Danger.Foreground).Shrink(0)
			components.Label(c, notice.Title, theme.TextSmall, semantic.Status.Danger.Foreground).
				FontWeight(600).MinWidth(0)
		})
		if notice.Detail != "" {
			components.Label(c, notice.Detail, theme.TextXSmall, semantic.Status.Danger.Foreground).
				WidthPercent(100).MinWidth(0)
		}
	})
}

func pluginNoticeOf(notice *appsettings.PluginNotice, kinds ...appsettings.PluginNoticeKind) *appsettings.PluginNotice {
	if notice == nil || !slices.Contains(kinds, notice.Kind) {
		return nil
	}
	return notice
}
