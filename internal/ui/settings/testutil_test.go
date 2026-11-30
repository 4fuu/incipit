package settings

import (
	"slices"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/egoist/mygo/ui"
)

// cards draws the sections the query finds, of the categories given or of
// all, one under another as wide as the field's cards, as the field shows
// them.
func (s *State) cards(categories ...appsettings.Category) func(*ui.Context) {
	return s.cardsWidth(560, categories...)
}

// cardsWidth draws the sections as cards of the given width, as a wide
// field shows a level opened across it.
func (s *State) cardsWidth(width float32, categories ...appsettings.Category) func(*ui.Context) {
	return func(c *ui.Context) {
		c.SetTheme(s.Theme.MyGoTheme())
		semantic := s.Theme.Semantic()
		ui.Column(c).Key("cards").Fill().Background(semantic.Surface.Background).Padding(16, 16, 16, 16).Gap(24).Children(func() {
			for _, sec := range s.Sections(s.Query) {
				if sec.Category.Scope != "" {
					continue
				}
				if len(categories) > 0 && !slices.Contains(categories, sec.Category.Base()) {
					continue
				}
				ui.Column(c).Key(sec.ID()).Width(width).Shrink(0).Children(func() {
					s.SectionView(c, semantic, sec.ID(), s.Query)
				})
			}
		})
	}
}

// cardsScope draws the Plugins sections of one scope, as the field shows
// them under its ribbon: the management cards for the category, the market
// for its scope, one plugin for its own.
func (s *State) cardsScope(scope string, width float32) func(*ui.Context) {
	want := scope
	if want == "" {
		want = appsettings.Plugins.Key()
	}
	return func(c *ui.Context) {
		c.SetTheme(s.Theme.MyGoTheme())
		semantic := s.Theme.Semantic()
		ui.Column(c).Key("cards").Fill().Background(semantic.Surface.Background).Padding(16, 16, 16, 16).Gap(24).Children(func() {
			for _, sec := range s.Sections(s.Query) {
				if sec.Category.Base() != appsettings.Plugins {
					continue
				}
				if want == appsettings.Plugins.Key() {
					if sec.Category.Scope != "" {
						continue
					}
				} else if sec.Category.Scope != want {
					continue
				}
				ui.Column(c).Key(sec.ID()).Width(width).Shrink(0).Children(func() {
					s.SectionView(c, semantic, sec.ID(), s.Query)
				})
			}
		})
	}
}
