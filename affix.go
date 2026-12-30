package citation

import (
	"bytes"
	"strings"
	"sync"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// affixParser parses a prefix or suffix as inline Markdown. It has no
// block parsers but paragraphs, so "# x" or "1. x" stay text. Pandoc's
// ^superscript^, ~subscript~ and [x]{.smallcaps} spans are parsed too;
// the span parser runs ahead of the link parser (200).
var affixParser = sync.OnceValue(func() parser.Parser {
	return parser.NewParser(
		parser.WithBlockParsers(util.Prioritized(parser.NewParagraphParser(), 1000)),
		parser.WithInlineParsers(append(parser.DefaultInlineParsers(),
			util.Prioritized(scriptParser{}, 500),
			util.Prioritized(affixSpanParser{}, 150),
		)...),
	)
})

// affixRichText converts the Markdown of a prefix or suffix to the rich
// text citeproc accepts in affixes, CSL's micro-HTML: emphasis becomes
// <i>, strong emphasis <b>, and Pandoc's ^superscript^, ~subscript~ and
// [x]{.smallcaps} <sup>, <sub> and small caps. Raw HTML is passed on, so
// CSL's tags (<i>, <sup>, <span class="nocase">, …) work, and citeproc
// escapes any other. Whitespace at either end is kept, as one space.
//
// What CSL lacks (code, links, ~~strikeout~~, spans with attributes)
// becomes placeholders, private-use characters that citeproc passes
// through; their HTML is added to h, for placeholders.expand once
// citeproc has rendered the citation. If h is nil, for the fields of
// references, only their text is kept.
func affixRichText(md string, h *placeholders) string {
	trimmed := strings.TrimFunc(md, unicode.IsSpace)
	if trimmed == "" {
		if md != "" {
			return " "
		}
		return ""
	}
	var b strings.Builder
	if trimmed[0] != md[0] {
		b.WriteByte(' ')
	}
	if !strings.ContainsAny(trimmed, "\\&*_`<[!^~\n") {
		b.WriteString(trimmed) // no Markdown: the common case
	} else {
		src := []byte(trimmed)
		doc := affixParser().Parse(text.NewReader(src))
		for p := doc.FirstChild(); p != nil; p = p.NextSibling() {
			if p != doc.FirstChild() {
				b.WriteByte(' ')
			}
			writeRich(&b, p, src, h)
		}
	}
	if trimmed[len(trimmed)-1] != md[len(md)-1] {
		b.WriteByte(' ')
	}
	return b.String()
}

// writeRich writes the children of n as CSL rich text.
func writeRich(b *strings.Builder, n ast.Node, src []byte, h *placeholders) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			// A "<" in text is not a tag: citeproc must not see it.
			t := unescape(string(c.Segment.Value(src)))
			if h != nil && strings.Contains(t, "<") {
				t = strings.ReplaceAll(t, "<", string(h.add("&lt;")))
			}
			b.WriteString(t)
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		case *ast.Emphasis:
			tag := "i"
			if c.Level == 2 {
				tag = "b"
			}
			b.WriteString("<" + tag + ">")
			writeRich(b, c, src, h)
			b.WriteString("</" + tag + ">")
		case *ast.CodeSpan:
			var code []byte
			for t := c.FirstChild(); t != nil; t = t.NextSibling() {
				if t, ok := t.(*ast.Text); ok {
					code = append(code, t.Segment.Value(src)...)
				}
			}
			if h == nil {
				b.Write(code)
				break
			}
			b.WriteRune(h.add("<code>" + string(util.EscapeHTML(code)) + "</code>"))
		case *ast.AutoLink:
			if h == nil {
				b.Write(c.Label(src))
				break
			}
			url := c.URL(src)
			if c.AutoLinkType == ast.AutoLinkEmail && !bytes.HasPrefix(bytes.ToLower(url), []byte("mailto:")) {
				url = append([]byte("mailto:"), url...)
			}
			b.WriteRune(h.link(url, nil))
			b.WriteRune(h.add(string(util.EscapeHTML(c.Label(src)))))
			b.WriteRune(h.add("</a>"))
		case *ast.Link:
			if h == nil {
				writeRich(b, c, src, h)
				break
			}
			b.WriteRune(h.link(c.Destination, c.Title))
			writeRich(b, c, src, h)
			b.WriteRune(h.add("</a>"))
		case *affixMarkup:
			if !c.html {
				b.WriteString(c.open + strings.TrimSpace(affixRichText(c.inner, h)) + c.close)
				break
			}
			if h == nil {
				b.WriteString(strings.TrimSpace(affixRichText(c.inner, h)))
				break
			}
			b.WriteRune(h.add(c.open))
			b.WriteString(strings.TrimSpace(affixRichText(c.inner, h)))
			b.WriteRune(h.add(c.close))
		case *ast.RawHTML:
			for i := range c.Segments.Len() {
				seg := c.Segments.At(i)
				b.Write(seg.Value(src))
			}
		default: // images: their text
			writeRich(b, c, src, h)
		}
	}
}

// placeholders holds the HTML in a citation's affixes that CSL lacks. Placeholder i is the rune placeholderBase+i, in Unicode's
// Supplementary Private Use Area-A, which text does not use.
type placeholders struct{ html []string }

const placeholderBase = 0xF0000

// add returns a placeholder for html.
func (h *placeholders) add(html string) rune {
	h.html = append(h.html, html)
	return rune(placeholderBase + len(h.html) - 1)
}

// isTag reports whether r is the placeholder of a tag, but for code.
func (h *placeholders) isTag(r rune) bool {
	if h == nil {
		return false
	}
	i := int(r) - placeholderBase
	return i >= 0 && i < len(h.html) && h.html[i][0] == '<' && !strings.HasPrefix(h.html[i], "<code>")
}

// link returns a placeholder for the start of a link. A dangerous URL
// (javascript:, …) gets a link without href, as goldmark writes it.
func (h *placeholders) link(dest, title []byte) rune {
	var b strings.Builder
	b.WriteString("<a")
	if !html.IsDangerousURL(dest) {
		b.WriteString(` href="`)
		b.Write(util.EscapeHTML(util.URLEscape(dest, true)))
		b.WriteByte('"')
	}
	if len(title) > 0 {
		b.WriteString(` title="`)
		b.Write(util.EscapeHTML(title))
		b.WriteByte('"')
	}
	b.WriteByte('>')
	return h.add(b.String())
}

// expand replaces the placeholders in s, citeproc's output, with their
// HTML.
func (h *placeholders) expand(s string) string {
	if h == nil || len(h.html) == 0 {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if i := int(r) - placeholderBase; i >= 0 && i < len(h.html) {
			b.WriteString(h.html[i])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
