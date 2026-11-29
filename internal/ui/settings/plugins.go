package settings

import (
	"slices"
	"strings"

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
	installedWords := locales.PluginsInstalled() + " " + locales.PluginsInstalledDescription() +
		" " + locales.PluginsNone() + " " + locales.PluginsNoneDescription()
	for _, item := range data.Installed {
		installedWords += " " + item.Manifest.Name + " " + item.Manifest.ID + " " +
			item.Manifest.Author + " " + item.Manifest.Version + " " + item.Manifest.Description
	}
	browseWords := locales.PluginsBrowse() + " " + locales.PluginsBrowseDescription() +
		" " + locales.PluginsNoSources() + " " + locales.PluginsNoSourcesDescription() +
		" " + locales.PluginsBrowseEmpty() + " " + locales.PluginsBrowseEmptyDescription() +
		" " + locales.PluginsRefresh()
	for _, item := range data.Browse {
		browseWords += " " + item.Entry.Name + " " + item.Entry.ID + " " + item.Entry.Author + " " +
			item.Entry.Description + " " + item.Version.Version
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
			words: locales.PluginsDeveloper() + " " + locales.PluginsDeveloperDescription() + " " +
				locales.PluginsFolder() + " " + locales.PluginsFolderDescription() + " " +
				locales.PluginsLoad() + " " + locales.PluginsKeywords(),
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
	switch sec.Key {
	case pluginsInstalledKey:
		s.pluginsInstalled(c, semantic, sec)
	case pluginsBrowseKey:
		s.pluginsBrowseSection(c, semantic, sec)
	case pluginsDeveloperKey:
		s.pluginsDeveloperSection(c, semantic, sec)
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
			components.SettingRow{
				Label: name,
				Last:  last,
				LabelText: func() {
					components.Label(c, name, theme.TextDefault, semantic.Text.Default).MinWidth(0)
					if item.Verified {
						s.pluginBadge(c, semantic, locales.PluginsVerified(),
							semantic.Status.Success.Foreground, semantic.Status.Success.Background)
					} else {
						s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
							semantic.Text.Muted, semantic.Surface.Inset)
					}
				},
				DescriptionText: func() {
					s.pluginMeta(c, semantic, manifest.Author, manifest.Version)
					if manifest.Description != "" {
						components.Label(c, manifest.Description, theme.TextSmall, semantic.Text.Muted).
							WidthPercent(100).MinWidth(0)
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

func (s *State) pluginsBrowseSection(c *ui.Context, semantic theme.Theme, sec Section) {
	data := s.Data.Plugins
	notice := pluginNoticeOf(data.Notice, appsettings.PluginNoticeBrowse)
	s.section(c, semantic, sec, func() {
		if data.Sources == 0 {
			components.SettingRow{
				Label:       locales.PluginsNoSources(),
				Description: locales.PluginsNoSourcesDescription(),
				Last:        notice == nil,
			}.View(c, semantic)
			s.pluginNotice(c, semantic, notice)
			return
		}
		rows := len(data.Browse)
		components.SettingRow{
			Label:       locales.PluginsBrowseAvailable(),
			Description: locales.PluginsBrowseAvailableDescription(),
			Last:        rows == 0 && notice == nil,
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
			item := item
			last := index == len(data.Browse)-1 && notice == nil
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
					if withdrawn {
						components.Label(c, locales.PluginsWithdrawnDescription(), theme.TextXSmall,
							semantic.Status.Warning.Foreground).WidthPercent(100).MinWidth(0)
					}
				},
				Control: func() {
					if item.Installed || withdrawn {
						return
					}
					components.Button{
						Key:     "plugin-install-" + item.Entry.ID,
						Label:   locales.PluginsInstall(),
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
		s.pluginNotice(c, semantic, notice)
	})
}

func (s *State) pluginsDeveloperSection(c *ui.Context, semantic theme.Theme, sec Section) {
	notice := pluginNoticeOf(s.Data.Plugins.Notice, appsettings.PluginNoticeLoad)
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	animate := s.motion(c)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.PluginsFolder(),
			Description: locales.PluginsFolderDescription(),
			Last:        notice == nil,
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
		s.pluginNotice(c, semantic, notice)
	})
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
