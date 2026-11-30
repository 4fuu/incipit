package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// The strip holds a column for each open sheet, each a page written in
// where it stands. The sheet in front is the one the writing actions act
// on; the pointer coming onto another, or writing in it, brings it in
// front (desk_front.go), and the strip goes as far as brings one that
// comes in front otherwise into view.

// sheetPad is the room beside a sheet's page in its column and below it
// past the writing dock, at the reference type size.
const sheetPad = 16

// openColumn is an open sheet's column, w wide: its page, set at reading
// measure in the width settled the column comes to and centered in the
// column, so as the column opens out or closes up its text moves with it,
// set once, and its head (sheetHead) over it.
func (s *State) openColumn(c *ui.Context, semantic theme.Theme, page Page, w, settled, origin float32, enter, animate bool) {
	size := components.UIFontSize(c)
	k := size / theme.DefaultUIFontSize
	col, front, shown := s.column(c, deskColumn{sheet: page.ID, column: page.Column}, w, settled, origin, enter, animate)
	col.Role(ui.RoleGroup).Label(page.Title).Clip().Background(semantic.Surface.Page)
	if s.deskColumnCulled(col, page.Column, shown) {
		return
	}
	// The keyboard comes to it as the pointer does (desk_front.go).
	claim := s.desk.claim == page.Column
	if claim {
		s.desk.claim = ""
	}
	// Its head floats over the page's reading margin (headShown).
	lead, trail := clearOfControls(c, shown)
	head := s.headShown(c, col)
	if animate {
		head = components.Follow(col, "head-shown", head, components.MotionNormal)
	} else {
		col.Jump("head-shown", head)
	}
	side := sheetPad * k
	prose := s.Settings.Prose()
	width := max(0, settled-2*side)
	dock := theme.DefaultLayout.DockClearance() * k
	frame := SheetFrame{
		Prose: prose, UIFontSize: s.Settings.UIFontSize, LayoutWidth: width, Inset: prose.Inset(width),
		Top:    theme.DefaultLayout.ReadingTop * k * 3 / 2,
		Bottom: dock + side, Dock: dock,
		Focus: s.OnDesk() && page.Column == s.ActiveColumn, Claim: claim && s.OnDesk(),
	}
	colH := s.desk.viewport.H
	if colH <= 0 {
		_, colH = c.Size()
	}
	col.Children(func() {
		ui.Column(c).Key("sheet-page").Width(settled).Shrink(0).AlignSelf(ui.Center).Grow(1).MinHeight(0).PaddingX(side).
			Opacity(s.columnShows(col, front, animate)).Children(func() {
			if s.Sheet != nil {
				s.Sheet(c, page, frame)
			}
		})
		if s.OnDesk() && front && page.Column == s.ActiveColumn {
			s.pageRail(c, semantic, page.Column, settled, side+frame.Inset, frame.Top, colH-frame.Dock-16*k, k, animate)
		}
		s.sheetHead(c, semantic, page, k, lead, trail, head, animate)
	})
}

// headRest is how much of a column's head shows at rest, the pointer off
// it: enough to find the way back to the field, quiet enough to write
// beside. headQuiet is how long after the last input the heads come back.
const (
	headRest  = 0.35
	headQuiet = 2 * time.Second
)

// headShown is how much of col's head shows: whole while the pointer is
// on the column, at rest dimmed, and none while the writer writes, on any
// sheet, until headQuiet after.
func (s *State) headShown(c *ui.Context, col ui.Element) float32 {
	if s.Wrote != nil {
		// The page tells when on its own clock; the head goes by the
		// frame's, from the frame that first saw the page written.
		if wrote := s.Wrote(); !wrote.Equal(s.desk.wrote) {
			s.desk.wrote, s.desk.wroteAt = wrote, c.Now()
		}
		if since := c.Now().Sub(s.desk.wroteAt); !s.desk.wroteAt.IsZero() && since < headQuiet {
			c.After(headQuiet - since)
			return 0
		}
	}
	if col.Hovered() {
		return 1
	}
	return headRest
}

// sheetHead is a sheet's head (columnHead): its group's mark and its
// title, and what closes it, at the type's size k.
func (s *State) sheetHead(c *ui.Context, semantic theme.Theme, page Page, k, lead, trail, shown float32, animate bool) ui.Element {
	group, grouped := s.groupOf(page.ID)
	ink, muted := groupInk(semantic, group, semantic.Icon.Muted), semantic.Text.Muted
	info := func() {
		ui.Row(c).Key("sheet-info").AlignItems(ui.Center).Gap(6 * k).PaddingX(12 * k).Children(func() {
			if grouped {
				ui.Icon(c, groupIcon(group).SVG()).FontSize(14 * k).Shrink(0).TextColor(ink)
			}
			components.CenteredLabel(c, page.Title, theme.TextSmall, muted).MaxWidth(240 * k)
		})
	}
	// It names its sheet, which its tooltip need not.
	return s.columnHead(c, semantic, "sheet-head", lead, trail, shown, info, chromeButton{
		key: "sheet-close-" + page.Column, label: locales.CloseNamed(page.Title), tooltip: locales.CloseSheet(),
		binding: s.binding("page.close"), side: components.HintBelow,
		action: func() { s.CloseColumn(page.Column) },
	}, s.deskMenu(page), animate)
}

// deskColumnCulled reports whether an off-viewport sheet column can skip
// building its page editor subtree while preserving its column slot width:
// on the desk, one a view or more out of it; away from it, any out of it.
// Which rule holds changes with the desk being left or come to, never on
// the way: the desk is one picture then (leanDesk), drawn again whole
// whenever what it holds changes, so a change in its last frames would
// stall it just short of its place.
func (s *State) deskColumnCulled(col ui.Element, column string, shown ui.Rect) bool {
	if shown.W <= 0 || s.desk.viewport.W <= 0 || column == s.ActiveColumn || col.FocusWithin() {
		return false
	}
	vw := s.desk.viewport.W
	if !s.OnDesk() {
		return shown.X+shown.W <= 0 || shown.X >= vw
	}
	return shown.X+shown.W < -vw || shown.X > 2*vw
}

// groupOf is the group a sheet is filed in.
func (s *State) groupOf(sheet string) (GroupItem, bool) {
	if s.Library == nil {
		return GroupItem{}, false
	}
	id := s.Library.SheetGroup(sheet)
	if id == "" {
		return GroupItem{}, false
	}
	return s.Library.Group(id)
}

// openPage is the open sheet id, or one of that id alone.
func (s *State) openPage(id string) Page {
	for _, page := range s.Open {
		if page.ID == id {
			return page
		}
	}
	return Page{ID: id}
}

// isOpen reports whether a sheet is open.
func (s *State) isOpen(id string) bool {
	for _, page := range s.Open {
		if page.ID == id {
			return true
		}
	}
	return false
}
