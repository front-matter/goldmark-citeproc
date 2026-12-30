package citation

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Pandoc's inline extensions that CSL's rich text can express, for
// affixes: ^superscript^, ~subscript~, and the spans [x]{.smallcaps} and
// [x]{.nocase}. Their content is affix Markdown in turn.

// kindAffixMarkup is the kind of affixMarkup nodes.
var kindAffixMarkup = ast.NewNodeKind("CitationAffixMarkup")

// affixMarkup is content that goes in CSL rich-text tags: open and close
// around inner, the content's Markdown.
type affixMarkup struct {
	ast.BaseInline
	open, close string
	inner       string
}

func (n *affixMarkup) Kind() ast.NodeKind { return kindAffixMarkup }
func (n *affixMarkup) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Inner": n.inner}, nil)
}

// scriptParser parses Pandoc's ^superscript^ and ~subscript~: text up to
// the next unescaped "^" or "~", without spaces ("\ " is a space).
type scriptParser struct{}

func (scriptParser) Trigger() []byte { return []byte{'^', '~'} }

func (scriptParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	delim := line[0]
	if block.PrecendingCharacter() == rune(delim) {
		return nil
	}
	if len(line) > 1 && line[1] == delim {
		// "~~strike~~" is strikeout in Pandoc, which CSL can't express:
		// its text.
		if end := bytes.Index(line[2:], []byte("~~")); delim == '~' && end > 0 {
			block.Advance(end + 4)
			return &affixMarkup{inner: string(line[2 : 2+end])}
		}
		return nil
	}
	for i := 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case ' ', '\t', '\n', '\r':
			return nil
		case delim:
			if i == 1 {
				return nil
			}
			block.Advance(i + 1)
			tag := "sup"
			if delim == '~' {
				tag = "sub"
			}
			inner := strings.ReplaceAll(string(line[1:i]), `\ `, "\u00a0")
			return &affixMarkup{open: "<" + tag + ">", close: "</" + tag + ">", inner: inner}
		}
	}
	return nil
}

// affixSpanParser parses Pandoc's bracketed spans: [x]{.smallcaps} and
// [x]{.nocase} as CSL's spans; another span as its content, whose
// attributes CSL can't hold.
type affixSpanParser struct{}

func (affixSpanParser) Trigger() []byte { return []byte{'['} }

func (affixSpanParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	inner, n, ok := scanBracket(line)
	if !ok || n >= len(line) || line[n] != '{' {
		return nil
	}
	l, seg := block.Position()
	block.Advance(n)
	attrs, ok := parser.ParseAttributes(block)
	if !ok {
		block.SetPosition(l, seg)
		return nil
	}
	m := &affixMarkup{inner: inner}
	if v, ok := attrs.Find([]byte("class")); ok {
		classes := strings.Fields(string(v.([]byte)))
		switch {
		case hasClass(classes, "smallcaps"):
			m.open, m.close = `<span style="font-variant:small-caps;">`, "</span>"
		case hasClass(classes, "nocase"):
			m.open, m.close = `<span class="nocase">`, "</span>"
		}
	}
	return m
}

func hasClass(classes []string, c string) bool {
	for _, x := range classes {
		if x == c {
			return true
		}
	}
	return false
}
