package citation

import (
	"html"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// maxAttributesLen bounds the scan for the "}" that closes a span's
// attributes.
const maxAttributesLen = 4096

// parseSpanAttributes reads a span's attributes, "{#id .class key=value}",
// at the reader's position, as Pandoc does: values may be quoted with
// " or ' (with backslash escapes) or bare ("k=a(1)"), "-" is the class
// "unnumbered", the last id wins, classes add up and the first value of
// a key wins. It consumes the attributes and returns them in the order
// id, class, other keys; on a syntax error it consumes nothing and
// returns false.
func parseSpanAttributes(block text.Reader) ([]ast.Attribute, bool) {
	line, seg := block.Position()
	var src strings.Builder
	block.Advance(1) // "{"
	for {
		c := block.Peek()
		if c == text.EOF || src.Len() > maxAttributesLen {
			block.SetPosition(line, seg)
			return nil, false
		}
		block.Advance(1)
		if c == '}' && !openQuote(src.String()) {
			break
		}
		src.WriteByte(c)
	}
	attrs, ok := pandocAttributes(src.String())
	if !ok {
		block.SetPosition(line, seg)
	}
	return attrs, ok
}

// openQuote reports whether s, the attributes read so far, ends inside a
// quoted value, where "}" is text.
func openQuote(s string) bool {
	var q byte
	for i := 0; i < len(s); i++ {
		switch {
		case q != 0 && s[i] == '\\':
			i++
		case q != 0 && s[i] == q:
			q = 0
		case q == 0 && (s[i] == '"' || s[i] == '\'') && i > 0 && s[i-1] == '=':
			q = s[i]
		}
	}
	return q != 0
}

// pandocAttributes parses the content of "{…}".
func pandocAttributes(s string) ([]ast.Attribute, bool) {
	var id string
	var classes []string
	var keys []ast.Attribute
	seen := map[string]bool{}
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s == "" {
			break
		}
		var tok string
		switch s[0] {
		case '#':
			tok, s = cutToken(s[1:])
			if tok == "" || !isIdentifier(tok) {
				return nil, false
			}
			id = tok
			continue
		case '.':
			tok, s = cutToken(s[1:])
			if tok == "" {
				return nil, false
			}
			classes = append(classes, tok)
			continue
		case '-':
			if len(s) == 1 || unicode.IsSpace(rune(s[1])) {
				classes = append(classes, "unnumbered")
				s = s[1:]
				continue
			}
		}
		eq := strings.IndexByte(s, '=')
		if eq <= 0 || !isIdentifier(s[:eq]) {
			return nil, false
		}
		key := s[:eq]
		var val string
		var ok bool
		if val, s, ok = cutValue(s[eq+1:]); !ok {
			return nil, false
		}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, ast.Attribute{Name: []byte(key), Value: []byte(html.UnescapeString(val))})
		}
	}
	var attrs []ast.Attribute
	if id != "" {
		attrs = append(attrs, ast.Attribute{Name: []byte("id"), Value: []byte(id)})
	}
	if len(classes) > 0 {
		attrs = append(attrs, ast.Attribute{Name: []byte("class"), Value: []byte(strings.Join(classes, " "))})
	}
	for _, a := range keys {
		if string(a.Name) != "id" && string(a.Name) != "class" {
			attrs = append(attrs, a)
		}
	}
	return attrs, true
}

// cutToken splits s at the first space.
func cutToken(s string) (tok, rest string) {
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

// cutValue reads a value, quoted or bare, from the start of s.
func cutValue(s string) (val, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	q := s[0]
	if q != '"' && q != '\'' {
		val, rest = cutToken(s)
		return val, rest, true
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == q:
			return b.String(), s[i+1:], true
		default:
			b.WriteByte(c)
		}
	}
	return "", "", false
}

// isIdentifier reports whether s is a Pandoc identifier or key: letters,
// digits and "-_:.".
func isIdentifier(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_:.", r) {
			return false
		}
	}
	return s != ""
}
