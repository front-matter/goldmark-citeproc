package citation

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Pandoc has no attributes on citations: "[@doe2020]{.x}" is a bracketed
// span, "[...]{attributes}", around an in-text citation, rendered
// <span class="x">Doe (2020)</span>. This extension parses such spans
// when they contain a citation, as Pandoc does, and leaves other
// bracketed spans alone.
//
// The span's content is ordinary inline Markdown, so the parser emits
// markers: a spanStart for the "[" and a spanEnd for the "]{...}", with
// goldmark parsing what lies between. The transformer then moves the
// nodes between the markers into a Span.

// KindSpan is the kind of Span nodes.
var KindSpan = ast.NewNodeKind("CitationSpan")

// Span is Pandoc's bracketed span, "[@doe2020]{.x #id key=value}", for a
// span that contains a citation. Its attributes are the node's
// attributes.
type Span struct{ ast.BaseInline }

// Kind implements ast.Node.
func (n *Span) Kind() ast.NodeKind { return KindSpan }

// Dump implements ast.Node.
func (n *Span) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

var (
	kindSpanStart = ast.NewNodeKind("CitationSpanStart")
	kindSpanEnd   = ast.NewNodeKind("CitationSpanEnd")
)

// spanStart marks the "[" of a span; end is set when its "]" is parsed.
type spanStart struct {
	ast.BaseInline
	end *spanEnd
}

func (n *spanStart) Kind() ast.NodeKind            { return kindSpanStart }
func (n *spanStart) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// spanEnd marks the "]{...}" of a span. raw is its source, for a span
// that can't be built.
type spanEnd struct {
	ast.BaseInline
	attrs parser.Attributes
	raw   []byte
}

func (n *spanEnd) Kind() ast.NodeKind            { return kindSpanEnd }
func (n *spanEnd) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// pendingSpan is a span whose "[" is parsed and whose "]" is not yet.
type pendingSpan struct {
	start   *spanStart
	closeAt int // the source offset of the "]"
	// endLine and endSeg are the reader position after the "}".
	endLine int
	endSeg  text.Segment
	end     *spanEnd
	// bottom is the last emphasis delimiter before the span, as for a
	// link: emphasis within the span is resolved when it closes, so the
	// span binds tighter than emphasis around it, as in Pandoc.
	bottom ast.Node
}

var pendingSpansKey = parser.NewContextKey()

// openSpan parses the "[" of "[...]{attributes}" if the bracket holds a
// citation and the attributes follow right after it. It consumes only
// the "[", and records where the "]" is.
func openSpan(block text.Reader, pc parser.Context) ast.Node {
	line, seg := block.Position()
	inner, ok := readBracket(block)
	if !ok || block.Peek() != '{' || !hasCitation(inner) {
		block.SetPosition(line, seg)
		return nil
	}
	_, after := block.Position()
	closeAt := after.Start - 1
	attrs, ok := parser.ParseAttributes(block)
	endLine, endSeg := block.Position()
	block.SetPosition(line, seg)
	if !ok {
		return nil
	}
	block.Advance(1)
	start := &spanStart{}
	p := &pendingSpan{start: start, closeAt: closeAt, endLine: endLine, endSeg: endSeg}
	if d := pc.LastDelimiter(); d != nil {
		p.bottom = d
	}
	p.end = &spanEnd{attrs: attrs, raw: bytes.Clone(block.Source()[closeAt:endSeg.Start])}
	pending, _ := pc.Get(pendingSpansKey).([]*pendingSpan)
	pc.Set(pendingSpansKey, append(pending, p))
	return start
}

// closeSpan parses the "]{...}" of a span opened by openSpan.
func closeSpan(block text.Reader, pc parser.Context) ast.Node {
	pending, _ := pc.Get(pendingSpansKey).([]*pendingSpan)
	_, seg := block.Position()
	for i := len(pending) - 1; i >= 0; i-- {
		p := pending[i]
		if p.closeAt != seg.Start {
			continue
		}
		parser.ProcessDelimiters(p.bottom, pc)
		block.SetPosition(p.endLine, p.endSeg)
		pc.Set(pendingSpansKey, append(pending[:i:i], pending[i+1:]...))
		p.start.end = p.end
		return p.end
	}
	return nil
}

// hasCitation reports whether s, the content of a bracket, has an "@key"
// (or "-@key") that starts a word.
func hasCitation(s string) bool {
	for at := strings.IndexByte(s, '@'); at >= 0; {
		prev := byte(' ')
		if at > 0 {
			prev = s[at-1]
		}
		if prev == ' ' || prev == '\t' || prev == '(' || prev == '-' || prev == '[' {
			if key, _ := scanKey([]byte(s[at:])); key != "" {
				return true
			}
		}
		next := strings.IndexByte(s[at+1:], '@')
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return false
}

// buildSpans replaces each pair of span markers with a Span holding the
// nodes between them. A marker without its pair, or whose pair has
// another parent (emphasis across the span's boundary), becomes text.
func buildSpans(doc *ast.Document) {
	var starts []*spanStart
	var ends []*spanEnd
	// The walk function never returns an error.
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := node.(type) {
			case *spanStart:
				starts = append(starts, n)
			case *spanEnd:
				ends = append(ends, n)
			}
		}
		return ast.WalkContinue, nil
	})
	built := map[*spanEnd]bool{}
	// Innermost spans first, so that a span inside another is moved
	// with the outer span's content.
	for i := len(starts) - 1; i >= 0; i-- {
		s := starts[i]
		parent := s.Parent()
		if s.end == nil || s.end.Parent() != parent {
			parent.ReplaceChild(parent, s, ast.NewString([]byte("[")))
			continue
		}
		span := &Span{}
		for _, a := range s.end.attrs {
			span.SetAttribute(a.Name, a.Value)
		}
		for c := s.NextSibling(); c != s.end; {
			next := c.NextSibling()
			span.AppendChild(span, c)
			c = next
		}
		parent.ReplaceChild(parent, s, span)
		parent.RemoveChild(parent, s.end)
		built[s.end] = true
	}
	for _, e := range ends {
		if !built[e] {
			e.Parent().ReplaceChild(e.Parent(), e, ast.NewString(e.raw))
		}
	}
}

// attributeValue formats an attribute value that ParseAttributes read:
// a string, or a number, boolean or array.
func attributeValue(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}
