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

// renderSpan writes a bracketed span as Pandoc does (see spanTags).
func (r *htmlRenderer) renderSpan(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	open, closing := spanTags(node.Attributes())
	if !entering {
		open = closing
	}
	_, err := w.WriteString(open)
	return ast.WalkContinue, err
}

// spanClasses are the classes that Pandoc turns into markup of their own.
var spanClasses = map[string][2]string{
	"smallcaps": {`<span class="smallcaps">`, "</span>"},
	"underline": {"<u>", "</u>"},
	"ul":        {"<u>", "</u>"},
	"mark":      {"<mark>", "</mark>"},
}

// spanTags returns the tags of a bracketed span with attrs: the id, the
// classes, then the other attributes, with "data-" before names that are
// not HTML attributes ("key=v" is data-key="v"). Event handlers
// ("onclick") get the prefix too, so that a span can't run scripts. The
// classes in spanClasses become markup inside the span, which is left out
// if nothing else is left for it: [x]{.underline} is <u>x</u>.
func spanTags(attrs []ast.Attribute) (open, closing string) {
	var id, inner, others string
	var classes []string
	for _, a := range attrs {
		name, value := string(a.Name), attributeValue(a.Value)
		switch name {
		case "id":
			id = fmt.Sprintf(` id="%s"`, attrEscaper.Replace(value))
		case "class":
			for _, c := range strings.Fields(value) {
				if tags, ok := spanClasses[c]; ok {
					inner += tags[0]
					closing = tags[1] + closing
				} else {
					classes = append(classes, c)
				}
			}
		default:
			others += fmt.Sprintf(` %s="%s"`, attrEscaper.Replace(htmlAttributeName(name)), attrEscaper.Replace(value))
		}
	}
	if len(classes) > 0 {
		id += fmt.Sprintf(` class="%s"`, attrEscaper.Replace(strings.Join(classes, " ")))
	}
	if outer := id + others; outer != "" || inner == "" {
		return "<span" + outer + ">" + inner, closing + "</span>"
	}
	return inner, closing
}

// attrEscaper escapes an attribute value as Pandoc does.
var attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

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
			author, _ := n.rendered.NarrativeParts(citeproc.PandocHTML)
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
	if n.rendered != nil {
		// citeproc writes unknown cites in their place, as Pandoc does.
		s := citationHTML(n)
		if inLink(n) {
			s = unlinkCites(s)
		}
		b.WriteString(n.affixes.expand(s))
	} else {
		for _, k := range n.Keys() {
			fmt.Fprintf(&b, "<strong>%s?</strong>", html.EscapeString(k))
		}
	}
	if n.form != formNoteText {
		b.WriteString("</span>")
	}
	_, err := w.WriteString(b.String())
	return ast.WalkSkipChildren, err
}

// inLink reports whether n is inside a link, "[@doe](url)".
func inLink(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if _, ok := p.(*ast.Link); ok {
			return true
		}
	}
	return false
}

// citeLinkOpen starts the link from a cite to its bibliography entry.
const citeLinkOpen = `<a href="#ref-`

// unlinkCites turns the links from cites to their entries into spans, as
// Pandoc writes a citation inside a link: a link can't hold another.
func unlinkCites(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, citeLinkOpen)
		if i < 0 {
			break
		}
		end := strings.IndexByte(s[i:], '>')
		closing := strings.Index(s[i:], "</a>")
		if end < 0 || closing < end {
			break
		}
		b.WriteString(s[:i])
		b.WriteString("<span>")
		b.WriteString(s[i+end+1 : i+closing])
		b.WriteString("</span>")
		s = s[i+closing+len("</a>"):]
	}
	b.WriteString(s)
	return b.String()
}

func citationSpanTag(n *Citation) string {
	return fmt.Sprintf(`<span class="citation" data-cites="%s">`, html.EscapeString(strings.Join(n.Keys(), " ")))
}

// citationHTML formats a citation for its form.
func citationHTML(n *Citation) string {
	switch n.form {
	case formNoteText:
		s := n.rendered.Format(citeproc.PandocHTML)
		if n.Narrative {
			_, s = n.rendered.NarrativeParts(citeproc.PandocHTML)
		}
		return capitalizeFirst(s, n.affixes)
	case formInNote:
		// Pandoc writes a citation within a note as part of the
		// sentence: without the final period, and in parentheses unless
		// it is narrative.
		s := trimFinalPeriod(n.rendered.Format(citeproc.PandocHTML))
		if n.Narrative || s == "" {
			return s
		}
		return "(" + s + ")"
	}
	return n.rendered.Format(citeproc.PandocHTML)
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

// capitalizeFirst upper-cases the first letter of the text in s, as a note
// that starts with a citation needs ("See Doe…", "Ibid."), after any HTML
// tags, opening brackets and quotation marks. h holds the markup of s's
// placeholders; code and URLs keep their case.
func capitalizeFirst(s string, h *placeholders) string {
	inTag := false
	for i, r := range s {
		switch {
		case inTag:
			inTag = r != '>'
		case r == '<':
			inTag = true
		case h.isTag(r), r == '"', r == '\'', unicode.In(r, unicode.Ps, unicode.Pi):
		case !unicode.IsLower(r):
			return s
		default:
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
	// Pandoc writes the spacings that differ from CSL's default of 1.
	fmt.Fprintf(&b, `<div id="refs" class="%s"`, class)
	if bib.Meta.EntrySpacing != 1 {
		fmt.Fprintf(&b, ` data-entry-spacing="%d"`, bib.Meta.EntrySpacing)
	}
	if bib.Meta.LineSpacing != 1 {
		fmt.Fprintf(&b, ` data-line-spacing="%d"`, bib.Meta.LineSpacing)
	}
	b.WriteString(` role="list">` + "\n")
	for _, e := range bib.Entries {
		fmt.Fprintf(&b, "<div id=\"%s\" class=\"csl-entry\" role=\"listitem\">%s</div>\n",
			html.EscapeString(entryID(e.Key)), e.Format(citeproc.PandocHTML))
	}
	b.WriteString("</div>\n")
	_, err := w.WriteString(b.String())
	return ast.WalkSkipChildren, err
}
