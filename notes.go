package citation

import (
	"bytes"
	"slices"
	"unicode"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
)

// noteCite is a citation in a document with a note style, and the number
// of the footnote it goes in.
type noteCite struct {
	n    *Citation
	note int
	// fn is the user's footnote that holds the citation, or nil for a
	// citation in the text, which gets a footnote of its own.
	fn *east.Footnote
}

// notes numbers the footnotes of a document with a note style, as Pandoc
// does: each citation in the text gets a new footnote, numbered together
// with the user's footnotes in document order.
type notes struct {
	cites []noteCite // in footnote order, the order to register them in
	count int        // the number of footnotes
	// list is the footnote extension's list of footnote definitions, or
	// nil if the document has none.
	list *east.FootnoteList
}

// planNotes numbers the footnotes of doc. It renumbers the user's
// footnotes and their references in place; Citation nodes are moved by
// notes.attach, once they are rendered.
//
// It runs before the footnote extension's transformer (priority 999),
// which adds the backlinks, sorts the footnotes by number, drops those
// never referenced and moves the list to the end of the document. Until
// then the list sits where the first definition was, and a footnote's
// number is set by its first reference, or -1 if there is none.
func planNotes(doc *ast.Document) *notes {
	ns := &notes{}
	renumber := map[int]int{}
	var links []*east.FootnoteLink
	var footnotes []*east.Footnote
	var fn *east.Footnote // the footnote being walked, if any
	// The walk function never returns an error.
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := node.(type) {
		case *east.FootnoteList:
			if entering && ns.list == nil {
				ns.list = n
			}
		case *east.Footnote:
			fn = nil
			if entering {
				fn = n
				footnotes = append(footnotes, n)
			}
		case *east.FootnoteLink:
			if entering && n.Index >= 0 {
				if renumber[n.Index] == 0 {
					ns.count++
					renumber[n.Index] = ns.count
				}
				links = append(links, n)
			}
		case *Citation:
			switch {
			case !entering:
			case fn == nil:
				ns.count++
				ns.cites = append(ns.cites, noteCite{n: n, note: ns.count})
			case fn.Index >= 0:
				// Its number is known once the walk has seen the
				// footnote's first reference, which may come later.
				ns.cites = append(ns.cites, noteCite{n: n, fn: fn})
			}
			// A citation in a footnote that is never referenced is not
			// rendered: the footnote extension drops the footnote.
		}
		return ast.WalkContinue, nil
	})
	for _, f := range footnotes {
		if f.Index >= 0 && renumber[f.Index] == 0 {
			ns.count++ // referenced only from a footnote never walked
			renumber[f.Index] = ns.count
		}
	}
	for i := range ns.cites {
		if c := &ns.cites[i]; c.fn != nil {
			c.note = renumber[c.fn.Index]
		}
	}
	for _, f := range footnotes {
		if f.Index >= 0 {
			f.Index = renumber[f.Index]
		}
	}
	for _, l := range links {
		l.Index = renumber[l.Index]
	}
	slices.SortStableFunc(ns.cites, func(a, b noteCite) int { return a.note - b.note })
	return ns
}

// attach moves each citation in the text into a new footnote, leaving a
// footnote reference in its place, and marks citations in the user's
// footnotes. The new footnotes join the footnote extension's list, which
// numbers and moves them with the others; without one, they get a list
// of their own at the end of the document.
func (ns *notes) attach(doc *ast.Document, source []byte, afterPunctuation bool) {
	list := ns.list
	own := list == nil
	if own {
		list = east.NewFootnoteList()
	}
	for _, c := range ns.cites {
		n := c.n
		if c.fn != nil {
			n.form = formInNote
			continue
		}
		n.Narrative = n.Narrative && hasAuthor(n)
		if !n.Narrative {
			trimSpaceBefore(n, source)
		}
		if afterPunctuation {
			movePunctuation(n, source)
		}
		text := &Citation{Cites: n.Cites, Narrative: n.Narrative, rendered: n.rendered, affixes: n.affixes, form: formNoteText}
		p := ast.NewParagraph()
		p.AppendChild(p, text)
		fn := east.NewFootnote(nil)
		fn.Index = c.note
		fn.AppendChild(fn, p)
		if own {
			// The footnote extension's transformer adds the backlinks to
			// its own list only.
			back := east.NewFootnoteBacklink(c.note)
			back.RefCount = 1
			p.AppendChild(p, back)
		}
		list.AppendChild(list, fn)

		link := east.NewFootnoteLink(c.note)
		link.RefCount = 1
		n.AppendChild(n, link)
		n.form = formNoteRef
	}
	list.Count = ns.count
	if own && list.HasChildren() {
		doc.AppendChild(doc, list)
	}
}

// trimSpaceBefore removes the space before a citation that becomes a
// superscript: "growing [@doe]." is "growing¹.", as Pandoc writes it.
func trimSpaceBefore(n ast.Node, source []byte) {
	if prev, ok := n.PreviousSibling().(*ast.Text); ok {
		prev.Segment = prev.Segment.TrimRightSpace(source)
		prev.SetSoftLineBreak(false)
	}
}

// movePunctuation puts the punctuation that follows a citation before its
// footnote reference, as Pandoc does: "growing¹)." becomes "growing).¹".
// After a narrative citation it goes between the author and the reference,
// "Doe,¹". It runs before the reference is added to n.
func movePunctuation(n *Citation, source []byte) {
	p := n.Parent()
	for {
		next, ok := n.NextSibling().(*ast.Text)
		if !ok {
			return
		}
		seg := next.Segment
		value := seg.Value(source)
		end := bytes.IndexFunc(value, func(r rune) bool { return !movable(r) })
		if end < 0 {
			end = len(value)
		}
		if end == 0 && len(value) > 0 {
			return
		}
		moved := ast.NewTextSegment(seg.WithStop(seg.Start + end))
		if n.Narrative {
			n.AppendChild(n, moved)
		} else {
			p.InsertBefore(p, n, moved)
		}
		if end < len(value) || next.SoftLineBreak() || next.HardLineBreak() {
			next.Segment = seg.WithStart(seg.Start + end)
			return
		}
		p.RemoveChild(p, next)
	}
}

// movable reports whether a footnote reference goes after r. Pandoc moves
// it after all punctuation but dashes.
func movable(r rune) bool {
	return unicode.IsPunct(r) && (r == '-' || !unicode.Is(unicode.Pd, r))
}

// hasAuthor reports whether n, a narrative citation, renders an author. An
// unknown key has none, nor does a citation in a numeric style.
func hasAuthor(n *Citation) bool {
	if n.rendered == nil {
		return false
	}
	author, _ := n.rendered.NarrativeParts(citeproc.PandocHTML)
	return author != ""
}
