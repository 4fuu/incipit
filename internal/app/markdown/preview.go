package markdown

import (
	"strings"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
)

// These references belong to read-only previews, never to saved documents.
const (
	previewLink   doc.MarkKind = 0xffff
	previewImage  doc.Kind     = 0xffff
	previewTarget              = 1
	previewAlt                 = 2
	previewSource              = 3
)

var previewParser = newParser(extension.Linkify)

// ParsePreview uses the notebook parser but keeps web references and plain
// paragraphs for a read-only preview. Its nodes must not be inserted in a notebook.
func ParsePreview(raw string) []*doc.Node {
	clean, truncated := sanitizeMarkdownInput(raw)
	if truncated {
		slice := plainFallbackSlice(clean)
		if len(slice.Nodes) == 0 {
			return []*doc.Node{profile.NewParagraph(slice.Inline...)}
		}
		return slice.Nodes
	}
	return convertMarkdown(clean, previewParser, Options{preview: true}).blocks
}

// PreviewReference gives an inline preview item's link, image, and alt text.
func PreviewReference(it doc.Item) (link, image, alt string) {
	if it.Node != nil && it.Node.Kind() == previewImage {
		attrs := it.Node.Attrs()
		href, _ := attrs.Get(previewTarget)
		src, _ := attrs.Get(previewSource)
		label, _ := attrs.Get(previewAlt)
		return href.Text(), src.Text(), label.Text()
	}
	if mark, ok := it.Marks.Get(previewLink); ok {
		href, _ := mark.Attrs.Get(previewTarget)
		link = href.Text()
	}
	return
}

func (b *inlineBuilder) previewImage(src, alt string) {
	if src == "" {
		b.pushText(alt, nil)
		return
	}
	b.items = append(b.items, doc.NodeItem(doc.NewNode(previewImage, doc.MakeAttrs(
		doc.Field{Num: previewTarget, Value: doc.Text(b.link)},
		doc.Field{Num: previewAlt, Value: doc.Text(singleLineText(alt))},
		doc.Field{Num: previewSource, Value: doc.Text(src)},
	))))
}

// Read the text, links and images of README HTML without executing it.
func (b *inlineBuilder) previewHTML(raw string, active []doc.MarkKind) {
	z := html.NewTokenizer(strings.NewReader(raw))
	var skip string
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.TextToken:
			if skip == "" {
				b.pushText(sanitizeInlineText(string(z.Text())), active)
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := z.Token()
			if skip != "" {
				continue
			}
			switch tag.Data {
			case "script", "style", "iframe", "svg":
				skip = tag.Data
			case "br":
				b.pushText("\n", active)
			case "a":
				b.link = ""
				for _, a := range tag.Attr {
					if a.Key == "href" {
						b.link = a.Val
						break
					}
				}
			case "img":
				var src, alt string
				for _, a := range tag.Attr {
					switch a.Key {
					case "src":
						src = a.Val
					case "alt":
						alt = a.Val
					}
				}
				b.previewImage(src, alt)
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if skip != "" {
				if string(name) == skip {
					skip = ""
				}
			} else if string(name) == "a" {
				b.link = ""
			}
		}
	}
}
