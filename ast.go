package citation

import (
	"fmt"
	"strings"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark/ast"
)

// Cite is one cited item in a citation, as written in the source.
type Cite struct {
	// Key is the citation key, without "@" or braces.
	Key string
	// Prefix is the Markdown before the key ("see " in "[see @doe2020]").
	Prefix string
	// Rest is the Markdown after the key: a locator and suffix, as in
	// ", pp. 33-35, *emphasis* added" or "{ii, A}". The transformer splits
	// it with the locale's locator terms.
	Rest string
	// SuppressAuthor is set for "[-@doe2020]".
	SuppressAuthor bool
}

// KindCitation is the kind of Citation nodes.
var KindCitation = ast.NewNodeKind("Citation")

// Citation is an inline citation: "[@a; @b, p. 3]" or, if Narrative, the
// in-text "@a" or "@a [p. 3]".
type Citation struct {
	ast.BaseInline
	Cites []Cite
	// Narrative marks an in-text citation, rendered "Doe (2020)".
	Narrative bool

	rendered *citeproc.RenderedCitation
	form     form
	affixes  *placeholders // code and links in the prefixes and suffixes
}

// form is how a Citation is rendered. With an in-text style, every
// citation is formInline. A note style moves each citation in the text
// into a new footnote: the node in the text becomes a formNoteRef, with
// the footnote reference as its child, and the footnote holds a
// formNoteText copy. Citations in the user's own footnotes are formInNote.
type form int

const (
	formInline   form = iota
	formNoteRef       // the author for a narrative citation, then the reference
	formNoteText      // the footnote's text, capitalised
	formInNote        // in a footnote: in parentheses, without the final period
)

// Kind implements ast.Node.
func (n *Citation) Kind() ast.NodeKind { return KindCitation }

// Keys returns the keys of the cites, in source order.
func (n *Citation) Keys() []string {
	keys := make([]string, len(n.Cites))
	for i, c := range n.Cites {
		keys[i] = c.Key
	}
	return keys
}

// Rendered returns the formatted citation, or nil before the transformer
// has run (or if processing failed). Custom renderers use it with
// RenderedCitation.Missing, and HTML for the formatted citation.
func (n *Citation) Rendered() *citeproc.RenderedCitation { return n.rendered }

// HTML returns the formatted citation, citeproc's HTML with the code and
// links of the prefixes and suffixes, or "" if there is none. Use it
// instead of Rendered().Format(citeproc.PandocHTML), which has placeholders
// for them.
func (n *Citation) HTML() string {
	if n.rendered == nil {
		return ""
	}
	return n.affixes.expand(n.rendered.Format(citeproc.PandocHTML))
}

// Dump implements ast.Node.
func (n *Citation) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{
		"Keys":      strings.Join(n.Keys(), " "),
		"Narrative": fmt.Sprint(n.Narrative),
	}, nil)
}

// IsNote reports whether the citation was moved into a footnote, because
// the style is a note style. Its children then hold the footnote
// reference, and the footnote holds the formatted citation.
func (n *Citation) IsNote() bool { return n.form == formNoteRef }

// KindBibliography is the kind of Bibliography nodes.
var KindBibliography = ast.NewNodeKind("Bibliography")

// Bibliography is the rendered bibliography. It replaces a
// `<div id="refs"></div>` placeholder, or is appended to the document.
type Bibliography struct {
	ast.BaseBlock

	bib *citeproc.Bibliography
}

// Kind implements ast.Node.
func (n *Bibliography) Kind() ast.NodeKind { return KindBibliography }

// Bibliography returns the rendered bibliography, for custom renderers.
func (n *Bibliography) Bibliography() *citeproc.Bibliography { return n.bib }

// Dump implements ast.Node.
func (n *Bibliography) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Entries": fmt.Sprint(len(n.bib.Entries))}, nil)
}
