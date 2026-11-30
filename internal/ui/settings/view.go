package settings

import (
	"strings"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// The settings stand in the field as cards (field-and-desk.md §4.4.1):
// each section of a category is one card, found by the words written with
// $settings. Sections lists the sections words find, in order, and
// SectionView draws one, as wide as the card it is drawn in. What words
// find in a section, as one option of a policy or one shortcut of a
// group, is what it shows of it.

// SectionCategory is where a section stands: one of the app's categories,
// or a scope of one, as the plugin market or a plugin's detail.
type SectionCategory struct {
	Category appsettings.Category
	// Scope is the $in value a section belongs to when it is not its
	// category's own: the market, or one plugin.
	Scope string
	// ScopeTitle titles the scope's ribbon and its section label.
	ScopeTitle string
}

// Key names the category in the query: the scope's $in value where it is
// one, the category's name otherwise.
func (c SectionCategory) Key() string {
	if c.Scope != "" {
		return c.Scope
	}
	return c.Category.Key()
}

// Title names the category in the language the app shows.
func (c SectionCategory) Title() string {
	if c.Scope != "" {
		return c.ScopeTitle
	}
	return c.Category.Title()
}

// Base is the category the section's rows belong to.
func (c SectionCategory) Base() appsettings.Category { return c.Category }

// Section is one section of the settings, as a card shows it.
type Section struct {
	Category SectionCategory
	// Key names the section in its category in every language, as Title
	// does in the one the app shows.
	Key         string
	Title       string
	Description string
}

// ID names the section among all the settings'.
func (sec Section) ID() string { return sec.Category.Key() + "/" + sec.Key }

// Sections are the sections the words find, in the order the categories
// and their sections stand: all of them for no words.
func (s *State) Sections(words string) []Section {
	query := fold(words)
	var out []Section
	for _, category := range appsettings.AllCategories {
		out = s.appendSections(out, category, query)
	}
	return out
}

// appendSections appends to out category's sections the folded query
// finds, in their order.
func (s *State) appendSections(out []Section, category appsettings.Category, query string) []Section {
	addIn := func(cat SectionCategory, key, title, description string, matches func() bool) {
		if matches() {
			out = append(out, Section{Category: cat, Key: key, Title: title, Description: description})
		}
	}
	add := func(key, title, description string, matches func() bool) {
		addIn(SectionCategory{Category: category}, key, title, description, matches)
	}
	switch category {
	case appsettings.Appearance:
		for _, sec := range s.appearanceSections() {
			add(sec.key, sec.title, sec.description, func() bool { return query == "" || containsFold(sec.words, query) })
		}
	case appsettings.Editor:
		for _, card := range s.Data.Policies {
			add(card.ID, card.Title, s.spell(card.Description), func() bool { return query == "" || s.policyMatches(card, query) })
		}
	case appsettings.Plugins:
		s.pluginsSections(add, addIn, query)
	case appsettings.Updates:
		s.updatesSections(add, query)
	case appsettings.Keymap:
		if len(s.customized()) > 0 && s.Key == "" {
			add(changedKey, locales.ResetKeys(), locales.ResetKeysDescription(), func() bool {
				return query == "" || containsFold(locales.ResetKeys()+" "+locales.ResetKeysKeywords(), query)
			})
		}
		for _, group := range s.shortcutGroups(query, "") {
			add(group.key, group.title, group.description, func() bool { return true })
		}
	}
	return out
}

// SectionView draws the section id as the words find it: its category and
// title over its rows, or nothing where the words no longer find it.
func (s *State) SectionView(c *ui.Context, semantic theme.Theme, id, words string) {
	// A recording begun or ended while building, as a capture that lost
	// the keyboard, is told before the frame ends.
	defer s.reportRecording()
	s.Query = words
	for _, sec := range s.Sections(words) {
		if sec.ID() != id {
			continue
		}
		scale := s.Theme.UIFontSize
		ui.Column(c).Key("settings-section-" + id).WidthPercent(100).MinWidth(0).Gap(theme.Space08.DIPs(scale)).Children(func() {
			components.Label(c, sec.Category.Base().Title(), theme.TextXSmall, semantic.Text.Muted).
				PaddingX(theme.Space04.DIPs(scale))
			switch sec.Category.Base() {
			case appsettings.Appearance:
				s.appearanceSection(c, semantic, sec)
			case appsettings.Editor:
				s.editorSection(c, semantic, sec.Key, fold(words))
			case appsettings.Plugins:
				s.pluginsSection(c, semantic, sec)
			case appsettings.Updates:
				s.updatesSection(c, semantic, sec)
			case appsettings.Keymap:
				s.keymapSection(c, semantic, sec, fold(words))
			}
		})
		return
	}
}

// section draws a section's title and description over a card of its rows.
func (s *State) section(c *ui.Context, semantic theme.Theme, sec Section, rows func()) {
	components.SectionHeader{Label: sec.Title, Description: sec.Description}.View(c, semantic)
	components.SettingGroup{
		Key: "settings-group-" + sec.Key, Label: sec.Title, Children: rows,
	}.View(c, semantic)
}

// fold is words as a search matches them.
func fold(words string) string { return strings.ToLower(strings.TrimSpace(words)) }

func containsFold(text, query string) bool {
	return strings.Contains(strings.ToLower(text), query)
}
