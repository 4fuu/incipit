package shell

import (
	"strings"
	"testing"
)

// A long list's rail holds a stop for each divider; pressed, a stop
// brings its divider to the list's top.
func TestTheRailTakesTheListToADivider(t *testing.T) {
	state, library, tester := onField(t, 1260, 850)
	library.extraSheets = 40
	state.toggleList()
	settle(tester)
	var stops []string
	for _, n := range tester.AccessAll() {
		if name, ok := strings.CutPrefix(n.Name, "Go to "); ok {
			stops = append(stops, name)
		}
	}
	if len(stops) < 2 {
		t.Fatalf("A long list should have a stop for each divider, not %v.", stops)
	}
	if err := tester.Click("Go to " + stops[0]); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if state.field.scroll != max(state.field.lo, 0) {
		t.Fatalf("Pressed, the first stop should bring the list to its top, not %v (lo %v).", state.field.scroll, state.field.lo)
	}
}

// An open sheet with at least two headings shows an outline rail on its left
// edge; clicking a tick invokes GoToOutline with that heading's node ID.
func TestThePageOutlineRailJumpsToClickedHeading(t *testing.T) {
	state, _, tester := onDesk(t)
	var jumped []uint64
	state.GoToOutline = func(node uint64) { jumped = append(jumped, node) }
	state.Outline = []OutlineItem{
		{Node: 101, Level: 1, Title: "Introduction"},
		{Node: 102, Level: 2, Title: "Architecture"},
		{Node: 103, Level: 2, Title: "Conclusion"},
	}
	state.OutlineCurrent = 0
	settle(tester)
	if err := tester.Click("Go to Architecture"); err != nil {
		t.Fatal(err)
	}
	if len(jumped) != 1 || jumped[0] != 102 {
		t.Fatalf("GoToOutline called with %v, want [102]", jumped)
	}
	// A sheet with fewer than two headings hides the rail.
	state.Outline = []OutlineItem{{Node: 101, Level: 1, Title: "Only"}}
	settle(tester)
	for _, n := range tester.AccessAll() {
		if strings.HasPrefix(n.Name, "Go to ") {
			t.Fatalf("single-heading sheet should hide outline rail, found %q", n.Name)
		}
	}
}
