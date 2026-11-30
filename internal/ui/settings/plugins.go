package settings

import (
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// A plugin's scope is its card in the field: its name and description over
// the cards that say what it is, its README, what it was granted, its own
// options, and the services it declares. Nothing here opens another page;
// the field's ribbon is the way in and out.

// pluginScopeBody draws one plugin's scope: its heading, then its cards.
func (s *State) pluginScopeBody(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	components.SectionHeader{Label: pluginDetailName(detail), Description: detail.Entry.Description}.
		View(c, semantic)
	ui.Column(c).WidthPercent(100).MinWidth(0).
		Padding(theme.Space12.DIPs(scale), 0, 0, 0).
		Gap(theme.Space16.DIPs(scale)).Children(func() {
		s.pluginAboutCard(c, semantic, listing, detail)
		s.pluginReadmeCard(c, semantic, detail)
		if detail.Installed {
			s.pluginAccessCard(c, semantic, detail)
		}
		if len(detail.Options) > 0 {
			s.pluginOptionsCard(c, semantic, detail)
		}
		if len(detail.Services) > 0 {
			s.pluginServicesCard(c, semantic, detail)
		}
	})
}

// pluginAboutCard says what the plugin is: its badges, the actions it
// offers, where it lives, and its story.
func (s *State) pluginAboutCard(c *ui.Context, semantic theme.Theme, listing appsettings.PluginListing, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	approval := pluginInstallApproval(s.Data.Plugins, listing)
	notice := pluginNoticeOf(s.Data.Plugins.Notice,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable)
	actions := pluginHasActions(detail)
	links := pluginHasLinks(detail)
	components.SectionHeader{Label: locales.PluginsAbout(), Description: pluginDetailMetaText(detail)}.
		View(c, semantic)
	components.SettingGroup{
		Key: "plugin-about-" + detailKey(detail), Label: locales.PluginsAbout(),
		Children: func() {
			if s.pluginScopeBadges(c, semantic, detail) {
				ui.Row(c).WidthPercent(100).PaddingStart(theme.Space16.DIPs(scale)).Children(func() {
					components.HorizontalDivider(c, semantic, components.VariantDivider)
				})
			}
			if actions {
				components.SettingRow{
					Label:  locales.PluginsActions(),
					Last:   !links,
					Footer: func() { s.pluginScopeActions(c, semantic, detail, animate) },
				}.View(c, semantic)
			}
			if links {
				components.SettingRow{
					Label:  locales.PluginsLinks(),
					Last:   approval == nil,
					Footer: func() { s.pluginScopeLinks(c, semantic, detail, animate) },
				}.View(c, semantic)
			}
			if approval != nil {
				s.pluginApproval(c, semantic, approval, true, s.Data.Plugins.Loading)
			}
			s.pluginNotice(c, semantic, notice)
			if detail.Showcase != nil {
				s.policyShowcase(c, semantic, appsettings.Policy{
					ID: "js." + detail.Entry.ID, Enabled: detail.Enabled, Showcase: detail.Showcase,
				})
			}
		},
	}.View(c, semantic)
}

// pluginScopeBadges are the marks a plugin carries: installed, a developer
// build, an update, unreviewed or withdrawn. It reports whether any stood.
func (s *State) pluginScopeBadges(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) bool {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	developer := detail.Installed && !detail.Verified
	unreviewed := detail.Entry.Source == plugins.SourceGitHub
	withdrawn := detail.Release.Yanked
	if !detail.Installed && !developer && !detail.Update && !unreviewed && !withdrawn {
		return false
	}
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		Padding(theme.Space12.DIPs(scale), inset, 0, inset).
		Gap(theme.Space04.DIPs(scale)).Children(func() {
		if detail.Installed {
			s.pluginBadge(c, semantic, locales.PluginsInstalledBadge(),
				semantic.Accent.Foreground, semantic.Accent.Tint)
		}
		if developer {
			s.pluginBadge(c, semantic, locales.PluginsDeveloper(),
				semantic.Text.Muted, semantic.Surface.Inset)
		}
		if detail.Update {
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

func pluginHasActions(detail *appsettings.PluginDetail) bool {
	if detail.Installed {
		return true
	}
	return detail.Release.Version != "" && !detail.Release.Yanked
}

// pluginScopeActions are the plugin's actions. Install, update and enable
// share the accent, one at a time; the rest stay quiet.
func (s *State) pluginScopeActions(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	accented := false
	ui.Row(c).AlignItems(ui.Center).Wrap().
		PaddingStart(theme.Space16.DIPs(scale)).MarginEnd(theme.Space16.DIPs(scale)).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		if detail.Release.Version != "" && !detail.Release.Yanked && (!detail.Installed || detail.Update) {
			label := locales.PluginsInstall()
			key := "plugin-scope-install"
			if detail.Installed {
				label = locales.PluginsUpdate()
				key = "plugin-scope-update"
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
			label, key := locales.PluginsDisableAction(), "plugin-scope-disable"
			style := components.OutlinedButton
			if !detail.Enabled {
				label, key = locales.PluginsEnableAction(), "plugin-scope-enable"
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
			components.Button{
				Key:     "plugin-scope-uninstall",
				Label:   locales.PluginsUninstall(),
				Style:   components.DestructiveButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action: func() {
					s.apply(appsettings.RemovePlugin(detail.Entry.ID))
					s.openScope(appsettings.Plugins.Key())
				},
			}.View(c, semantic)
		}
	})
}

func pluginHasLinks(detail *appsettings.PluginDetail) bool {
	return detail.Entry.AuthorURL != "" || detail.Entry.Repo != "" ||
		detail.Entry.UpdatedAt != "" || detail.Homepage != "" || detail.Entry.FundingURL != ""
}

// pluginScopeLinks are the plugin's destinations: the author, repository,
// last update, homepage and funding.
func (s *State) pluginScopeLinks(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	ui.Row(c).AlignItems(ui.Center).Wrap().
		PaddingStart(theme.Space16.DIPs(scale)).Gap(theme.Space12.DIPs(scale)).Children(func() {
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

// pluginReadmeCard renders the repository's README, or says none is
// available.
func (s *State) pluginReadmeCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	components.SectionHeader{Label: locales.PluginsReadme(), Description: locales.PluginsReadmeDescription()}.
		View(c, semantic)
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
}

// pluginAccessCard says what the installed plugin was granted.
func (s *State) pluginAccessCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	components.SectionHeader{Label: locales.PluginsAccess(), Description: pluginAccessSummary(detail)}.
		View(c, semantic)
	components.SettingGroup{
		Key: "plugin-access-" + detailKey(detail), Label: locales.PluginsAccess(),
		Children: func() {
			rows := pluginAccessRows(detail)
			for i, row := range rows {
				components.SettingRow{Label: row, Last: i == len(rows)-1}.View(c, semantic)
			}
		},
	}.View(c, semantic)
}

// pluginOptionsCard draws the options the plugin's own policy declares, as
// the Editor's card draws them.
func (s *State) pluginOptionsCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	animate := s.motion(c)
	components.SectionHeader{Label: locales.PluginsOptions(), Description: locales.PluginsOptionsDescription()}.
		View(c, semantic)
	components.SettingGroup{
		Key: "plugin-options-" + detailKey(detail), Label: locales.PluginsOptions(),
		Children: func() {
			for i, option := range detail.Options {
				host := "option-" + option.Key
				label := s.spell(option.Label)
				row := components.SettingRow{
					Label: label, Last: i == len(detail.Options)-1,
					LabelText: func() {
						s.phrase(c, semantic, host, option.Label, theme.TextDefault, semantic.Text.Default)
					},
					DescriptionText: func() {
						if option.Description != "" {
							s.phrase(c, semantic, host, option.Description, theme.TextSmall, semantic.Text.Muted)
						}
					},
				}
				if option.Kind == policy.OptionText {
					row.Footer = func() { s.optionControl(c, semantic, option, label, animate, true) }
				} else {
					row.Control = func() { s.optionControl(c, semantic, option, label, animate, false) }
				}
				row.View(c, semantic)
			}
		},
	}.View(c, semantic)
}

// pluginServicesCard lists the async services an installed plugin declares,
// each with a Run now action.
func (s *State) pluginServicesCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	animate := s.motion(c)
	components.SectionHeader{Label: locales.PluginsServices(), Description: locales.PluginsServicesDescription()}.
		View(c, semantic)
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
					Footer: func() {
						ui.Row(c).WidthPercent(100).MinWidth(0).
							PaddingStart(theme.Space16.DIPs(s.Theme.UIFontSize)).Children(func() {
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
						})
					},
				}.View(c, semantic)
			}
		},
	}.View(c, semantic)
}

// pluginDetailMetaText is a plugin's author, stars, license and both
// versions, in one quiet line.
func pluginDetailMetaText(detail *appsettings.PluginDetail) string {
	var parts []string
	if detail.Entry.Author != "" {
		parts = append(parts, locales.PluginsBy(detail.Entry.Author))
	}
	if detail.Entry.Stars > 0 {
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
	return strings.Join(parts, " · ")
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

// detailKey names a plugin scope's elements by its publisher and id.
func detailKey(detail *appsettings.PluginDetail) string {
	return detail.Entry.ID + "@" + detail.Entry.Origin
}

// pluginDetailName is the scope's name, its id where it has none.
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

// pluginAccessSummary is the short value beside the access heading.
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
