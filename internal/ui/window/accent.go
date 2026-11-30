package window

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/shell"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

// Global chrome, field, list view and pills wear the active scheme's default
// accent; each open sheet's editor wears its group's hue, blending per sheet
// as its group's color, app appearance, or color scheme changes. Sheets in a
// Moonveil group or the Inbox keep the scheme's default accent.

// sheetAccent is the accent of sheet id's group, or the active scheme's
// default accent when ungrouped or Moonveil.
func (a *AppState) sheetAccent(id string) theme.Accent {
	fallback := a.Shell.Settings.Accent
	if a.library == nil {
		return fallback
	}
	group, ok := a.Group(a.SheetGroup(id))
	if !ok || group.Color < shell.TintHalo || group.Color >= shell.TintHalo+len(theme.AllAccents) {
		return fallback
	}
	return theme.AllAccents[group.Color-shell.TintHalo]
}

// sheetTheme returns the semantic theme for an open sheet's editor and
// reports whether its per-sheet color transition is still moving.
func (a *AppState) sheetTheme(session *sheetSession, id string, now time.Time) (theme.Theme, bool) {
	settings := a.Shell.Settings
	settings.Accent = a.sheetAccent(id)
	target := settings.Semantic()
	if !session.tinted {
		session.colors.Jump(target)
		session.target = target
		session.tinted = true
	} else if target != session.target {
		session.target = target
		if a.Product.Presentation.Motion {
			session.colors.Retarget(target, now)
		} else {
			session.colors.Jump(target)
		}
	}
	return session.colors.At(settings, now)
}
