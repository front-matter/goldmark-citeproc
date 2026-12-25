package citation

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// maxBracketLen bounds the scan for the "]" that closes a bracketed
// citation, so that a "[" without one costs linear time.
const maxBracketLen = 4096

// keyRe matches a plain citation key after "@": a letter, digit or "_",
// then alphanumerics, "_" and internal punctuation. Punctuation must be
// followed by an alphanumeric or "_", so trailing punctuation is not part
// of the key ("@doe2020." is doe2020) and doubled punctuation ends it
// ("@Foo_bar--baz" is Foo_bar), as in Pandoc.
var keyRe = regexp.MustCompile(`^[\p{L}\p{N}_](?:[\p{L}\p{N}_]|[:.#$%&\-+?<>~/][\p{L}\p{N}_])*`)

// entityRe matches the start of an HTML entity at the end of a string, so
// that the ";" ending "&amp;" does not separate cites.
var entityRe = regexp.MustCompile(`&(?:[A-Za-z][A-Za-z0-9]*|#[0-9]+|#[xX][0-9A-Fa-f]+)$`)

// crossRefRe matches Quarto cross-reference keys, which are not citations.
var crossRefRe = regexp.MustCompile(`^(?:fig|tbl|sec|eq|lst|thm|lem|cor|prp|cnj|def|exm|exr|sol|rem|alg)-`)

// citationParser parses Pandoc's citation syntax. It is registered ahead
// of goldmark's link parser, so it sees "[" first.
type citationParser struct{ e *Extender }

// Trigger implements parser.InlineParser.
func (p *citationParser) Trigger() []byte { return []byte{'[', '@'} }

// Parse implements parser.InlineParser.
func (p *citationParser) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	if p.e.cachedConfig(pc).Disabled {
		return nil
	}
	if block.Peek() == '@' {
		return parseNarrative(block)
	}
	return parseBracketed(block)
}

// parseNarrative parses the in-text "@key" and "@key [p. 33]".
func parseNarrative(block text.Reader) ast.Node {
	// "@" after a word character or most punctuation is not a citation:
	// me@example.org, or the "@" in a link label "[@doe](url)".
	if prev := block.PrecendingCharacter(); !unicode.IsSpace(prev) && prev != '(' {
		return nil
	}
	line, _ := block.PeekLine()
	key, n := scanKey(line)
	if key == "" {
		return nil
	}
	cite := Cite{Key: key}
	// A locator or suffix in brackets right after the key.
	rest := line[n:]
	skip := 0
	if len(rest) > 0 && rest[0] == ' ' {
		skip = 1
	}
	if len(rest) > skip && rest[skip] == '[' {
		if inner, end, ok := scanBracket(rest[skip:]); ok && !strings.Contains(inner, "@") && !isLinkAfter(rest[skip+end:]) {
			inner = strings.TrimSpace(inner)
			inner = unescape(inner)
			if strings.HasPrefix(inner, "{") || strings.HasPrefix(inner, ",") {
				cite.Rest = inner
			} else {
				cite.Rest = ", " + inner
			}
			n += skip + end
		}
	}
	block.Advance(n)
	return &Citation{Narrative: true, Cites: []Cite{cite}}
}

// parseBracketed parses "[see @a, p. 3; -@b]", which may span lines.
func parseBracketed(block text.Reader) ast.Node {
	line, seg := block.Position()
	inner, ok := readBracket(block)
	if !ok || !strings.Contains(inner, "@") || isLinkAfter([]byte{block.Peek()}) {
		block.SetPosition(line, seg)
		return nil
	}
	var cites []Cite
	for _, part := range splitCites(inner) {
		c, ok := parseCite(part)
		if !ok {
			// Every part must be a cite; otherwise this is ordinary text
			// (or a link label) for the other parsers.
			block.SetPosition(line, seg)
			return nil
		}
		cites = append(cites, c)
	}
	return &Citation{Cites: cites}
}

// readBracket consumes a "[...]" from block, across line ends, and
// returns its content with line ends as spaces. Nested brackets must
// balance; a backslash escapes the next character.
func readBracket(block text.Reader) (string, bool) {
	var b strings.Builder
	block.Advance(1) // "["
	depth := 0
	for b.Len() < maxBracketLen {
		c := block.Peek()
		switch c {
		case text.EOF:
			return "", false
		case '\\':
			block.Advance(1)
			if next := block.Peek(); next != text.EOF && next != '\n' {
				b.WriteByte('\\')
				b.WriteByte(next)
				block.Advance(1)
			}
			continue
		case '[':
			depth++
		case ']':
			if depth == 0 {
				block.Advance(1)
				return b.String(), true
			}
			depth--
		case '\n', '\r':
			c = ' '
		}
		b.WriteByte(c)
		block.Advance(1)
	}
	return "", false
}

// scanBracket is readBracket for a single line: it returns the content of
// the "[...]" at the start of s and the length of the whole bracket.
func scanBracket(s []byte) (string, int, bool) {
	depth := 0
	for i := 1; i < len(s) && i < maxBracketLen; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			depth++
		case ']':
			if depth == 0 {
				return string(s[1:i]), i + 1, true
			}
			depth--
		}
	}
	return "", 0, false
}

// isLinkAfter reports whether s, the text after a "]", makes the bracket
// a link: "[@doe](url)" or "[@doe][ref]".
func isLinkAfter(s []byte) bool { return len(s) > 0 && (s[0] == '(' || s[0] == '[') }

// splitCites splits the content of a bracketed citation at the ";" that
// separate its cites, outside braces.
func splitCites(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 && !entityRe.MatchString(s[start:i]) {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// parseCite parses one cite of a bracketed citation, "see -@doe2020, p. 3".
func parseCite(s string) (Cite, bool) {
	for at := 0; at < len(s); at++ {
		if s[at] != '@' {
			continue
		}
		// The "@" must start a word (or follow "-" for suppress-author).
		prev, _ := utf8.DecodeLastRuneInString(s[:at])
		if at > 0 && !unicode.IsSpace(prev) && prev != '-' {
			continue
		}
		key, n := scanKey([]byte(s[at:]))
		if key == "" {
			return Cite{}, false
		}
		c := Cite{Key: key, Rest: unescape(strings.TrimRightFunc(s[at+n:], unicode.IsSpace))}
		prefix := s[:at]
		if strings.HasSuffix(prefix, "-") {
			c.SuppressAuthor = true
			prefix = prefix[:len(prefix)-1]
		}
		c.Prefix = unescape(strings.TrimLeftFunc(prefix, unicode.IsSpace))
		return c, true
	}
	return Cite{}, false
}

// unescape resolves backslash escapes and entities in a prefix or suffix,
// as Markdown text; citeproc escapes the result again for HTML.
func unescape(s string) string {
	if !strings.ContainsAny(s, `\&`) {
		return s
	}
	b := util.UnescapePunctuations([]byte(s))
	b = util.ResolveNumericReferences(b)
	return string(util.ResolveEntityNames(b))
}

// scanKey reads "@key" or "@{key}" at the start of s and returns the key
// and the length read. It returns "" for no key, and for Quarto
// cross-references.
func scanKey(s []byte) (string, int) {
	if len(s) < 2 || s[0] != '@' {
		return "", 0
	}
	if s[1] == '{' {
		end := strings.IndexByte(string(s[2:]), '}')
		key := strings.TrimSpace(string(s[2 : 2+max(end, 0)]))
		if end < 0 || key == "" {
			return "", 0
		}
		return key, end + 3
	}
	key := keyRe.Find(s[1:])
	if key == nil || crossRefRe.Match(key) {
		return "", 0
	}
	return string(key), len(key) + 1
}
