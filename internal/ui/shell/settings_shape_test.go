package shell

import (
	"testing"

	"github.com/caelyreth/incipit/internal/ui/theme"
)

// A category lists its first six sections, and one row for the rest,
// however tall the field would let it stand.
func TestACategoryListsSixSections(t *testing.T) {
	s := &State{}
	s.Settings.UIFontSize = theme.DefaultUIFontSize
	m := s.fieldMetrics(1400, 4000)
	sc := settingsCategoryCard{category: "editor"}
	for range 10 {
		sc.sections = append(sc.sections, SettingsSection{Title: "s"})
	}
	sh := sc.shape(s, nil, m)
	if len(sh.cols) != 1 || len(sh.cols[0]) != 7 || sh.more != 4 {
		t.Fatalf("rows %d, more %d; want six sections and a row for four more", len(sh.cols[0]), sh.more)
	}
	sc.sections = sc.sections[:6]
	if sh := sc.shape(s, nil, m); len(sh.cols[0]) != 6 || sh.more != 0 {
		t.Fatalf("six sections: rows %d, more %d", len(sh.cols[0]), sh.more)
	}
}
