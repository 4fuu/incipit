package settings

import (
	"fmt"
	"strings"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type themePickerState struct {
	open    bool
	wasOpen bool
	dark    bool
	query   string
	active  int
	scroll  ui.ScrollState
}

func (p themePickerState) isOpen(dark bool) bool {
	return p.open && p.dark == dark
}

func (s *State) themeEntries() []themes.Entry {
	if len(s.Themes) > 0 {
		return s.Themes
	}
	return themes.Builtins()
}

func themeDisplayName(entry themes.Entry) string {
	switch entry.Spec.ID {
	case themes.DefaultDarkID:
		return locales.ThemeStarfield()
	case themes.DefaultLightID:
		return locales.ThemeDaybreak()
	default:
		return entry.Spec.Name
	}
}

func (s *State) themeRows(c *ui.Context, semantic theme.Theme) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	components.SettingRow{
		Label:       locales.Theme(),
		Description: locales.ThemeDescription(),
		Control: func() {
			choices := []struct {
				key    string
				label  string
				choice appsettings.ThemeChoice
			}{
				{"dark", locales.ThemeDark(), appsettings.Starfield},
				{"light", locales.ThemeLight(), appsettings.Daybreak},
				{"system", locales.ThemeSystem(), appsettings.System},
			}
			options := make([]components.SegmentOption, 0, len(choices))
			for _, ch := range choices {
				options = append(options, components.SegmentOption{
					Key:      "theme-" + ch.key,
					Label:    ch.label,
					Selected: s.Appearance == ch.choice,
					Action: func() {
						s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
							Kind: appsettings.SetTheme, Theme: uint8(ch.choice),
						}))
					},
				})
			}
			components.Segmented{
				Key: "theme-choice", Label: locales.Theme(), Options: options,
				Animate: animate,
			}.View(c, semantic)
		},
	}.View(c, semantic)

	s.themePickerRow(c, semantic, true, locales.DarkColorScheme(), locales.DarkColorSchemeDescription())
	s.themePickerRow(c, semantic, false, locales.LightColorScheme(), locales.LightColorSchemeDescription())
	s.customThemesRow(c, semantic, scale, animate)
}

func (s *State) themePickerRow(c *ui.Context, semantic theme.Theme, dark bool, label, description string) {
	values := s.Data.AppearanceValues
	selectedID, defaultID, slotKey := values.ResolvedLightTheme(), themes.DefaultLightID, "light"
	if dark {
		selectedID, defaultID, slotKey = values.ResolvedDarkTheme(), themes.DefaultDarkID, "dark"
	}
	current := themes.Resolve(s.themeEntries(), selectedID, dark)

	var reset func()
	if selectedID != defaultID {
		reset = func() { s.chooseThemeScheme(dark, defaultID) }
	}
	var trigger ui.Element
	components.SettingRow{
		Label:       label,
		Description: description,
		Reset:       reset,
		ResetIcon:   components.IconUndo.SVG(),
		Control: func() {
			trigger = components.ChoiceButton{
				Key:      "theme-scheme-picker-" + slotKey,
				Label:    themeDisplayName(current),
				Selected: s.themePicker.isOpen(dark),
				Animate:  s.motion(c),
				Size:     components.MediumButton,
				Action: func() {
					if s.themePicker.isOpen(dark) {
						s.themePicker.open = false
						return
					}
					s.themePicker = themePickerState{open: true, dark: dark}
				},
			}.View(c, semantic)
		},
	}.View(c, semantic)

	if !s.themePicker.isOpen(dark) {
		return
	}
	shown := true
	items := s.themePickerItems(dark, current.Spec.ID)
	s.handleThemePickerKeys(c, dark, items)
	ui.PopoverBase(c.Key("theme-picker-popover-"+slotKey), trigger, &shown, func(panel ui.Element) {
		s.themePickerPanel(c, semantic, panel, dark, items, label)
	})
	if !shown {
		s.themePicker.open = false
	} else {
		s.themePicker.wasOpen = true
	}
}

func (s *State) customThemesRow(c *ui.Context, semantic theme.Theme, scale float32, animate bool) {
	inset := theme.Space16.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	components.SettingRow{
		Label:       locales.CustomThemes(),
		Description: locales.CustomThemesDescription(),
		Footer: func() {
			ui.Column(c).WidthPercent(100).MinWidth(0).
				Padding(0, inset, theme.Space12.DIPs(scale), inset).
				Gap(theme.Space08.DIPs(scale)).Children(func() {
				ui.Row(c).WidthPercent(100).MinWidth(0).Wrap().
					Gap(theme.Space08.DIPs(scale)).AlignItems(ui.Center).Children(func() {
					components.Button{
						Key:      "theme-import",
						Label:    locales.ImportThemeEllipsis(),
						Style:    components.OutlinedButton,
						Size:     components.MediumButton,
						Disabled: s.ImportTheme == nil,
						Animate:  animate,
						Action:   s.ImportTheme,
					}.View(c, semantic)
					components.Button{
						Key:      "theme-open-folder",
						Label:    locales.OpenThemesFolder(),
						Style:    components.SubtleButton,
						Size:     components.MediumButton,
						Disabled: s.OpenThemesFolder == nil,
						Animate:  animate,
						Action:   s.OpenThemesFolder,
					}.View(c, semantic)
					components.Button{
						Key:      "theme-export",
						Label:    locales.ExportThemeEllipsis(),
						Style:    components.SubtleButton,
						Size:     components.MediumButton,
						Disabled: s.ExportTheme == nil,
						Animate:  animate,
						Action:   func() { s.ExportTheme(semantic.SchemeID) },
					}.View(c, semantic)
				})
				if len(s.ThemeIssues) > 0 {
					ui.Column(c).Key("theme-issues-box").WidthPercent(100).MinWidth(0).
						Padding(theme.Space08.DIPs(scale), theme.Space12.DIPs(scale)).
						Gap(theme.Space02.DIPs(scale)).
						Radius(controls.InnerRadius).
						Border(components.Rim, semantic.Status.Warning.Border).
						Background(semantic.Status.Warning.Background).Children(func() {
						components.Label(c, locales.ThemeLoadIssues(len(s.ThemeIssues)), theme.TextSmall, semantic.Status.Warning.Foreground).
							WidthPercent(100).MinWidth(0)
						for _, issue := range s.ThemeIssues[:min(3, len(s.ThemeIssues))] {
							line := issue.Name
							if issue.Err != nil {
								line = fmt.Sprintf("%s: %v", issue.Name, issue.Err)
							}
							components.Label(c, line, theme.TextXSmall, semantic.Text.Muted).
								WidthPercent(100).MinWidth(0).MaxLines(2)
						}
					})
				}
			})
		},
	}.View(c, semantic)
}

type themePickerItem struct {
	entry    themes.Entry
	label    string
	badge    string
	selected bool
}

func (s *State) themePickerItems(dark bool, selectedID string) []themePickerItem {
	query := fold(s.themePicker.query)
	entries := s.themeEntries()
	items := make([]themePickerItem, 0, len(entries))
	for _, entry := range entries {
		if entry.Palette.Dark != dark {
			continue
		}
		label := themeDisplayName(entry)
		haystack := label + " " + entry.Spec.Name + " " + entry.Spec.ID + " " + entry.Spec.Author
		if query != "" && !containsFold(haystack, query) {
			continue
		}
		badge := ""
		if !entry.Builtin {
			badge = locales.ThemeBadgeCustom()
		}
		items = append(items, themePickerItem{
			entry:    entry,
			label:    label,
			badge:    badge,
			selected: entry.Spec.ID == selectedID,
		})
	}
	return items
}

func (s *State) chooseThemeScheme(dark bool, id string) {
	kind := appsettings.SetLightTheme
	if dark {
		kind = appsettings.SetDarkTheme
	}
	s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    kind,
		ThemeID: id,
	}))
}

func (s *State) pickActiveTheme(dark bool, items []themePickerItem) {
	if len(items) == 0 {
		return
	}
	idx := max(0, min(len(items)-1, s.themePicker.active))
	s.chooseThemeScheme(dark, items[idx].entry.Spec.ID)
	s.themePicker.open = false
}

func (s *State) handleThemePickerKeys(c *ui.Context, dark bool, items []themePickerItem) {
	if c.Shortcut(0, ui.KeyEscape) {
		s.themePicker.open = false
		return
	}
	if len(items) == 0 {
		s.themePicker.active = 0
		return
	}
	s.themePicker.active = max(0, min(len(items)-1, s.themePicker.active))
	if c.Shortcut(0, ui.KeyDown) {
		s.themePicker.active = (s.themePicker.active + 1) % len(items)
	}
	if c.Shortcut(0, ui.KeyUp) {
		s.themePicker.active = (s.themePicker.active - 1 + len(items)) % len(items)
	}
	if c.Shortcut(0, ui.KeyEnter) {
		s.pickActiveTheme(dark, items)
	}
}

func (s *State) themePickerPanel(
	c *ui.Context,
	semantic theme.Theme,
	panel ui.Element,
	dark bool,
	items []themePickerItem,
	label string,
) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	pad := theme.Space08.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)

	components.ElevatedSurface(panel, semantic, scale, components.PopoverElevation)
	panel.Width(320*k).MaxWidthPercent(100).Padding(pad).
		Margin(theme.Space04.DIPs(scale), 0, 0, 0).
		Role(ui.RoleDialog).Label(label)
	if animate {
		spring := components.Settle(components.MotionNormal)
		rise := -theme.Space04.DIPs(scale)
		panel.Transition(ui.ElementTransition{
			Animation: &spring, Enter: &ui.Motion{Y: rise, Opacity: 0},
			Exit: &ui.Motion{Y: rise / 2, Opacity: 0}, ExitDuration: components.MotionQuick,
		})
	}
	panel.Children(func() {
		ui.Column(c).WidthPercent(100).MinWidth(0).Gap(theme.Space08.DIPs(scale)).Children(func() {
			components.TextField{
				Key:         "theme-picker-search",
				Label:       locales.SearchThemes(),
				Placeholder: locales.SearchThemes(),
				Value:       &s.themePicker.query,
				Icon:        components.IconSearch.SVG(),
				ClearIcon:   components.IconClose.SVG(),
				Animate:     animate,
				AutoFocus:   !s.themePicker.wasOpen,
				Submit:      func() { s.pickActiveTheme(dark, items) },
				Changed:     func() { s.themePicker.active = 0 },
			}.View(c, semantic)

			if len(items) == 0 {
				ui.Row(c).WidthPercent(100).Padding(theme.Space12.DIPs(scale), theme.Space08.DIPs(scale)).
					Justify(ui.Center).Children(func() {
					components.Label(c, locales.NoMatchingThemes(), theme.TextSmall, semantic.Text.Muted)
				})
				return
			}

			ui.Scroll(c).Key("theme-picker-list").WidthPercent(100).MaxHeight(280*k).
				Scrollbars(true).ScrollbarAxes(false, true).
				TrackScroll(&s.themePicker.scroll).Children(func() {
				ui.Column(c).WidthPercent(100).PaddingEnd(theme.Space12.DIPs(scale)).Gap(theme.Space02.DIPs(scale)).Children(func() {
					for i, item := range items {
						s.themePickerOption(c, semantic, dark, item, i == s.themePicker.active, controls, k, animate)
					}
				})
			})
		})
	})
}

func (s *State) themePickerOption(
	c *ui.Context,
	semantic theme.Theme,
	dark bool,
	item themePickerItem,
	highlighted bool,
	controls theme.ControlMetrics,
	k float32,
	animate bool,
) {
	scale := s.Theme.UIFontSize
	ui.Row(c.Key("theme-opt-wrap-" + item.entry.Spec.ID)).WidthPercent(100).MinWidth(0).
		AlignItems(ui.Center).Gap(theme.Space04.DIPs(scale)).Children(func() {
		row := ui.ButtonBase(c.Key("theme-opt-"+item.entry.Spec.ID)).
			Role(ui.RoleOption).Label(item.label).Selected(item.selected).
			Grow(1).MinWidth(0).MinHeight(controls.Height).
			Padding(theme.Space04.DIPs(scale), theme.Space08.DIPs(scale)).
			Gap(theme.Space08.DIPs(scale)).AlignItems(ui.Center).
			Radius(controls.Radius).KeepFocus().FocusRing(false)

		hovered := row.Hovered() || highlighted
		switch {
		case item.selected:
			row.Background(semantic.Element.Selected)
		case hovered:
			hover := components.HoverAmount(row, hovered, animate)
			row.Background(semantic.GhostElement.Hover.Alpha(hover))
		default:
			components.HoverAmount(row, false, animate)
		}

		row.Children(func() {
			mark := ui.Box(c).Size(14*k, 14*k).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
			if item.selected {
				mark.Children(func() {
					ui.Icon(c, components.IconCheck.SVG()).FontSize(14 * k).TextColor(semantic.Accent.Foreground)
				})
			}
			themeSwatch(c, item.entry.Palette, k)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				components.Label(c, item.label, theme.TextSmall, semantic.Text.Default).SingleLine()
				if item.entry.Spec.Author != "" {
					components.Label(c, item.entry.Spec.Author, theme.TextXSmall, semantic.Text.Muted).SingleLine()
				}
			})
			if item.badge != "" {
				components.BadgeFrame(ui.Box(c).Background(semantic.Tag.Background), scale).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					components.CenteredLabel(c, item.badge, theme.TextXSmall, semantic.Tag.Foreground)
				})
			}
		})
		if row.Clicked() {
			s.chooseThemeScheme(dark, item.entry.Spec.ID)
			s.themePicker.open = false
		}
		if !item.entry.Builtin && s.RemoveTheme != nil {
			id := item.entry.Spec.ID
			components.IconButton{
				Key:      "theme-remove-" + id,
				Label:    locales.RemoveTheme(),
				Icon:     components.IconTrash.SVG(),
				IconSize: controls.InlineIcon,
				Size:     components.CompactButton,
				Animate:  animate,
				Action: func() {
					s.themePicker.open = false
					s.RemoveTheme(id)
				},
			}.View(c, semantic)
		}
	})
}

func themeSwatch(c *ui.Context, p themes.ResolvedPalette, k float32) {
	rgb := func(col themes.Color) ui.Color { return ui.RGB(col.R, col.G, col.B) }
	accent := p.Families[p.DefaultAccent].Foreground
	ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(3*k).
		Padding(3*k, 5*k).
		Radius(5*k).
		Background(rgb(p.Page)).
		Border(components.Rim, rgb(p.BorderDefault)).Children(func() {
		ui.Box(c).Size(7*k, 7*k).Radius(3.5 * k).Background(rgb(p.TextPrimary))
		ui.Box(c).Size(7*k, 7*k).Radius(3.5 * k).Background(rgb(accent))
	})
}

func (s *State) themeSearchWords() string {
	var b strings.Builder
	b.WriteString(locales.ThemeDark() + " " + locales.ThemeLight() + " " +
		locales.DarkColorScheme() + " " +
		locales.LightColorScheme() + " " + locales.CustomThemes())
	for _, entry := range s.themeEntries() {
		b.WriteByte(' ')
		b.WriteString(themeDisplayName(entry))
		b.WriteByte(' ')
		b.WriteString(entry.Spec.Name)
		if entry.Spec.Author != "" {
			b.WriteByte(' ')
			b.WriteString(entry.Spec.Author)
		}
	}
	return b.String()
}
