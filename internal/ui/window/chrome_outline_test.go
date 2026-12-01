package window

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// TestOutlineRailReflectsHeadingsAndScrollsOnClick verifies the full pipeline:
// outline policy summary -> window chrome -> shell page rail -> click glides
// the page and updates the active heading.
func TestOutlineRailReflectsHeadingsAndScrollsOnClick(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	tester := atTheDesk(app)
	el := app.pageElement()
	if el == nil {
		t.Fatal("expected active page element")
	}
	at := time.Unix(2000, 0)
	sections := []struct {
		prefix, title string
	}{
		{"# ", "Overview"},
		{"## ", "Architecture"},
		{"### ", "Details"},
	}
	for i, sec := range sections {
		if i > 0 {
			el.Editor.Do(vocab.Break{}, at)
		}
		for _, r := range sec.prefix + sec.title {
			el.Editor.Do(vocab.Type{Text: string(r)}, at)
		}
		for range 18 {
			el.Editor.Do(vocab.Break{}, at)
			el.Editor.Do(vocab.Type{Text: "paragraph body text to fill the viewport"}, at)
		}
	}
	el.Editor.CancelReveal()
	el.RestoreScroll(0)
	tester.Frame()
	tester.Advance(time.Second)
	tester.Frame()

	if len(app.Shell.Outline) != 3 {
		t.Fatalf("Shell.Outline = %+v, want 3 headings", app.Shell.Outline)
	}
	if app.Shell.Outline[0].Title != "Overview" || app.Shell.Outline[1].Title != "Architecture" || app.Shell.Outline[2].Title != "Details" {
		t.Fatalf("unexpected outline titles: %+v", app.Shell.Outline)
	}
	if app.Shell.OutlineCurrent != 0 {
		t.Fatalf("at top, OutlineCurrent = %d, want 0", app.Shell.OutlineCurrent)
	}

	if err := tester.Click("Go to Details"); err != nil {
		t.Fatal(err)
	}
	for range 80 {
		tester.Advance(16 * time.Millisecond)
	}
	if el.ScrollY() <= 0 {
		t.Fatalf("clicking Go to Details did not scroll the page (scroll=%v)", el.ScrollY())
	}
	if app.Shell.OutlineCurrent != 2 {
		t.Fatalf("after clicking Details, OutlineCurrent = %d, want 2 (scroll=%v)", app.Shell.OutlineCurrent, el.ScrollY())
	}

	if err := tester.Click("Go to Overview"); err != nil {
		t.Fatal(err)
	}
	for range 80 {
		tester.Advance(16 * time.Millisecond)
	}
	if el.ScrollY() != 0 || app.Shell.OutlineCurrent != 0 {
		t.Fatalf("after clicking Overview: scroll=%v current=%d", el.ScrollY(), app.Shell.OutlineCurrent)
	}
}
