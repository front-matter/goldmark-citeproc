package citation

import (
	"fmt"
	"html"
	"strings"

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
}

// renderCitation writes <span class="citation" data-cites="…">. Unknown
// keys are shown in bold with a question mark, as Pandoc does.
func (r *htmlRenderer) renderCitation(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkSkipChildren, nil
	}
	n := node.(*Citation)
	var b strings.Builder
	fmt.Fprintf(&b, `<span class="citation" data-cites="%s">`, html.EscapeString(strings.Join(n.Keys(), " ")))
	missing := n.Keys()
	if n.rendered != nil {
		missing = n.rendered.Missing
	}
	for _, k := range missing {
		fmt.Fprintf(&b, "<strong>%s?</strong>", html.EscapeString(k))
	}
	if n.rendered != nil {
		b.WriteString(n.rendered.Format(citeproc.HTML))
	}
	b.WriteString("</span>")
	_, err := w.WriteString(b.String())
	return ast.WalkSkipChildren, err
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
