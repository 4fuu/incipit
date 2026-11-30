package page

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/egoist/mygo/ui"
)

func keyMetrics(p *present.Presentation, m Metrics) Metrics {
	if !p.Object || !kindOf(p).margins() {
		m.Reach = 0
	}
	// Only a figure reads the window's height: resizing the window lays
	// out again no text.
	if p.Node == nil || p.Node.Kind() != profile.Figure {
		m.Window = 0
	}
	return m
}

// sweepSketches is how many builds go by between lettings go of the
// sketches of units no longer in the page.
const sweepSketches = 64

// build lays the presentations out. Units whose presentation, metrics and
// composition are unchanged keep their shaped text.
//
// hint, when given, is the layout before, unit for unit: a sketch standing
// where it stood there is taken from it rather than looked up.
func (lc *layoutCache) build(pres []*present.Presentation, hint []*unitLayout, deco present.Decorations, th present.Theme, m Metrics, ins map[doc.ID]objectIn) *pageLayout {
	lc.sugg = deco.Suggestion
	defer func() { lc.sugg = nil }()
	pl := &pageLayout{slots: map[doc.SlotRef]*unitLayout{}, gaps: map[doc.Caret]place{}}
	lc.gen++
	if from := (sketchedAt{m, lc.themeID}); lc.sketchedAt != from {
		// Sketches are placed again at the measures and theme they are
		// drawn at now, and the gaps between units resolved again.
		lc.sketchedAt = from
		clear(lc.sketches)
		clear(lc.gapOf)
	}
	y := float32(0)
	var prev *present.Presentation
	pl.units = make([]*unitLayout, 0, len(pres))
	for i, p := range pres {
		if p == nil {
			continue
		}
		if p.Sketch && i < len(hint) && hint[i].sketch && hint[i].pres == p && lc.sketchedAt == hint[i].placedAt {
			// A sketch as it was: only its place is new.
			u := hint[i]
			u.gen = lc.gen
			if prev != nil {
				if u.gapFrom[0] != prev {
					u.gap, u.gapFrom = lc.gapBetween(prev, p, th), [2]*present.Presentation{prev, p}
				}
				y += m.Gap * u.gap
			}
			prev = p
			u.y, u.top = y, y
			y += u.h
			pl.units = append(pl.units, u)
			continue
		}
		key := layoutKey{pres: p, metrics: keyMetrics(p, m), theme: lc.themeID, in: objectIn{span: -1}}
		if in, ok := ins[p.Unit]; ok {
			key.in = in
		}
		if c := deco.Composition; c != nil && holdsSlot(p, c.At.Ref()) {
			key.comp = fmt.Sprintf("%v|%s|%v", c.At, c.Text, c.Selected)
		}
		if s := deco.Suggestion; s != nil && deco.Composition == nil && holdsSlot(p, s.At.Ref()) {
			key.sugg = fmt.Sprintf("%v|%s", s.At, s.Text)
		}
		size := float32(0)
		if !p.Object && len(p.Surfaces) > 0 {
			size = th.Resolve([]vocab.Group{p.Surfaces[0].Group}).Size
		}
		u, ok := lc.units[p.Unit]
		switch {
		case p.Sketch:
			u = lc.sketchOf(p, th, m)
		case !ok || u.key != key:
			if ok && size != 0 && u.size != 0 && size != u.size {
				lc.resizedFrom(p.Unit, u)
			}
			lm := m
			if key.in.size != 0 && size != 0 {
				lm.Body = m.Body * key.in.size / size
			}
			u = lc.layUnit(p, deco.Composition, th, lm, key.in)
			if u.drawn == (ui.Rect{}) {
				u.drawn = u.box
			}
			u.key, u.size = key, size
			lc.units[p.Unit] = u
			lc.measured[p.Unit] = measured{node: p.Node, metrics: key.metrics, theme: lc.themeID, h: u.h, shape: shapeOf(u)}
			delete(lc.estimates, p.Unit)
			if _, was := lc.sketches[p.Unit]; was {
				if pl.unsketched == nil {
					pl.unsketched = map[doc.ID]bool{}
				}
				pl.unsketched[p.Unit] = true
				delete(lc.sketches, p.Unit)
			}
		}
		u.gen = lc.gen
		u.gap, u.gapFrom = 0, [2]*present.Presentation{prev, p}
		if prev != nil {
			u.gap = lc.gapBetween(prev, p, th)
			gap := u.gap
			if key.in.size != 0 {
				gap = key.in.gap
			}
			y += m.Gap * gap
		}
		prev = p
		u.y, u.top, u.shown, u.fade = y, y, u.h, 1
		y += u.h
		// Index the unit's slots, and its gaps in page order: a gap two
		// objects share is the first's.
		for i, sf := range p.Surfaces {
			if i < len(u.surfaces) {
				pl.slots[sf.Flow.Slot] = u
			}
		}
		for _, g := range u.gaps {
			if g == nil {
				continue
			}
			if _, dup := pl.gaps[g.caret()]; !dup {
				pl.gaps[g.caret()] = place{unit: u, stop: g}
			}
		}
		pl.units = append(pl.units, u)
	}
	for _, u := range pl.units {
		if st, ok := edgeStop(u, false); ok {
			pl.first = st.stop
			break
		}
	}
	for i := len(pl.units) - 1; i >= 0; i-- {
		if st, ok := edgeStop(pl.units[i], true); ok {
			pl.last = st.stop
			break
		}
	}
	pl.height, pl.rest = y, y
	for id, u := range lc.units {
		if u.gen != lc.gen {
			delete(lc.units, id)
		}
	}
	if lc.gen%sweepSketches == 0 {
		// Sketches of units gone are let go now and then, not at every
		// build: a long page holds thousands.
		for id, u := range lc.sketches {
			if u.gen != lc.gen {
				delete(lc.sketches, id)
			}
		}
	}
	if len(lc.measured) > len(lc.units)+len(lc.sketches) {
		for id := range lc.measured {
			if lc.units[id] == nil && lc.sketches[id] == nil {
				delete(lc.measured, id)
				delete(lc.estimates, id)
			}
		}
	}
	return pl
}

// sketchedAt is what sketches were placed at: the measures and theme.
type sketchedAt struct {
	m     Metrics
	theme uintptr
}

// gapKey is what the gap between two units is resolved from.
type gapKey struct {
	above, below vocab.Group
	marked       bool
}

// gapBetween is gapBetween as the cache resolved it last for the same
// looks, at the theme sketches were placed at.
func (lc *layoutCache) gapBetween(above, p *present.Presentation, th present.Theme) float32 {
	k := gapKey{above.Group, p.Group, p.Context.Marker != nil}
	if g, ok := lc.gapOf[k]; ok {
		return g
	}
	g := gapBetween(above, p, th)
	lc.gapOf[k] = g
	return g
}

// sketchOf is the layout of a unit sketched far from the window: only its
// place, at its height as last laid out or an estimate (window.go). It is
// the one last made while its stand-in is the same and the unit was not
// laid out since, at the same measures and theme.
func (lc *layoutCache) sketchOf(p *present.Presentation, th present.Theme, m Metrics) *unitLayout {
	if u, ok := lc.sketches[p.Unit]; ok && u.pres == p {
		return u
	}
	h, _ := lc.heightOf(p, th, m)
	shape := -1
	if ms, ok := lc.measured[p.Unit]; ok && ms.node == p.Node {
		shape = ms.shape
	}
	u := &unitLayout{pres: p, sketch: true, shape: shape, x: indentOf(p.Context, m), h: h, shown: h, fade: 1, placedAt: lc.sketchedAt}
	lc.sketches[p.Unit] = u
	return u
}

type surfStop struct {
	surface *surfaceLayout
	stop    *stopAt
}

// orderedStops are a unit's stops in the presentation's order, which puts
// a card's stops inside its box and an object's gaps around its surfaces.
func orderedStops(u *unitLayout) []surfStop {
	var out []surfStop
	next := make([]int, len(u.surfaces))
	for _, st := range u.pres.Stops {
		if st.Surface < 0 {
			for _, g := range u.gaps {
				if g != nil && g.caret() == st.Caret {
					out = append(out, surfStop{nil, g})
				}
			}
			continue
		}
		if int(st.Surface) >= len(u.surfaces) {
			continue
		}
		s := u.surfaces[st.Surface]
		i := next[st.Surface]
		if i < len(s.stops) && s.stops[i].caret() == st.Caret {
			out = append(out, surfStop{s, &s.stops[i]})
			next[st.Surface]++
		}
	}
	return out
}

// edgeStop is the first of orderedStops, or the last, found without the
// others: the first stop, from that edge, that its surface holds at its own
// edge.
func edgeStop(u *unitLayout, last bool) (surfStop, bool) {
	stops := u.pres.Stops
	for k := range stops {
		st := stops[k]
		if last {
			st = stops[len(stops)-1-k]
		}
		if st.Surface < 0 {
			for j := range u.gaps {
				g := u.gaps[j]
				if last {
					g = u.gaps[len(u.gaps)-1-j]
				}
				if g != nil && g.caret() == st.Caret {
					return surfStop{nil, g}, true
				}
			}
			continue
		}
		if int(st.Surface) >= len(u.surfaces) {
			continue
		}
		s := u.surfaces[st.Surface]
		i := 0
		if last {
			i = len(s.stops) - 1
		}
		if i >= 0 && i < len(s.stops) && s.stops[i].caret() == st.Caret {
			return surfStop{s, &s.stops[i]}, true
		}
	}
	return surfStop{}, false
}

// gapBetween is the room between two units, in gaps: the larger of what
// the upper keeps after it and the lower before it, its group's, or tight
// under the one before for a unit carrying an item's marker.
func gapBetween(above, p *present.Presentation, th present.Theme) float32 {
	before := float32(1)
	if st := th.Resolve([]vocab.Group{p.Group}); st.Set&present.SetSpace != 0 {
		before = st.Space
	} else if p.Context.Marker != nil {
		before = 0.35
	}
	if st := th.Resolve([]vocab.Group{above.Group}); st.Set&present.SetAfter != 0 {
		return max(before, st.After)
	}
	return before
}

// holdsSlot reports whether a presentation shows a slot.
func holdsSlot(p *present.Presentation, ref doc.SlotRef) bool {
	for _, s := range p.Surfaces {
		if s.Flow.Slot == ref {
			return true
		}
	}
	return false
}

func lineHeight(m Metrics, size float32) float32 {
	return float32(math.Round(float64(size * m.Spacing)))
}

// listIndent is how far list levels of nesting indent: the first its own
// short step, each deeper one a full one.
func listIndent(levels int, m Metrics) float32 {
	if levels <= 0 {
		return 0
	}
	return m.ListIndent + float32(levels-1)*m.Indent
}

// indentOf is how far a unit in c stands in from the column: its lists'
// indentation and a step for each quote.
func indentOf(c present.Context, m Metrics) float32 {
	return listIndent(c.Indent, m) + float32(c.Quotes)*m.Indent
}

// layUnit shapes a unit's surfaces, an object's as in asks.
func (lc *layoutCache) layUnit(p *present.Presentation, comp *policy.Composition, th present.Theme, m Metrics, in objectIn) *unitLayout {
	u := &unitLayout{pres: p}
	u.x = indentOf(p.Context, m)
	width := max(m.Width-u.x, m.Body*4)
	if p.Object {
		for i, st := range p.Stops {
			if st.Surface < 0 {
				side := 0
				if p.Gap != nil && st.Caret.Pos != *p.Gap {
					side = 1
				}
				u.gaps[side] = &stopAt{pres: p, i: int32(i)}
			}
		}
		// Its kind's renderer lays it out; the text it holds is its
		// surfaces.
		u.kind = kindOf(p)
		u.kind.lay(lc, u, p, comp, th, m, width, in)
		return u
	}
	lc.layStack(u, p, comp, th, m, width, th.Resolve([]vocab.Group{p.Group}).Panel)
	return u
}

// layStack lays out u's surfaces one under another: its main text, then
// each open card under it, fitted to its text under its formula; a closed
// card takes no room. With panel, every surface but a card stands inset on
// a panel, as a math block's source does.
func (lc *layoutCache) layStack(u *unitLayout, p *present.Presentation, comp *policy.Composition, th present.Theme, m Metrics, width float32, panel bool) {
	for i, s := range p.Surfaces {
		w := width
		switch {
		case panel && !p.Object && !s.Card:
			w = width - 2*panelInset(m)*panelAcross
		case s.Card || panel:
			w = width - 2*cardPad(m)
		}
		var formulaNode *doc.Node
		if s.Card {
			formulaNode = inlineFormulaNode(u, s.Anchor)
			if formulaNode != nil {
				w = max(w-cardPillRoom(m), m.Body*4)
			}
		}
		shape := ui.TextShape{Width: w}
		// A text unit on a panel, as a code block, keeps its lines whole:
		// they run past the panel, which scrolls across them.
		unwrapped := panel && !p.Object && !s.Card
		if unwrapped {
			shape.Width = 0
		}
		sl := lc.laySurface(i, s, p, comp, th, m, shape)
		sl.panel = panel && !s.Card
		if unwrapped {
			sl.w = w
			for _, l := range sl.layout.Lines() {
				u.across = max(u.across, l.Rect.X+l.Rect.W-w)
			}
		}
		if formulaNode != nil {
			sl.cardFormula = formulaNode.ID()
			sl.cardDialect = profile.MathDialectOf(formulaNode)
		}
		u.surfaces = append(u.surfaces, sl)
	}
	y := float32(0)
	// A text unit on a panel, as a code block, stands inset on it, the
	// panel as wide as the column.
	inset := float32(0)
	if panel && !p.Object {
		inset = panelInset(m)
		y = inset
	}
	for _, s := range u.surfaces {
		if s.card {
			if !s.shown {
				continue
			}
			reserve := float32(0)
			if s.cardFormula != 0 {
				reserve = cardPillRoom(m)
			}
			fitCard(s, u.surfaces[0], m, width, reserve)
			y += cardPad(m) / 2
			s.y = y + cardPad(m)/2
			y += s.h + cardPad(m)*1.5
			continue
		}
		s.x, s.y, s.inset, s.left = inset*panelAcross, y, inset, inset*panelAcross
		y += s.h
	}
	u.h = y + inset
	if u.across > 0 {
		// What it shows is its panel's inside, the panel standing whole
		// around it.
		across := inset * panelAcross
		u.view = ui.Rect{X: across, W: width - 2*across, H: u.h}
	}
}

// panelInset is how far a text unit's text stands in from the panel it
// stands on, above and below; across it stands panelAcross times as far.
func panelInset(m Metrics) float32 { return m.Body * 0.55 }

const panelAcross = 1.6

// cardMin is the least a card's text is given, in body sizes.
const cardMin = 8

// fitCard sizes an open card to its text, with room to type on and any
// trailing pill room, and puts it under its box, kept inside the column
// (§14.1's card host).
func fitCard(s, main *surfaceLayout, m Metrics, width, reserve float32) {
	natural := float32(0)
	for _, l := range s.layout.Lines() {
		natural = max(natural, l.Rect.W)
	}
	s.w = min(max(natural+m.Body+reserve, m.Body*cardMin), width-2*cardPad(m))
	x := cardPad(m)
	for i, sg := range main.segs {
		if sg.kind == segBox && sg.node != nil && sg.node.ID() == s.anchor {
			if r, ok := main.objectRect(i); ok {
				x = main.x + r.X
			}
			break
		}
	}
	s.x = max(min(x, width-s.w-cardPad(m)), cardPad(m))
}

// boxPad is the room either side of a box's text.
const boxPad = 3

func cardPad(m Metrics) float32 { return m.Body * 0.6 }

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// laySurface shapes one surface's flow as shape sets it, and maps its
// stops.
func (lc *layoutCache) laySurface(index int, s present.Surface, p *present.Presentation, comp *policy.Composition, th present.Theme, m Metrics, shape ui.TextShape) *surfaceLayout {
	sl := &surfaceLayout{index: index, card: s.Card, unit: p.Unit, anchor: s.Anchor, slot: s.Flow.Slot, w: shape.Width, open: s.Open, shown: s.Open}
	base := th.Resolve([]vocab.Group{s.Group})
	var spans []ui.Span
	var text strings.Builder
	u := 0
	add := func(sg seg, sp ui.Span, st present.Style, groups []vocab.Group) {
		sg.u0 = u
		u += utf16Len(sp.Text)
		sg.u1 = u
		if sg.groups == nil {
			sg.groups = groups
		}
		if d := decoOf(ui.TextInputRange{Start: sg.u0, End: sg.u1}, st); d.drawn() {
			if n := len(sl.decos); n > 0 && sl.decos[n-1].rg.End == d.rg.Start && slices.Equal(sl.decos[n-1].groups, groups) {
				sl.decos[n-1].rg.End = d.rg.End
			} else {
				sl.decos = append(sl.decos, decoSpec{rg: d.rg, groups: groups, hash: groupsHash(groups)})
			}
		}
		sl.segs = append(sl.segs, sg)
		spans = append(spans, sp)
		text.WriteString(sp.Text)
	}
	// The composition stands where the caret at its stop is drawn: a
	// ghost at its offset holding the stop, its edges included, holds it,
	// before the ghost, among its glyphs or after it; else it stands in
	// the text at its offset.
	compAt, compStop, compGhost := -1, 0, false
	if comp != nil && comp.At.Ref() == s.Flow.Slot {
		compAt, compStop = comp.At.Offset, comp.At.Stop
		for _, it := range s.Flow.Items {
			if it.Kind == present.GhostItem && it.From == compAt && it.StopFrom <= compStop && compStop <= it.StopTo {
				compGhost = true
				break
			}
		}
	}
	addComp := func(groups []vocab.Group) {
		if compAt < 0 {
			return
		}
		compGroups := append(slices.Clone(groups), vocab.GroupComposition)
		cs := th.Resolve(compGroups)
		start := u
		add(seg{kind: segComposition, from: compAt, to: compAt}, span(comp.Text, cs, m), cs, compGroups)
		sl.marked = ui.TextInputRange{Start: start, End: u}
		sl.hasMarked = true
		sl.compSel = start + utf16Len(comp.Text[:min(max(comp.Selected[1], 0), len(comp.Text))])
		compAt = -1
	}
	suggAt := -1
	var suggText string
	if lc.sugg != nil && comp == nil && lc.sugg.At.Ref() == s.Flow.Slot && lc.sugg.Text != "" {
		suggAt = lc.sugg.At.Offset
		suggText = lc.sugg.Text
	}
	addSugg := func(groups []vocab.Group) {
		if suggAt < 0 {
			return
		}
		suggGroups := append(slices.Clone(groups), profile.GroupSuggestion)
		ss := th.Resolve(suggGroups)
		sp := span(suggText, ss, m)
		face := sp
		lay := ui.ShapeRichTextWith([]ui.Span{face}, ui.Font{Family: face.Font, Size: face.Size, Weight: face.Weight, Italic: face.Italic}, ui.TextShape{})
		add(seg{kind: segSuggestion, from: suggAt, to: suggAt, text: suggText, segFace: &segFace{face: face, shaped: lay}}, sp, ss, suggGroups)
		sl.suggEnd = u
		sl.hasSugg = true
		suggAt = -1
	}
	// addGhost adds a ghost's spelling, or the part of it holding stops
	// stopFrom to stopFrom+stops where the composition cuts it.
	addGhost := func(it present.Item, spelling string, stopFrom, stops int, style present.Style) {
		// A ghost takes its room in the line and is drawn on its own,
		// in its group's ink resolved at paint time.
		// TODO(ghosts): a setting to draw ghosts over the text, without
		// taking room, once the page can keep their stops visible.
		// A line break in its spelling breaks the line, and each line
		// of it is drawn where the line puts it.
		sp := span(spelling, style, m)
		first, rest, broken := strings.Cut(spelling, "\n")
		face := span(first, style, m)
		shape := func(text string) *ui.TextLayout {
			f := face
			f.Text = text
			return ui.ShapeRichTextWith([]ui.Span{f}, ui.Font{Family: f.Font, Size: f.Size, Weight: f.Weight, Italic: f.Italic}, ui.TextShape{})
		}
		sf := &segFace{face: face, shaped: shape(first)}
		for at := u + utf16Len(first) + 1; broken; {
			var line string
			line, rest, broken = strings.Cut(rest, "\n")
			if line != "" {
				sf.lines = append(sf.lines, ghostLine{u: at, shaped: shape(line)})
			}
			at += utf16Len(line) + 1
		}
		sp.Color = invisible
		add(seg{kind: segGhost, from: it.From, to: it.From, text: spelling, stopFrom: stopFrom, stops: stops,
			segFace: sf}, sp, style, it.Groups)
	}
	// A segment per item, and one more where the composition or suggestion cuts one.
	sl.segs = make([]seg, 0, len(s.Flow.Items)+1)
	for _, it := range s.Flow.Items {
		style := th.Resolve(it.Groups)
		switch it.Kind {
		case present.TextRun:
			// A composition at a run's end stands with it, before what
			// follows, as a mark's closing spelling: what it commits joins
			// the text before it.
			if !compGhost && compAt >= it.From && compAt <= it.To {
				cut := compAt - it.From
				if cut > 0 {
					add(seg{kind: segText, from: it.From, to: compAt, text: it.Text[:cut]}, span(it.Text[:cut], style, m), style, it.Groups)
				}
				addComp(it.Groups)
				if cut < len(it.Text) {
					add(seg{kind: segText, from: it.From + cut, to: it.To, text: it.Text[cut:]}, span(it.Text[cut:], style, m), style, it.Groups)
				}
				continue
			}
			if suggAt >= it.From && suggAt < it.To {
				cut := suggAt - it.From
				if cut > 0 {
					add(seg{kind: segText, from: it.From, to: suggAt, text: it.Text[:cut]}, span(it.Text[:cut], style, m), style, it.Groups)
				}
				addSugg(it.Groups)
				add(seg{kind: segText, from: it.From + cut, to: it.To, text: it.Text[cut:]}, span(it.Text[cut:], style, m), style, it.Groups)
				continue
			}
			add(seg{kind: segText, from: it.From, to: it.To, text: it.Text}, span(it.Text, style, m), style, it.Groups)
		case present.BreakItem:
			if !compGhost && compAt == it.From {
				addComp(it.Groups)
			}
			if suggAt == it.From {
				addSugg(it.Groups)
			}
			add(seg{kind: segBreak, from: it.From, to: it.To, text: "\n"}, span("\n", style, m), style, it.Groups)
		case present.GhostItem:
			k := compStop - it.StopFrom
			if !compGhost || compAt != it.From || k < 0 || k > it.StopTo-it.StopFrom {
				addGhost(it, string(it.Spelling), it.StopFrom, it.StopTo-it.StopFrom, style)
				continue
			}
			spelling := string(it.Spelling)
			cut := graphemeOffset(spelling, k)
			if cut > 0 {
				addGhost(it, spelling[:cut], it.StopFrom, k, style)
			}
			addComp(it.Groups)
			if cut < len(spelling) {
				addGhost(it, spelling[cut:], compStop, it.StopTo-compStop, style)
			}
		case present.HintItem:
			if n := len(sl.segs); n > 0 && sl.segs[n-1].kind == segGhost && strings.HasSuffix(sl.segs[n-1].text, "\n") {
				face := span(string(it.Spelling), style, m)
				shaped := ui.ShapeRichTextWith([]ui.Span{face}, ui.Font{Family: face.Font, Size: face.Size, Weight: face.Weight, Italic: face.Italic}, ui.TextShape{})
				sl.hints = append(sl.hints, surfaceHint{u: sl.segs[n-1].u1 - 1, shaped: shaped, groups: it.Groups})
			}
		case present.BoxItem:
			if !compGhost && compAt == it.From {
				addComp(it.Groups)
			}
			if suggAt == it.From {
				addSugg(it.Groups)
			}
			if k, ok := inlineKinds[it.Node.Kind()]; ok {
				sg, sp := k.lay(lc, seg{kind: segBox, from: it.From, to: it.To, node: it.Node, card: it.Surface, open: cardOpen(p, it.Surface), inline: k}, style, m)
				add(sg, sp, style, it.Groups)
				continue
			}
			src := boxText(it.Node)
			faceGroups := append(slices.Clone(it.Groups), it.Face)
			bs := th.Resolve(faceGroups)
			face := span(src, bs, m)
			lay := ui.ShapeRichTextWith([]ui.Span{face}, ui.Font{Family: face.Font, Size: face.Size}, ui.TextShape{})
			w, h := lay.Size()
			sp := span("\uFFFC", style, m)
			sp.ObjectWidth, sp.ObjectHeight = max(w, m.Body*0.6)+boxPad*2, max(h*0.8, m.Body)
			add(seg{kind: segBox, from: it.From, to: it.To, text: src, node: it.Node, card: it.Surface, open: cardOpen(p, it.Surface), segFace: &segFace{face: face, shaped: lay}, groups: faceGroups}, sp, style, it.Groups)
		}
	}
	addComp([]vocab.Group{s.Group})
	addSugg([]vocab.Group{s.Group})
	sl.text = text.String()
	font := ui.Font{Family: family(base.Font, m), Size: m.Body * base.Size, Weight: base.Weight, Italic: base.Italic, LineHeight: m.Spacing}
	if len(spans) == 0 {
		// An empty surface lays out a line of nothing, for the caret.
		spans = []ui.Span{span("", base, m)}
	}
	sl.layout = ui.ShapeRichTextWith(spans, font, shape)
	sl.fontSize = font.Size
	_, sl.h = sl.layout.Size()
	sl.h = max(sl.h, lineHeight(m, m.Body*base.Size))
	for _, line := range sl.layout.Lines() {
		sl.reach = max(sl.reach, line.Rect.X+line.Rect.W)
	}
	n := 0
	for _, st := range p.Stops {
		if int(st.Surface) == index {
			n++
		}
	}
	sl.stops = make([]stopAt, 0, n)
	at := newU16Cursor(sl)
	for i, st := range p.Stops {
		if int(st.Surface) != index {
			continue
		}
		sl.stops = append(sl.stops, stopAt{pres: p, i: int32(i), u: at.of(st.Offset(), st.Caret.Stop)})
	}
	return sl
}

// boxText is what a closed inline node shows: its source text.
func boxText(n *doc.Node) string {
	if t := n.Text(); t != "" {
		return t
	}
	return "□"
}

// u16Of is the UTF-16 index of a slot offset and the stop chosen there:
// a ghost's stops stand before each of its glyphs and at its end (a
// marker's separator is a gap, not a stop, so its end is past it); a stop
// no ghost holds is the text's.
