package page

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/egoist/mygo/ui"
)

// paintText draws a caller-owned layout, keeping its glyphs together while
// the page moves; at rest its origin is the text system's own. Its logical
// origin stays shared with decorations and input geometry.
func paintText(p *ui.Painter, layout *ui.TextLayout, x, y float32, ink ui.Color, moving bool) {
	components.WithTextOrigin(p, ui.Point{X: x, Y: y}, moving, func(origin ui.Point) {
		p.TextLayout(layout, origin.X, origin.Y, ink)
	})
}

func paintTextColors(p *ui.Painter, layout *ui.TextLayout, x, y float32, ink ui.Color, spanColors []ui.Color, moving bool) {
	components.WithTextOrigin(p, ui.Point{X: x, Y: y}, moving, func(origin ui.Point) {
		p.TextLayoutColors(layout, origin.X, origin.Y, ink, spanColors)
	})
}
