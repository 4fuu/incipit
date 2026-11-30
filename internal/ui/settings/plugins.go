package settings

import (
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// pluginDetailPage is one listing's full page: its identity and versions,
// the actions it offers, its README, and the way to its access and
// options.
func (s *State) pluginDetailPage(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	animate := s.motion(c)
	switch s.Data.Plugins.Subpage {
	case appsettings.PluginSubpageAccess:
		s.pluginAccessPage(c, semantic, detail, animate)
		return
	case appsettings.PluginSubpageOptions:
		s.pluginOptionsPage(c, semantic, detail, animate)
		return
	}
	s.pluginBack(c, semantic, "plugin-back", pluginBackLabel(s.Data.Plugins), animate, func() {
		s.apply(appsettings.ClosePlugin())
	})
	ui.Column(c).WidthPercent(100).MinWidth(0).PaddingX(inset).
		Gap(theme.Space12.DIPs(scale)).Children(func() {
		ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
			Gap(theme.Space08.DIPs(scale)).Children(func() {
			ui.Text(c, pluginDetailName(detail)).Font(theme.UIFontFamily).
				FontSize(theme.HeadlineXLarge.Size(scale)).
				FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
				TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
			if detail.Installed {
				s.pluginBadge(c, semantic, locales.PluginsInstalledBadge(),
					semantic.Accent.Foreground, semantic.Accent.Tint)
			}
			if detail.Entry.Source == plugins.SourceGitHub {
				s.pluginBadge(c, semantic, locales.PluginsUnreviewed(),
					semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
			}
			if detail.Installed && !detail.Verified {
				s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
					semantic.Text.Muted, semantic.Surface.Inset)
			}
			if detail.Release.Yanked {
				s.pluginBadge(c, semantic, locales.PluginsWithdrawn(),
					semantic.Status.Warning.Foreground, semantic.Status.Warning.Background)
			}
		})
		s.pluginDetailMeta(c, semantic, detail)
		s.pluginDetailActions(c, semantic, detail, animate)
		s.pluginDetailLinks(c, semantic, detail, animate)
		if detail.Entry.Description != "" {
			components.Label(c, detail.Entry.Description, theme.TextDefault, semantic.Text.Default).
				WidthPercent(100).MinWidth(0)
		}
		if s.Data.Plugins.Loading {
			ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
				Gap(theme.Space08.DIPs(scale)).Busy(true).Children(func() {
				components.Label(c, locales.PluginsFetching(), theme.TextSmall, semantic.Text.Muted).Shrink(0)
				components.Button{
					Key:     "plugin-detail-cancel",
					Label:   locales.Cancel(),
					Style:   components.OutlinedButton,
					Size:    components.MediumButton,
					Animate: animate,
					Action:  func() { s.apply(appsettings.CancelPlugin()) },
				}.View(c, semantic)
			})
		}
	})
	s.pluginNotice(c, semantic, pluginNoticeOf(s.Data.Plugins.Notice,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable))
	if approval := pluginApprovalOf(s.Data.Plugins.Pending, appsettings.PluginApprovalInstall); approval != nil &&
		approval.Entry.Origin == detail.Entry.Origin && approval.ID == detail.Entry.ID {
		ui.Column(c).WidthPercent(100).Padding(theme.Space12.DIPs(scale), inset, 0, inset).Children(func() {
			s.pluginApproval(c, semantic, approval, false, s.Data.Plugins.Loading)
		})
	}
	s.pluginReadme(c, semantic, detail)
	s.pluginDetailNav(c, semantic, detail, animate)
	s.pluginServices(c, semantic, detail, animate)
	if detail.Showcase != nil {
		ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space16.DIPs(scale), inset, 0, inset).Children(func() {
			s.policyShowcase(c, semantic, appsettings.Policy{
				ID: "js." + detail.Entry.ID, Enabled: detail.Enabled, Showcase: detail.Showcase,
			})
		})
	}
	if c.Shortcut(0, ui.KeyEscape) {
		s.apply(appsettings.ClosePlugin())
	}
}

// pluginBackLabel names where a detail page returns: the market it was
// opened from, or the category's management cards.
func pluginBackLabel(data appsettings.PluginsData) string {
	if data.Market {
		return locales.PluginsMarket()
	}
	return locales.PluginsBackToList()
}

// pluginDetailMeta is a detail page's author, stars, update time and both
// versions, the available release beside the installed one.
func (s *State) pluginDetailMeta(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	var parts []string
	if detail.Entry.Author != "" {
		parts = append(parts, locales.PluginsBy(detail.Entry.Author))
	}
	if detail.Entry.Stars > 0 || detail.Release.Version != "" {
		parts = append(parts, locales.PluginsStars(detail.Entry.Stars))
	}
	if detail.Entry.License != "" {
		parts = append(parts, detail.Entry.License)
	}
	if detail.Release.Version != "" {
		parts = append(parts, locales.PluginsVersion(detail.Release.Version))
	}
	if detail.Installed && detail.InstalledVersion != "" {
		parts = append(parts, locales.PluginsInstalledVersion(detail.InstalledVersion))
	}
	if len(parts) == 0 {
		return
	}
	components.Label(c, strings.Join(parts, " · "), theme.TextSmall, semantic.Text.Muted).
		WidthPercent(100).MinWidth(0)
}

// pluginDetailActions are the page's actions. Install, update and enable
// share the accent, one at a time; the rest stay quiet.
func (s *State) pluginDetailActions(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	accented := false
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		if detail.Release.Version != "" && !detail.Release.Yanked && (!detail.Installed || detail.Update) {
			label := locales.PluginsInstall()
			key := "plugin-detail-install"
			if detail.Installed {
				label = locales.PluginsUpdate()
				key = "plugin-detail-update"
			}
			components.Button{
				Key:      key,
				Label:    label,
				Style:    components.PrimaryButton,
				Size:     components.MediumButton,
				Disabled: s.Data.Plugins.Loading,
				Animate:  animate,
				Action: func() {
					s.apply(appsettings.InstallPlugin(detail.Entry, detail.Release))
				},
			}.View(c, semantic)
			accented = true
		}
		if detail.Installed {
			label, key := locales.PluginsDisableAction(), "plugin-detail-disable"
			style := components.OutlinedButton
			if !detail.Enabled {
				label, key = locales.PluginsEnableAction(), "plugin-detail-enable"
				if !accented {
					style = components.PrimaryButton
					accented = true
				}
			}
			components.Button{
				Key:      key,
				Label:    label,
				Style:    style,
				Size:     components.MediumButton,
				Disabled: !s.Data.Plugins.Enabled && !detail.Enabled,
				Animate:  animate,
				Action: func() {
					s.apply(appsettings.SetPluginEnabled(detail.Entry.ID, !detail.Enabled))
				},
			}.View(c, semantic)
			if len(detail.Options) > 0 {
				components.Button{
					Key:     "plugin-detail-options",
					Label:   locales.PluginsOptions(),
					Style:   components.OutlinedButton,
					Size:    components.MediumButton,
					Animate: animate,
					Action:  func() { s.apply(appsettings.OpenPluginOptions()) },
				}.View(c, semantic)
			}
			components.Button{
				Key:     "plugin-detail-uninstall",
				Label:   locales.PluginsUninstall(),
				Style:   components.DestructiveButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action: func() {
					s.apply(appsettings.RemovePlugin(detail.Entry.ID))
				},
			}.View(c, semantic)
		}
	})
}

// pluginDetailLinks are the page's destinations, quiet beside the
// actions: the author, repository, last update, homepage and funding.
func (s *State) pluginDetailLinks(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		Gap(theme.Space12.DIPs(scale)).Children(func() {
		if detail.Entry.AuthorURL != "" && detail.Entry.Author != "" {
			s.pluginLink(c, semantic, "plugin-author", locales.PluginsBy(detail.Entry.Author),
				detail.Entry.AuthorURL, animate)
		}
		if detail.Entry.Repo != "" {
			s.pluginLink(c, semantic, "plugin-repo", displayRepo(detail.Entry.Repo),
				detail.Entry.Repo, animate)
		}
		if updated := pluginUpdatedAt(detail.Entry.UpdatedAt); updated != "" {
			label := locales.PluginsLastUpdated(updated)
			if detail.Entry.Repo != "" {
				s.pluginLink(c, semantic, "plugin-updated", label,
					strings.TrimSuffix(detail.Entry.Repo, "/")+"/commits", animate)
			} else {
				components.Label(c, label, theme.TextXSmall, semantic.Text.Muted).Shrink(0)
			}
		}
		if detail.Homepage != "" {
			s.pluginLink(c, semantic, "plugin-homepage", locales.PluginsOpenHomepage(),
				detail.Homepage, animate)
		}
		if detail.Entry.FundingURL != "" {
			s.pluginLink(c, semantic, "plugin-donate", locales.PluginsDonate(),
				detail.Entry.FundingURL, animate)
		}
	})
}

// pluginReadme renders the repository's README, or says none is
// available.
func (s *State) pluginReadme(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space16.DIPs(scale), inset, 0, inset).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{Label: locales.PluginsReadme()}.View(c, semantic)
		components.SettingGroup{
			Key: "plugin-readme-" + detailKey(detail), Label: locales.PluginsReadme(),
			Children: func() {
				ui.Column(c).WidthPercent(100).MinWidth(0).Padding(inset).Gap(theme.Space06.DIPs(scale)).
					Children(func() {
						if detail.README == "" {
							components.Label(c, locales.PluginsReadmeEmpty(), theme.TextSmall,
								semantic.Text.Muted).WidthPercent(100).MinWidth(0)
							return
						}
						renderMarkdown(c, semantic, detail.README, scale)
					})
			},
		}.View(c, semantic)
	})
}

// pluginDetailNav is the way from the detail page to its access.
func (s *State) pluginDetailNav(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space16.DIPs(scale), inset, 0, inset).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{Label: locales.PluginsAccess()}.View(c, semantic)
		components.SettingGroup{
			Key: "plugin-detail-nav-" + detailKey(detail), Label: locales.PluginsAccess(),
			Children: func() {
				components.SettingRow{
					Label:       locales.PluginsAccess(),
					Description: pluginAccessSummary(detail),
					Last:        true,
					Control: func() {
						components.IconButton{
							Key:     "plugin-access-open-" + detailKey(detail),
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
}

// pluginServices lists the async services an installed plugin declares,
// each with a Run now action.
func (s *State) pluginServices(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	if len(detail.Services) == 0 {
		return
	}
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space16.DIPs(scale), inset, 0, inset).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		components.SectionHeader{Label: locales.PluginsServices()}.View(c, semantic)
		components.SettingGroup{
			Key: "plugin-services-" + detailKey(detail), Label: locales.PluginsServices(),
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
								Key:      "plugin-service-run-" + detailKey(detail) + "-" + service.Handler,
								Label:    locales.PluginsRunNow(),
								Style:    components.OutlinedButton,
								Size:     components.CompactButton,
								Disabled: !detail.Enabled,
								Animate:  animate,
								Action: func() {
									s.apply(appsettings.RunPluginService(detail.Entry.ID, service.Handler))
								},
							}.View(c, semantic)
						},
					}.View(c, semantic)
				}
			},
		}.View(c, semantic)
	})
}

// pluginAccessPage is the selected plugin's access subpage: a back action
// to its page, the access heading, and the granted capabilities as rows.
func (s *State) pluginAccessPage(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	s.pluginBack(c, semantic, "plugin-access-back", detail.Entry.Name, animate, func() {
		s.apply(appsettings.ClosePluginAccess())
	})
	ui.Column(c).WidthPercent(100).PaddingX(inset).Gap(theme.Space04.DIPs(scale)).Children(func() {
		ui.Text(c, locales.PluginsAccess()).Font(theme.UIFontFamily).
			FontSize(theme.HeadlineXLarge.Size(scale)).
			FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
			TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
		components.Label(c, pluginDetailName(detail), theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	})
	ui.Column(c).WidthPercent(100).Padding(theme.Space16.DIPs(scale), inset, 0, inset).Children(func() {
		components.SettingGroup{
			Key: "plugin-access-page-" + detailKey(detail), Label: locales.PluginsAccess(),
			Children: func() {
				rows := pluginAccessRows(detail)
				for i, row := range rows {
					components.SettingRow{Label: row, Last: i == len(rows)-1}.View(c, semantic)
				}
			},
		}.View(c, semantic)
	})
	if c.Shortcut(0, ui.KeyEscape) {
		s.apply(appsettings.ClosePluginAccess())
	}
}

// pluginOptionsPage is the selected plugin's options subpage: the options
// its policy declares, drawn as the Editor's card draws them.
func (s *State) pluginOptionsPage(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	s.pluginBack(c, semantic, "plugin-options-back", detail.Entry.Name, animate, func() {
		s.apply(appsettings.ClosePluginOptions())
	})
	ui.Column(c).WidthPercent(100).PaddingX(inset).Gap(theme.Space04.DIPs(scale)).Children(func() {
		ui.Text(c, locales.PluginsOptions()).Font(theme.UIFontFamily).
			FontSize(theme.HeadlineXLarge.Size(scale)).
			FixedLineHeight(theme.HeadlineXLarge.Size(scale) * theme.HeadlineLineHeight).
			TextColor(semantic.Text.Heading).FontWeight(600).MinWidth(0)
		components.Label(c, pluginDetailName(detail), theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	})
	ui.Column(c).WidthPercent(100).Padding(theme.Space16.DIPs(scale), inset, 0, inset).Children(func() {
		components.SettingGroup{
			Key: "plugin-options-page-" + detailKey(detail), Label: locales.PluginsOptions(),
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
	if c.Shortcut(0, ui.KeyEscape) {
		s.apply(appsettings.ClosePluginOptions())
	}
}

// pluginBack is a level's way back: a chevron and the level's name. It
// takes the keyboard as the level opens, so Escape and Return are near.
func (s *State) pluginBack(c *ui.Context, semantic theme.Theme, key, label string, animate bool, action func()) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	inset := theme.Space16.DIPs(scale)
	ui.Row(c).WidthPercent(100).MinWidth(0).PaddingX(inset).Children(func() {
		button := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(label).
			Height(metrics.Height).Padding(0, theme.Space12.DIPs(scale), 0, theme.Space04.DIPs(scale)).
			AlignItems(ui.Center).Gap(theme.Space06.DIPs(scale)).
			Radius(metrics.Radius).KeepFocus().Cursor(ui.CursorPointer)
		hover := components.HoverAmount(button, button.Hovered(), animate)
		button.Background(components.Blend(semantic.GhostElement.Background, semantic.GhostElement.Hover, hover))
		fresh := ui.Local(button, "focus", func() bool { return true })
		if *fresh {
			button.Focus()
			*fresh = false
		}
		button.Children(func() {
			ui.Icon(c, components.IconBack.SVG()).FontSize(14 * scale / theme.DefaultUIFontSize).
				TextColor(semantic.Icon.Muted).Shrink(0)
			components.CenteredLabel(c, label, theme.TextSmall, semantic.Text.Default).Shrink(0)
		})
		if button.Clicked() {
			action()
		}
	})
}

// pluginLink is a quiet external link beside the actions.
func (s *State) pluginLink(c *ui.Context, semantic theme.Theme, key, label, url string, animate bool) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	link := ui.ButtonBase(c.Key(key)).Role(ui.RoleLink).Label(label).
		Height(metrics.InlineHeight).Padding(0).Gap(theme.Space04.DIPs(scale)).
		AlignItems(ui.Center).KeepFocus().Cursor(ui.CursorPointer).Shrink(0)
	hover := components.HoverAmount(link, link.Hovered(), animate)
	ink := semantic.Text.Muted.Mix(semantic.Accent.Foreground, hover)
	link.Children(func() {
		ui.Icon(c, components.IconExternalLink.SVG()).FontSize(metrics.InlineIcon).
			TextColor(ink).Shrink(0)
		components.CenteredLabel(c, label, theme.TextXSmall, ink).Shrink(0)
	})
	if link.Clicked() && s.UpdateOpenURL != nil {
		s.UpdateOpenURL(url)
	}
}

// pluginUpdatedAt says when a repository last changed, relative to now.
func pluginUpdatedAt(updatedAt string) string {
	at, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil {
		at, err = time.Parse("2006-01-02", updatedAt)
	}
	if err != nil || at.IsZero() {
		return ""
	}
	ago := time.Since(at)
	if ago < 0 {
		ago = 0
	}
	days := int(ago.Hours() / 24)
	var value float64
	unit := i18n.RelativeMinute
	switch {
	case ago < time.Minute:
		value, unit = 1, i18n.RelativeMinute
	case ago < time.Hour:
		value, unit = float64(max(1, int(ago.Minutes()))), i18n.RelativeMinute
	case days < 1:
		value, unit = float64(max(1, int(ago.Hours()))), i18n.RelativeHour
	case days < 30:
		value, unit = float64(days), i18n.RelativeDay
	case days < 365:
		value, unit = float64(max(1, days/30)), i18n.RelativeMonth
	default:
		value, unit = float64(max(1, days/365)), i18n.RelativeYear
	}
	return i18n.FormatRelativeTime(i18n.Locale(), -value, unit, i18n.RelativeTimeOptions{Auto: true})
}

// detailKey names a detail page's elements by its publisher and id.
func detailKey(detail *appsettings.PluginDetail) string {
	return detail.Entry.ID + "@" + detail.Entry.Origin
}

// pluginDetailName is the page's name, its id where it has none.
func pluginDetailName(detail *appsettings.PluginDetail) string {
	if detail.Entry.Name != "" {
		return detail.Entry.Name
	}
	return detail.Entry.ID
}

// displayRepo is a repository URL as a listing shows it: no scheme, no
// trailing slash.
func displayRepo(repo string) string {
	repo = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(repo, "https://"), "http://"), "/")
	return strings.TrimPrefix(repo, "www.")
}

// pluginApproval asks the person to approve what a plugin would be
// granted: the network hosts it may reach, the notebook it may read, and
// the decision.
func (s *State) pluginApproval(c *ui.Context, semantic theme.Theme, approval *appsettings.PluginApproval, last bool, loading bool) {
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
					Key:      "plugin-approval-confirm",
					Label:    locales.PluginsConfirm(),
					Style:    components.PrimaryButton,
					Size:     components.MediumButton,
					Disabled: loading,
					Animate:  s.motion(c),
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
	if notice == nil {
		return nil
	}
	for _, kind := range kinds {
		if notice.Kind == kind {
			return notice
		}
	}
	return nil
}
