package settings

import (
	"bytes"
	"context"
	"image"
	"math"
	"strings"

	"github.com/caelyreth/incipit/internal/app/markdown"
	"github.com/caelyreth/incipit/internal/app/plugins"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type readmePreview struct {
	raw, repo string
	nodes     []*doc.Node
	width     float32
	ctx       context.Context
	cancel    context.CancelFunc
	images    map[string]*readmeImage
	fetch     func(context.Context, string) ([]byte, error)
}

type readmeImage struct {
	ready  chan struct{}
	source ui.ImageSource
}

type readmePreviewKey struct{}

func pluginReadmePreview(c *ui.Context, key, repo, raw string, semantic theme.Theme, scale, width float32, fetch func(context.Context, string) ([]byte, error)) {
	body := ui.Column(c.Key(key)).WidthPercent(100).MinWidth(0).Gap(theme.Space08.DIPs(scale))
	local := ui.Local(body, readmePreviewKey{}, func() *readmePreview { return nil })
	if p := *local; p == nil || p.raw != raw || p.repo != repo {
		if p != nil {
			p.cancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		*local = &readmePreview{
			raw: raw, repo: repo, nodes: markdown.ParsePreview(raw), ctx: ctx, cancel: cancel,
			images: make(map[string]*readmeImage), fetch: fetch,
		}
	}
	p := *local
	p.width = width
	body.OnUnmount(p.cancel).Children(func() {
		for _, n := range p.nodes {
			markdownBlock(c, semantic, n, scale, p)
		}
	})
}

type readmeRun struct {
	spans []ui.Span
	link  string
	image string
	alt   string
}

func (p *readmePreview) line(c *ui.Context, semantic theme.Theme, slot doc.Slot, size theme.TextSize, ink ui.Color, weight int) ui.Element {
	scale := components.UIFontSize(c)
	var runs []readmeRun
	hasImage := false
	slot.Content().Each(func(_ int, it doc.Item) bool {
		link, src, alt := markdown.PreviewReference(it)
		link = plugins.ReadmeURL(p.repo, link, false)
		if !ui.SafeToOpen(link) {
			link = ""
		}
		if src != "" {
			hasImage = true
			runs = append(runs, readmeRun{image: src, alt: alt, link: link})
			return true
		}
		span := markdownSpan(semantic, it, size.Size(scale), ink, weight)
		if span.Text == "" {
			return true
		}
		if link != "" {
			span.Color, span.Underline = semantic.Icon.Accent, true
		}
		if n := len(runs); n == 0 || runs[n-1].image != "" || runs[n-1].link != link {
			runs = append(runs, readmeRun{link: link})
		}
		runs[len(runs)-1].spans = append(runs[len(runs)-1].spans, span)
		return true
	})
	if !hasImage {
		return readmeText(c, runs, size.LineHeight(scale))
	}
	row := ui.Row(c).Wrap().AlignItems(ui.Center).Gap(theme.Space04.DIPs(scale))
	row.Children(func() {
		start := 0
		drawText := func(end int) {
			if start == end || end-start == 1 && strings.TrimSpace(readmeLabel(runs[start].spans)) == "" {
				return
			}
			readmeText(c, runs[start:end], size.LineHeight(scale)).MaxWidthPercent(100).MinWidth(0)
		}
		for i, run := range runs {
			if run.image != "" {
				drawText(i)
				p.picture(c, semantic, run, scale)
				start = i + 1
			}
		}
		drawText(len(runs))
	})
	return row
}

func readmeLabel(spans []ui.Span) string {
	var label strings.Builder
	for _, span := range spans {
		label.WriteString(span.Text)
	}
	return label.String()
}

func readmeText(c *ui.Context, runs []readmeRun, lineHeight float32) ui.Element {
	if len(runs) == 1 && runs[0].link == "" {
		return ui.RichText(c, runs[0].spans...).FixedLineHeight(lineHeight)
	}
	return ui.RichText(c).FixedLineHeight(lineHeight).Children(func() {
		for _, run := range runs {
			if run.link == "" {
				ui.RichText(c, run.spans...)
			} else {
				ui.Link(c, "", run.link).Label(readmeLabel(run.spans)).Children(func() {
					ui.RichText(c, run.spans...)
				})
			}
		}
	})
}

func (p *readmePreview) table(c *ui.Context, semantic theme.Theme, n *doc.Node, scale float32) {
	shape := profile.TableShapeOf(n)
	k := scale / theme.DefaultUIFontSize
	minWidth := 104 * k * float32(len(shape.Columns))
	draw := func() {
		ui.Column(c).Width(max(minWidth, p.width)).Shrink(0).
			Role(ui.RoleTable).Gap(1).Padding(1).Background(semantic.Border.Variant).Radius(6 * k).Clip().Children(func() {
			for i, row := range n.Slot(0).Children() {
				face, role, weight := semantic.Surface.Page, ui.RoleCell, 0
				if i == 0 && shape.Header {
					face, role, weight = semantic.Surface.Inset, ui.RoleColumnHeader, 600
				}
				ui.Row(c).WidthPercent(100).Role(ui.RoleRow).Gap(1).AlignItems(ui.Stretch).Children(func() {
					for j, cell := range row.Slot(0).Children() {
						align := ui.Start
						switch shape.Columns[j].Align {
						case profile.AlignCenter:
							align = ui.Center
						case profile.AlignEnd:
							align = ui.End
						}
						ui.Column(c).Role(role).Background(face).Basis(0).Grow(1).MinWidth(0).Padding(6*k, 10*k).Children(func() {
							p.line(c, semantic, cell.Slot(0), theme.TextSmall, semantic.Text.Default, weight).
								WidthPercent(100).MinWidth(0).TextAlign(align).Justify(align)
						})
					}
				})
			}
		})
	}
	if minWidth > p.width {
		ui.ScrollHorizontal(c).WidthPercent(100).MinWidth(0).AlignItems(ui.Start).Children(draw)
	} else {
		draw()
	}
}

func (p *readmePreview) picture(c *ui.Context, semantic theme.Theme, run readmeRun, scale float32) {
	var source ui.ImageSource
	target := plugins.ReadmeURL(p.repo, run.image, true)
	if target != "" {
		entry := p.images[target]
		if entry == nil && len(p.images) < 24 {
			entry = &readmeImage{ready: make(chan struct{})}
			p.images[target] = entry
			wake := c.Services().Invalidate
			go func() {
				if data, err := p.fetch(p.ctx, target); err == nil {
					entry.source = decodeReadmeImage(data)
				}
				close(entry.ready)
				wake()
			}()
		}
		if entry != nil {
			select {
			case <-entry.ready:
				source = entry.source
			default:
			}
		}
	}
	label := run.alt
	if label == "" {
		label = locales.RoleFigure()
	}
	draw := func() {
		if source == nil {
			components.Label(c, label, theme.TextSmall, semantic.Text.Muted).MaxWidthPercent(100)
			return
		}
		w, h := ui.ImageSize(source)
		k := min(scale/theme.DefaultUIFontSize, 480/h)
		ui.Image(c, source).Width(w * k).MaxWidthPercent(100).AspectRatio(w / h).Fit(ui.Contain).Role(ui.RoleImage).Label(label)
	}
	if run.link == "" {
		draw()
		return
	}
	link := ui.ButtonBase(c).Role(ui.RoleLink).Label(label).Cursor(ui.CursorPointer).MaxWidthPercent(100).
		Tooltip(run.link).FocusRing(true)
	link.Children(draw)
	if link.Clicked() {
		c.OpenURL(run.link)
	}
}

func decodeReadmeImage(data []byte) ui.ImageSource {
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > (16<<20)/cfg.Height {
			return nil
		}
		if bitmap, err := ui.DecodeBitmapScaled(data, 1600); err == nil {
			return bitmap
		}
		return nil
	}
	if svg, err := ui.ParseSVG(data); err == nil {
		w, h := ui.ImageSize(svg)
		if w > 0 && h > 0 && !math.IsInf(float64(w/h), 0) && w/h > 0 {
			return svg
		}
	}
	return nil
}
