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

func (s *State) pluginDetailBody(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, width float32) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	panelWidth := width * scale / theme.DefaultUIFontSize
	overview := func() {
		s.pluginAboutCard(c, semantic, detail)
		if detail.Installed {
			s.pluginAccessCard(c, semantic, detail)
		}
		if len(detail.Options) > 0 {
			s.pluginOptionsCard(c, semantic, detail)
		}
		if len(detail.Services) > 0 {
			s.pluginServicesCard(c, semantic, detail)
		}
		if detail.Installed && s.PluginLog != nil {
			s.pluginLogCard(c, semantic, detail.Entry.ID)
		}
	}
	if width < 680 {
		ui.Scroll(c.Key("plugin-detail:" + detailKey(detail))).WidthPercent(100).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(inset).Gap(inset).Children(func() {
				overview()
				s.pluginReadme(c, semantic, detail, panelWidth-2-2*inset)
			})
		})
		return
	}
	ui.Row(c).WidthPercent(100).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
		ui.Scroll(c.Key("plugin-overview:" + detailKey(detail))).WidthPercent(37).MinHeight(0).Shrink(0).Children(func() {
			ui.Column(c).WidthPercent(100).Padding(inset).Gap(inset).Children(overview)
		})
		ui.Box(c).Width(1).Shrink(0).Background(semantic.Border.Variant)
		if detail.ReadmeLoading {
			ui.Box(c).Grow(1).MinWidth(0).Center().Children(func() { s.pluginReadme(c, semantic, detail, 0) })
			return
		}
		readmeInset := theme.Space24.DIPs(scale)
		ui.Scroll(c.Key("plugin-readme-scroll:" + detailKey(detail))).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
			ui.Column(c).WidthPercent(100).MinWidth(0).Padding(readmeInset).Gap(theme.Space08.DIPs(scale)).Children(func() {
				s.pluginReadme(c, semantic, detail, (panelWidth-2)*0.63-1-2*readmeInset)
			})
		})
	})
}

// pluginAboutCard says what the plugin is: its badges, the actions it
// offers, where it lives, and its story.
func (s *State) pluginAboutCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	approval := pluginApprovalOf(s.Data.Plugins.Pending, appsettings.PluginApprovalInstall)
	if approval != nil && (approval.Entry.Origin != detail.Entry.Origin || approval.ID != detail.Entry.ID) {
		approval = nil
	}
	notice := pluginNoticeOf(s.Data.Plugins.Notice,
		appsettings.PluginNoticeInstall, appsettings.PluginNoticeRemove, appsettings.PluginNoticeEnable)
	components.SectionHeader{Label: locales.PluginsAbout(), Description: detail.Entry.Description}.View(c, semantic)
	if meta := pluginDetailMetaText(detail); meta != "" {
		components.Label(c, meta, theme.TextSmall, semantic.Text.Muted).PaddingX(theme.Space04.DIPs(scale))
	}
	s.pluginScopeBadges(c, semantic, detail)
	s.pluginDetailActions(c, semantic, detail, approval != nil, animate)
	status := ""
	if detail.CheckingUpdate {
		status = locales.PluginsCheckingUpdate()
	} else if detail.CheckedUpdate && !detail.Update {
		status = locales.PluginsNoCompatibleUpdate()
	}
	if status != "" {
		components.Label(c, status, theme.TextSmall, semantic.Text.Muted).
			PaddingX(theme.Space04.DIPs(scale))
	}
	s.pluginNotice(c, semantic, detail.UpdateError)
	if approval != nil {
		components.SettingGroup{
			Key: "plugin-install-approval", Label: locales.PluginsAccess(),
			Children: func() { s.pluginApproval(c, semantic, approval, true, s.Data.Plugins.Loading) },
		}.View(c, semantic)
	}
	s.pluginNotice(c, semantic, notice)
	if pluginHasLinks(detail) {
		s.pluginLinksCard(c, semantic, detail, animate)
	}
	if detail.Showcase != nil {
		s.policyShowcase(c, semantic, appsettings.Policy{
			ID: "js." + detail.Entry.ID, Enabled: detail.Enabled, Showcase: detail.Showcase,
		})
	}
}

// pluginScopeBadges are the marks a plugin carries: installed, a developer
// build, an update, unreviewed or withdrawn. It reports whether any stood.
func (s *State) pluginScopeBadges(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail) bool {
	scale := s.Theme.UIFontSize
	developer := detail.Installed && !detail.Verified
	unreviewed := detail.Entry.Source == plugins.SourceGitHub
	withdrawn := detail.Release.Yanked
	if !detail.Installed && !developer && !detail.Update && !unreviewed && !withdrawn {
		return false
	}
	ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Center).Wrap().
		PaddingX(theme.Space04.DIPs(scale)).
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

func (s *State) pluginDetailActions(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, awaitingApproval, animate bool) {
	install := detail.Release.Version != "" && !detail.Release.Yanked && (!detail.Installed || detail.Update)
	loading := s.Data.Plugins.Loading
	if !install && !detail.Installed && !loading {
		return
	}
	scale := s.Theme.UIFontSize
	ui.Row(c.Key("plugin-actions")).WidthPercent(100).AlignItems(ui.Center).Wrap().Busy(detail.CheckingUpdate).
		PaddingX(theme.Space04.DIPs(scale)).
		Gap(theme.Space08.DIPs(scale)).Children(func() {
		if loading {
			components.Button{
				Key: "plugins-cancel", Label: locales.Cancel(), Style: components.OutlinedButton,
				Animate: animate, Action: func() { s.apply(appsettings.CancelPlugin()) },
			}.View(c, semantic)
		} else if install {
			label := locales.PluginsInstall()
			if detail.Installed {
				label = locales.PluginsUpdate()
			}
			components.Button{
				Key: "plugin-install-or-update", Label: label, Style: components.PrimaryButton,
				Animate: animate, Disabled: awaitingApproval,
				Action: func() { s.apply(appsettings.InstallPlugin(detail.Entry, detail.Release)) },
			}.View(c, semantic)
		}
		if !detail.Installed {
			return
		}
		if detail.Entry.Origin != "" && !detail.CheckingUpdate {
			components.Button{
				Key: "plugin-check-update", Label: locales.PluginsCheckUpdate(), Style: components.OutlinedButton,
				Animate: animate, Disabled: loading || awaitingApproval,
				Action: func() { s.apply(appsettings.CheckPluginUpdate(s.pluginDetail)) },
			}.View(c, semantic)
		}
		label, key := locales.PluginsDisableAction(), "plugin-scope-disable"
		style := components.OutlinedButton
		if !detail.Enabled {
			label, key = locales.PluginsEnableAction(), "plugin-scope-enable"
			if !install && !loading {
				style = components.PrimaryButton
			}
		}
		components.Button{
			Key:      key,
			Label:    label,
			Style:    style,
			Size:     components.MediumButton,
			Disabled: loading,
			Animate:  animate,
			Action: func() {
				s.apply(appsettings.SetPluginEnabled(detail.Entry.ID, !detail.Enabled))
			},
		}.View(c, semantic)
		components.IconButton{
			Key:      "plugin-scope-uninstall",
			Label:    locales.PluginsUninstall(),
			Icon:     components.IconTrash.SVG(),
			Style:    components.OutlinedButton,
			Size:     components.MediumButton,
			Animate:  animate,
			Disabled: loading,
			Action:   func() { s.pluginUninstall = true },
		}.View(c, semantic)
	})
}

func pluginHasLinks(detail *appsettings.PluginDetail) bool {
	return (detail.Entry.AuthorURL != "" && detail.Entry.Author != "") || detail.Entry.Repo != "" ||
		detail.Entry.UpdatedAt != "" || detail.Homepage != "" || detail.Entry.FundingURL != ""
}

func (s *State) pluginLinksCard(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, animate bool) {
	scale := s.Theme.UIFontSize
	components.SettingGroup{Key: "plugin-links", Label: locales.PluginsLinks(), Children: func() {
		ui.Column(c).WidthPercent(100).MinWidth(0).Padding(theme.Space12.DIPs(scale)).Gap(theme.Space04.DIPs(scale)).Children(func() {
			components.Label(c, locales.PluginsLinks(), theme.TextSmall, semantic.Text.Heading).
				FontWeight(600).PaddingX(theme.Space08.DIPs(scale))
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
					components.Label(c, label, theme.TextSmall, semantic.Text.Muted).PaddingX(theme.Space08.DIPs(scale))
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
	}}.View(c, semantic)
}

func (s *State) pluginReadme(c *ui.Context, semantic theme.Theme, detail *appsettings.PluginDetail, width float32) {
	scale := s.Theme.UIFontSize
	switch {
	case detail.ReadmeLoading:
		size := theme.Space24.DIPs(scale)
		ui.Row(c).WidthPercent(100).Justify(ui.Center).Children(func() {
			ui.Spinner(c).Size(size, size).Label(locales.PluginsReadmeLoading())
		})
	case detail.README == "":
		components.Label(c, locales.PluginsReadmeEmpty(), theme.TextSmall, semantic.Text.Muted).WidthPercent(100).MinWidth(0)
	default:
		pluginReadmePreview(c, "plugin-readme-content:"+detailKey(detail), detail.Entry.Repo, detail.README, semantic, scale, width, plugins.FetchReadmeImage)
	}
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
	inset := theme.Space16.DIPs(s.Theme.UIFontSize)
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
					row.Footer = func() {
						ui.Box(c).WidthPercent(100).
							Padding(0, inset, theme.Space16.DIPs(s.Theme.UIFontSize), inset).Children(func() {
							s.pluginTextOption(c, semantic, option, label, animate)
						})
					}
				} else {
					row.Control = func() { s.optionControl(c, semantic, option, label, animate, false) }
				}
				row.View(c, semantic)
			}
		},
	}.View(c, semantic)
}

// pluginTextOption draws a text option's field and Save on one row, the
// Save at the field's height.
func (s *State) pluginTextOption(c *ui.Context, semantic theme.Theme, option appsettings.Option, label string, animate bool) {
	value, _ := option.Value.(string)
	if s.textDrafts == nil {
		s.textDrafts = map[string]string{}
	}
	draft, ok := s.textDrafts[option.Key]
	if !ok {
		draft = value
	}
	save := func() {
		s.textDrafts[option.Key] = draft
		s.apply(appsettings.SetOption(option.Key, draft))
	}
	scale := components.UIFontSize(c)
	key := "option-control-" + option.Key
	ui.Row(c).AlignItems(ui.Center).Gap(theme.Space08.DIPs(scale)).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			components.TextField{
				Key:       key,
				Label:     label,
				Value:     &draft,
				ClearIcon: components.IconClose.SVG(),
				Animate:   animate,
				Secret:    option.Secret,
				Submit:    save,
				Changed:   func() { s.textDrafts[option.Key] = draft },
			}.View(c, semantic)
		})
		components.Button{
			Key:      key + "-save",
			Label:    locales.Save(),
			Style:    components.OutlinedButton,
			Size:     components.MediumButton,
			Disabled: !option.Applies,
			Animate:  animate,
			Action:   save,
		}.View(c, semantic)
	})
}

type PluginServiceRun struct {
	Running     bool
	Unavailable bool
	Err         error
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
			for _, service := range detail.Services {
				label := service.Label
				if label == "" {
					label = service.Handler
				}
				description := ""
				if service.RunsWhileHidden {
					description = locales.PluginsRunsWhileHidden()
				}
				enabled := s.Data.Plugins.Enabled && detail.Enabled
				var run *PluginServiceRun
				if enabled && s.PluginRun != nil {
					run = s.PluginRun(detail.Entry.ID, service.Handler)
				}
				components.SettingRow{
					Label: label, Description: description, Last: true,
					Footer: func() {
						scale := s.Theme.UIFontSize
						inset := theme.Space16.DIPs(scale)
						ui.Row(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Start).
							Gap(theme.Space08.DIPs(scale)).Padding(0, inset, inset, inset).Children(func() {
							components.Button{
								Key:      "plugin-service-run-" + detailKey(detail) + "-" + service.Handler,
								Label:    locales.PluginsRunNow(),
								Style:    components.OutlinedButton,
								Size:     components.CompactButton,
								Disabled: !enabled || run != nil && (run.Running || run.Unavailable),
								Animate:  animate,
								Action: func() {
									s.apply(appsettings.RunPluginService(detail.Entry.ID, service.Handler))
								},
							}.View(c, semantic).Shrink(0)
							if run == nil {
								return
							}
							var status string
							color := semantic.Text.Muted
							switch {
							case run.Unavailable:
								status = locales.PluginsServiceUnavailable()
							case run.Running:
								status = locales.PluginsServiceRunning()
							case run.Err != nil:
								status = components.ShortText(locales.PluginsServiceFailed(run.Err.Error()), 48)
								color = semantic.Status.Danger.Foreground
							default:
								status = locales.PluginsServiceSucceeded()
							}
							components.Label(c, status, theme.TextSmall, color).
								Grow(1).MinWidth(0).SingleLine().PaddingY(theme.Space04.DIPs(scale))
							if run.Err != nil {
								components.Button{
									Key: "copy-" + service.Handler, Label: locales.PluginsCopyError(),
									Style: components.SubtleButton, Size: components.CompactButton, Animate: animate,
									Action: func() {
										c.WriteClipboardThen(run.Err.Error(), func(err error) {
											if s.Notify == nil {
												return
											}
											if err != nil {
												s.Notify(locales.PluginsErrorCopyFailed())
												return
											}
											s.Notify(locales.PluginsErrorCopied())
										})
									},
								}.View(c, semantic).Shrink(0)
							}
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

func (s *State) pluginLink(c *ui.Context, semantic theme.Theme, key, label, url string, animate bool) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	link := ui.ButtonBase(c.Key(key)).Role(ui.RoleLink).Label(label).
		WidthPercent(100).MinWidth(0).MinHeight(metrics.InlineHeight).PaddingX(theme.Space08.DIPs(scale)).
		Gap(theme.Space08.DIPs(scale)).Radius(metrics.Radius).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Shrink(0)
	hover := components.HoverAmount(link, link.Hovered(), animate)
	ink := semantic.Text.Muted.Mix(semantic.Accent.Foreground, hover)
	link.Background(semantic.GhostElement.Hover.Alpha(hover))
	link.Children(func() {
		components.Label(c, label, theme.TextSmall, ink).SingleLine().Grow(1).MinWidth(0)
		ui.Icon(c, components.IconExternalLink.SVG()).FontSize(metrics.InlineIcon).
			TextColor(ink).Shrink(0)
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
			ui.Row(c).AlignItems(ui.Center).Wrap().Gap(theme.Space08.DIPs(s.Theme.UIFontSize)).Children(func() {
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
