package citation

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// ErrUnknownKey is wrapped by the Warning for a cited key that is not in
// the items.
var ErrUnknownKey = errors.New("citation: unknown key")

// Warning is a problem that doesn't stop rendering, passed to
// Config.Warn. Use errors.Is(w, ErrUnknownKey) to find unknown keys.
type Warning struct {
	// Line is the 1-based line of the citation in the Markdown source,
	// or 0 if the warning is not about one citation.
	Line int
	// Key is the citation key concerned, if any.
	Key string
	Err error
}

// Error implements error.
func (w *Warning) Error() string {
	if w.Line > 0 {
		return fmt.Sprintf("line %d: %v", w.Line, w.Err)
	}
	return w.Err.Error()
}

// Unwrap returns the underlying error.
func (w *Warning) Unwrap() error { return w.Err }

// defaultStyle is the embedded APA style, loaded on first use.
var defaultStyle = sync.OnceValues(func() (*citeproc.Style, error) {
	return citeproc.LoadStyle(citeproc.Styles(), "apa")
})

// placeholderHTML matches the HTML block `<div id="refs"></div>`.
var placeholderHTML = regexp.MustCompile(`(?is)^\s*<div\s+id\s*=\s*["']?refs["']?\s*>\s*</div>\s*$`)

// placeholderDiv matches Pandoc's fenced div "::: {#refs}\n:::", which
// goldmark parses as a paragraph.
var placeholderDiv = regexp.MustCompile(`^:{3,}\s*\{#refs\}\s*\n:{3,}\s*$`)

// transformer registers a document's citations with one citeproc
// Processor, in document order, and inserts the bibliography. All
// citations must be registered before any is rendered, because
// disambiguation, year suffixes and numbering depend on all of them.
type transformer struct{ e *Extender }

// Transform implements parser.ASTTransformer.
func (t *transformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	cfg := t.e.cachedConfig(pc)
	if cfg.Disabled {
		return
	}
	buildSpans(doc)
	source := reader.Source()
	warn := func(w *Warning) {
		if cfg.Warn != nil {
			cfg.Warn(w)
		}
	}

	var citations []*Citation
	var placeholder ast.Node
	// The walk function never returns an error.
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *Citation:
			citations = append(citations, n)
		case *ast.HTMLBlock, *ast.Paragraph:
			if placeholder == nil && isPlaceholder(n, source) {
				placeholder = n
				return ast.WalkSkipChildren, nil
			}
		}
		return ast.WalkContinue, nil
	})
	if len(citations) == 0 && len(cfg.Nocite) == 0 {
		removePlaceholder(placeholder)
		return
	}

	style := cfg.Style
	if style == nil {
		var err error
		if style, err = defaultStyle(); err != nil {
			warn(&Warning{Err: fmt.Errorf("citation: loading the default style: %w", err)})
			return
		}
	}
	items := cfg.Items
	if items == nil {
		var err error
		if items, err = emptyItems(); err != nil {
			warn(&Warning{Err: fmt.Errorf("citation: %w", err)})
			return
		}
	}
	opts := citeproc.Options{Locale: cfg.Locale, Locales: cfg.Locales, LinkURLs: cfg.LinkBibliography, MarkMissing: true, PandocCites: true}
	if cfg.LinkCitations {
		opts.CiteLink = func(key string) string { return "#" + entryID(key) }
	}
	proc, err := citeproc.NewProcessor(style, items, opts)
	if err != nil {
		warn(&Warning{Err: fmt.Errorf("citation: %w", err)})
		return
	}

	// A note style puts citations in footnotes, numbered together with
	// the user's, and positions ("ibid.") follow the footnotes' order.
	var ns *notes
	order := make([]noteCite, len(citations))
	for i, n := range citations {
		order[i] = noteCite{n: n}
	}
	if style.IsNote() {
		ns = planNotes(doc)
		order = ns.cites
	}
	for _, nc := range order {
		n := nc.n
		// A narrative citation in a footnote is written whole, as part of
		// the note's sentence.
		c := citeproc.Citation{Narrative: n.Narrative && nc.fn == nil, NoteNumber: nc.note}
		n.affixes = &placeholders{}
		for _, ct := range n.Cites {
			label, locator, suffix := splitRest(proc, ct.Rest)
			c.Items = append(c.Items, citeproc.CitationItem{
				Key: ct.Key, Prefix: affixRichText(ct.Prefix, n.affixes), Suffix: affixRichText(suffix, n.affixes),
				Label: label, Locator: locator, SuppressAuthor: ct.SuppressAuthor,
			})
		}
		r, err := proc.Cite(c)
		if err != nil {
			warn(&Warning{Line: lineOf(source, n), Err: fmt.Errorf("citation: %w", err)})
			continue
		}
		for _, k := range r.Missing {
			warn(&Warning{Line: lineOf(source, n), Key: k, Err: fmt.Errorf("%w %q", ErrUnknownKey, k)})
		}
		n.rendered = r
	}
	if ns == nil {
		for _, n := range citations {
			if n.rendered != nil && (!n.Narrative || !hasAuthor(n)) && superscript(n.rendered.Format(citeproc.PandocHTML)) {
				// A superscript citation follows the word, as in Pandoc:
				// "growing¹."
				trimSpaceBefore(n, source)
			}
		}
	}
	for _, k := range cfg.Nocite {
		if err := proc.Nocite(k); err != nil {
			warn(&Warning{Key: k, Err: fmt.Errorf("%w %q in nocite", ErrUnknownKey, k)})
		}
	}

	bib := proc.Bibliography()
	if cfg.SuppressBibliography || len(bib.Entries) == 0 {
		removePlaceholder(placeholder)
	} else {
		insertBibliography(doc, placeholder, &Bibliography{bib: bib}, cfg.ReferenceSectionTitle, pc)
	}
	if ns != nil {
		ns.attach(doc, source, cfg.NotesAfterPunctuation) // after the bibliography, which the notes follow
	}
}

// superscript reports whether the citation s, as HTML, is a superscript,
// possibly inside a link to its entry.
func superscript(s string) bool {
	if strings.HasPrefix(s, citeLinkOpen) {
		if i := strings.IndexByte(s, '>'); i >= 0 {
			s = s[i+1:]
		}
	}
	return strings.HasPrefix(s, "<sup>")
}

// splitRest splits the text after a cite's key into a locator label,
// locator and suffix: ", p. 3, emphasis added", " p. 3", "{ii, A}, suffix",
// or a suffix without a locator. "{}" says that there is none.
func splitRest(p *citeproc.Processor, rest string) (label, locator, suffix string) {
	label, locator, suffix = p.ParseLocator(strings.TrimPrefix(rest, ","))
	switch {
	case label == "":
		suffix = rest // no locator: with its comma
	case locator == "":
		label = ""
	}
	if strings.TrimSpace(suffix) == "" {
		suffix = ""
	}
	return unescape(label), unescape(locator), suffix
}

// isPlaceholder reports whether n marks where the bibliography goes.
func isPlaceholder(n ast.Node, source []byte) bool {
	lines := n.Lines()
	if lines.Len() == 0 {
		return false
	}
	var b bytes.Buffer
	for i := range lines.Len() {
		seg := lines.At(i)
		b.Write(seg.Value(source))
	}
	if _, ok := n.(*ast.HTMLBlock); ok {
		return placeholderHTML.Match(b.Bytes())
	}
	return placeholderDiv.Match(bytes.TrimRightFunc(b.Bytes(), unicode.IsSpace))
}

func removePlaceholder(n ast.Node) {
	if n != nil {
		n.Parent().RemoveChild(n.Parent(), n)
	}
}

// insertBibliography puts bib (after a heading, if title is set) in place
// of the placeholder, or at the end of the document. The heading is
// Pandoc's: <h1 class="unnumbered" id="bibliography">.
func insertBibliography(doc *ast.Document, placeholder, bib ast.Node, title string, pc parser.Context) {
	nodes := []ast.Node{bib}
	if title != "" {
		h := ast.NewHeading(1)
		h.AppendChild(h, ast.NewString([]byte(title)))
		id := []byte("bibliography")
		if pc != nil {
			id = pc.IDs().Generate(id, ast.KindHeading) // unique on the page
		}
		h.SetAttributeString("class", []byte("unnumbered"))
		h.SetAttributeString("id", id)
		nodes = []ast.Node{h, bib}
	}
	for _, n := range nodes {
		if placeholder != nil {
			placeholder.Parent().InsertBefore(placeholder.Parent(), placeholder, n)
		} else {
			doc.AppendChild(doc, n)
		}
	}
	removePlaceholder(placeholder)
}

// lineOf returns the 1-based line of n in source, or 0 if unknown.
func lineOf(source []byte, n ast.Node) int {
	pos := n.Pos()
	if pos < 0 || pos > len(source) {
		return 0
	}
	return 1 + bytes.Count(source[:pos], []byte{'\n'})
}

// entryID returns the HTML id of a bibliography entry, as Pandoc writes it.
func entryID(key string) string { return "ref-" + key }

// emptyItems is the item set for documents without references, so that
// every key is reported as unknown.
var emptyItems = sync.OnceValues(func() (*citeproc.Items, error) {
	return citeproc.ParseItems(strings.NewReader("[]"))
})
