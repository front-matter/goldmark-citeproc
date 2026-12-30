package citation

import (
	"fmt"
	"html"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// htmlRenderer writes citations and the bibliography as Pandoc's HTML
// writer does, so CSS written for Pandoc output works.
type htmlRenderer struct{}

// RegisterFuncs implements renderer.NodeRenderer.
func (r *htmlRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(KindCitation, r.renderCitation)
	reg.Register(KindBibliography, r.renderBibliography)
	reg.Register(KindSpan, r.renderSpan)
}

// renderSpan writes a bracketed span as Pandoc does: the id, the classes,
// then the other attributes, with "data-" before names that are not HTML
// attributes ("key=v" is data-key="v"). Event handlers ("onclick") get
// the prefix too, so that a span can't run scripts.
func (r *htmlRenderer) renderSpan(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, err := w.WriteString("</span>")
		return ast.WalkContinue, err
	}
	var b strings.Builder
	b.WriteString("<span")
	attrs := node.Attributes()
	for _, first := range []string{"id", "class"} {
		if v, ok := node.AttributeString(first); ok {
			fmt.Fprintf(&b, ` %s="%s"`, first, html.EscapeString(attributeValue(v)))
		}
	}
	for _, a := range attrs {
		name := string(a.Name)
		if name == "id" || name == "class" {
			continue
		}
		fmt.Fprintf(&b, ` %s="%s"`, html.EscapeString(htmlAttributeName(name)), html.EscapeString(attributeValue(a.Value)))
	}
	b.WriteByte('>')
	_, err := w.WriteString(b.String())
	return ast.WalkContinue, err
}

// htmlAttributes are the global HTML attributes that Pandoc writes under
// their own name.
var htmlAttributes = map[string]bool{
	"accesskey": true, "autocapitalize": true, "autofocus": true, "contenteditable": true,
	"dir": true, "draggable": true, "enterkeyhint": true, "hidden": true, "inert": true,
	"inputmode": true, "is": true, "itemid": true, "itemprop": true, "itemref": true,
	"itemscope": true, "itemtype": true, "lang": true, "nonce": true, "popover": true,
	"role": true, "slot": true, "spellcheck": true, "style": true, "tabindex": true,
	"title": true, "translate": true,
}

// htmlAttributeName returns the name to write attribute name under.
func htmlAttributeName(name string) string {
	lower := strings.ToLower(name)
	if htmlAttributes[lower] || strings.HasPrefix(lower, "data-") || strings.HasPrefix(lower, "aria-") {
		return name
	}
	return "data-" + name
}

// renderCitation writes <span class="citation" data-cites="…">. Unknown
// keys are shown in bold with a question mark, as Pandoc does. In a note
// style, the span in the text holds the footnote reference (after the
// author, for a narrative citation), and the footnote holds the citation,
// as Pandoc writes them.
func (r *htmlRenderer) renderCitation(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*Citation)
	if n.form == formNoteRef {
		if !entering {
			_, err := w.WriteString("</span>")
			return ast.WalkContinue, err
		}
		_, err := w.WriteString(citationSpanTag(n))
		if err == nil && n.Narrative && n.rendered != nil {
			author, _ := n.rendered.NarrativeParts(citeproc.HTML)
			_, err = w.WriteString(n.affixes.expand(author))
		}
		return ast.WalkContinue, err // the children hold the footnote reference
	}
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	var b strings.Builder
	if n.form != formNoteText {
		b.WriteString(citationSpanTag(n))
	}
	missing := n.Keys()
	if n.rendered != nil {
		missing = n.rendered.Missing
	}
	for _, k := range missing {
		fmt.Fprintf(&b, "<strong>%s?</strong>", html.EscapeString(k))
	}
	if n.rendered != nil {
		b.WriteString(n.affixes.expand(citationHTML(n)))
	}
	if n.form != formNoteText {
		b.WriteString("</span>")
	}
	_, err := w.WriteString(b.String())
	return ast.WalkSkipChildren, err
}

func citationSpanTag(n *Citation) string {
	return fmt.Sprintf(`<span class="citation" data-cites="%s">`, html.EscapeString(strings.Join(n.Keys(), " ")))
}

// citationHTML formats a citation for its form.
func citationHTML(n *Citation) string {
	switch n.form {
	case formNoteText:
		s := n.rendered.Format(citeproc.HTML)
		if n.Narrative {
			_, s = n.rendered.NarrativeParts(citeproc.HTML)
		}
		return capitalizeFirst(s)
	case formInNote:
		// Pandoc writes a citation within a note as part of the
		// sentence: without the final period, and in parentheses unless
		// it is narrative.
		s := trimFinalPeriod(n.rendered.Format(citeproc.HTML))
		if n.Narrative || s == "" {
			return s
		}
		return "(" + s + ")"
	}
	return n.rendered.Format(citeproc.HTML)
}

// trimFinalPeriod removes a period at the end of s, also before closing
// tags and quotation marks: "Roe, “An Article.”" becomes "Roe, “An
// Article”", as Pandoc writes it.
func trimFinalPeriod(s string) string {
	i := len(s)
	for i > 0 {
		if s[i-1] == '>' {
			j := strings.LastIndexByte(s[:i], '<')
			if j < 0 || j+1 >= len(s) || s[j+1] != '/' {
				return s
			}
			i = j
			continue
		}
		r, size := utf8.DecodeLastRuneInString(s[:i])
		switch r {
		case '”', '’', '»', '"', '\'':
			i -= size
		case '.':
			return s[:i-size] + s[i:]
		default:
			return s
		}
	}
	return s
}

// capitalizeFirst upper-cases the first letter of the text in s, outside
// HTML tags, as a note that starts with a citation needs ("See Doe…",
// "Ibid.").
func capitalizeFirst(s string) string {
	inTag := false
	for i, r := range s {
		switch {
		case inTag:
			inTag = r != '>'
		case r == '<':
			inTag = true
		case r == '&' || !unicode.IsLetter(r):
			return s // an entity or a non-letter: leave it
		default:
			if !unicode.IsLower(r) {
				return s
			}
			return s[:i] + string(unicode.ToUpper(r)) + s[i+utf8.RuneLen(r):]
		}
	}
	return s
}

// renderBibliography writes <div id="refs" class="references
// csl-bib-body"> with one <div id="ref-key" class="csl-entry"> per entry.
func (r *htmlRenderer) renderBibliography(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	bib := node.(*Bibliography).bib
	class := "references csl-bib-body"
	if bib.Meta.HangingIndent {
		class += " hanging-indent"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div id="refs" class="%s" data-entry-spacing="%d"`, class, bib.Meta.EntrySpacing)
	if bib.Meta.LineSpacing > 1 {
		fmt.Fprintf(&b, ` data-line-spacing="%d"`, bib.Meta.LineSpacing)
	}
	b.WriteString(` role="list">` + "\n")
	for _, e := range bib.Entries {
		fmt.Fprintf(&b, "<div id=\"%s\" class=\"csl-entry\" role=\"listitem\">%s</div>\n",
			html.EscapeString(entryID(e.Key)), e.Format(citeproc.HTML))
	}
	b.WriteString("</div>\n")
	_, err := w.WriteString(b.String())
	return ast.WalkSkipChildren, err
}
