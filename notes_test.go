package citation_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	citation "github.com/front-matter/goldmark-citeproc"
)

// convertNotes renders md with the Chicago notes style, without links so
// that the expected output stays readable, and with the footnote
// extension if footnotes is set.
func convertNotes(t *testing.T, md string, footnotes bool, opts ...citation.Option) (string, []error) {
	t.Helper()
	style, err := citeproc.LoadStyle(citeproc.Styles(), "chicago-notes-bibliography")
	if err != nil {
		t.Fatal(err)
	}
	var warnings []error
	opts = append([]citation.Option{
		citation.WithItems(testItems(t)),
		citation.WithStyle(style),
		citation.WithLinkCitations(false),
		citation.WithWarnings(func(err error) { warnings = append(warnings, err) }),
	}, opts...)
	exts := []goldmark.Extender{citation.New(opts...)}
	if footnotes {
		exts = append(exts, extension.Footnote)
	}
	var out bytes.Buffer
	if err := goldmark.New(goldmark.WithExtensions(exts...)).Convert([]byte(md), &out); err != nil {
		t.Fatal(err)
	}
	return out.String(), warnings
}

// ref is the footnote reference for note n, as goldmark writes it.
func ref(n string) string {
	return `<sup id="fnref:` + n + `"><a href="#fn:` + n + `" class="footnote-ref" role="doc-noteref">` + n + `</a></sup>`
}

var noteRe = regexp.MustCompile(`(?s)<li id="fn:(\d+)">\n<p>(.*?)&#160;<a href="#fnref:\d+"`)

// noteTexts returns the text of each footnote, by number.
func noteTexts(html string) map[string]string {
	notes := map[string]string{}
	for _, m := range noteRe.FindAllStringSubmatch(html, -1) {
		notes[m[1]] = m[2]
	}
	return notes
}

func TestNotes(t *testing.T) {
	tests := []struct {
		name, md, text string
		notes          map[string]string
	}{
		// The reference follows the punctuation, without the space before
		// it; later notes use the short form.
		{"in the text", "Antelopes run [@doe2020a, 33]. They do [@doe2020a, 40].",
			`<p>Antelopes run.<span class="citation" data-cites="doe2020a">` + ref("1") + `</span> They do.<span class="citation" data-cites="doe2020a">` + ref("2") + `</span></p>`,
			map[string]string{
				"1": "Jane Doe, <em>Antelopes</em> (Acme, 2020), 33.",
				"2": "Doe, <em>Antelopes</em>, 40.",
			}},
		// A note starts with a capital letter.
		{"prefix", "Antelopes run [see @roe1999]",
			`<p>Antelopes run<span class="citation" data-cites="roe1999">` + ref("1") + `</span></p>`,
			map[string]string{"1": "See Rick Roe, <span>“An Article,”</span> <em>Journal</em>, 1999, 1–9."}},
		// The author stays in the text; the note has the rest.
		{"narrative", "@doe2020a [33] says so.",
			`<p><span class="citation" data-cites="doe2020a">Jane Doe` + ref("1") + `</span> says so.</p>`,
			map[string]string{"1": "<em>Antelopes</em> (Acme, 2020), 33."}},
		{"unknown key", "Text [@nobody].",
			`<p>Text.<span class="citation" data-cites="nobody">` + ref("1") + `</span></p>`,
			map[string]string{"1": "<strong>Nobody?</strong>"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, footnotes := range []bool{false, true} {
				got, _ := convertNotes(t, tt.md, footnotes)
				if first := firstLine(got); first != tt.text {
					t.Errorf("footnotes %v: text\n%s\nwant\n%s", footnotes, first, tt.text)
				}
				if notes := noteTexts(got); !mapsEqual(notes, tt.notes) {
					t.Errorf("footnotes %v: notes %q, want %q\n%s", footnotes, notes, tt.notes, got)
				}
			}
		})
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Citation notes and the user's footnotes are numbered together; a
// citation in a footnote takes that footnote's number, for positions too.
func TestNotesWithFootnotes(t *testing.T) {
	md := `[^early]: Defined before it is used, citing [@doe2020a, 5].

Antelopes run [@doe2020a, 33]. They do[^early], and so @roe1999 says[^b].

[^b]: Roe again, as @roe1999 writes.

[^unused]: Never referenced [@doe2020b].
`
	got, warnings := convertNotes(t, md, true)
	if len(warnings) != 0 {
		t.Errorf("warnings: %v", warnings)
	}
	want := `<p>Antelopes run.<span class="citation" data-cites="doe2020a">` + ref("1") + `</span> They do` + ref("2") +
		`, and so <span class="citation" data-cites="roe1999">Rick Roe` + ref("3") + `</span> says` + ref("4") + `.</p>`
	if first := firstLine(got); first != want {
		t.Errorf("text\n%s\nwant\n%s", first, want)
	}
	wantNotes := map[string]string{
		"1": "Jane Doe, <em>Antelopes</em> (Acme, 2020), 33.",
		// In a footnote: in parentheses, without the final period.
		"2": `Defined before it is used, citing <span class="citation" data-cites="doe2020a">(Doe, <em>Antelopes</em>, 5)</span>.`,
		"3": "<span>“An Article,”</span> <em>Journal</em>, 1999, 1–9.",
		// A narrative citation in a footnote is written whole, without
		// the period, even inside the quotation marks.
		"4": `Roe again, as <span class="citation" data-cites="roe1999">Roe, <span>“An Article”</span></span> writes.`,
	}
	if notes := noteTexts(got); !mapsEqual(notes, wantNotes) {
		t.Errorf("notes %q\nwant %q\n%s", notes, wantNotes, got)
	}
	// The cited items only: not the one in the footnote never referenced.
	if strings.Contains(got, "Zebras") {
		t.Errorf("the unreferenced footnote's citation is in the output:\n%s", got)
	}
	// The footnotes follow the bibliography, as Pandoc writes them.
	if refs, fns := strings.Index(got, `id="refs"`), strings.Index(got, `class="footnotes"`); refs < 0 || fns < refs {
		t.Errorf("bibliography at %d, footnotes at %d", refs, fns)
	}
}

func TestNotesBibliographyAndLinks(t *testing.T) {
	got, _ := convertNotes(t, "Text [@roe1999].", false, citation.WithLinkCitations(true))
	if !strings.Contains(got, `<p><a href="#ref-roe1999" role="doc-biblioref">Rick Roe`) {
		t.Errorf("note does not link to the bibliography:\n%s", got)
	}
	if !strings.Contains(got, `<div id="ref-roe1999" class="csl-entry" role="listitem">Roe, Rick.`) {
		t.Errorf("no bibliography:\n%s", got)
	}
}

// An in-text style leaves the footnotes alone.
func TestNotesInTextStyle(t *testing.T) {
	got, _ := convert(t, "Text[^1].\n\n[^1]: See [@roe1999].\n")
	if strings.Contains(got, `fn:2`) || !strings.Contains(got, `(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)`) {
		t.Errorf("got\n%s", got)
	}
}

func TestCitationIsNote(t *testing.T) {
	style, err := citeproc.LoadStyle(citeproc.Styles(), "chicago-notes-bibliography")
	if err != nil {
		t.Fatal(err)
	}
	m := goldmark.New(goldmark.WithExtensions(citation.New(citation.WithItems(testItems(t)), citation.WithStyle(style))))
	src := []byte("Text [@roe1999].")
	doc := m.Parser().Parse(text.NewReader(src))
	var found bool
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if c, ok := n.(*citation.Citation); ok && entering && c.IsNote() {
			found = true
		}
		return ast.WalkContinue, nil
	})
	if !found {
		t.Error("no citation in the text is a note")
	}
}

func TestCitationHTML(t *testing.T) {
	m := goldmark.New(goldmark.WithExtensions(citation.New(citation.WithItems(testItems(t)), citation.WithLinkCitations(false))))
	src := []byte("Text [see `x` @roe1999].")
	doc := m.Parser().Parse(text.NewReader(src))
	var got []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if c, ok := n.(*citation.Citation); ok && entering {
			got = append(got, c.HTML())
		}
		return ast.WalkContinue, nil
	})
	if len(got) != 1 || got[0] != "(see <code>x</code> Roe, 1999)" {
		t.Errorf("HTML() = %q", got)
	}
	if (&citation.Citation{}).HTML() != "" {
		t.Error("HTML() of an unrendered citation is not empty")
	}
}

// FuzzNotes converts with a note style and footnotes, which move nodes.
func FuzzNotes(f *testing.F) {
	for _, s := range []string{
		"Text [@doe2020a].", "@roe1999 [5] says[^1].\n\n[^1]: As @roe1999 writes [@doe2020a].",
		"[^a]: [@roe1999]\n\nText[^a] [@roe1999]", "x\n[@roe1999]\n.", "[^1]: [@a]\n", "a [@roe1999] [@roe1999]; b",
		"[@roe1999]{.x}.", "x [-@roe1999]{.y}, [^1]\n\n[^1]: [*a* @roe1999]{.z}",
	} {
		f.Add(s)
	}
	style, err := citeproc.LoadStyle(citeproc.Styles(), "chicago-notes-bibliography")
	if err != nil {
		f.Fatal(err)
	}
	m := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote,
		citation.New(citation.WithItems(testItems(f)), citation.WithStyle(style))))
	f.Fuzz(func(t *testing.T, md string) {
		var out bytes.Buffer
		if err := m.Convert([]byte(md), &out); err != nil {
			t.Fatal(err)
		}
	})
}

func TestNotesAffixMarkdown(t *testing.T) {
	got, _ := convertNotes(t, "Text [*see* @roe1999, 3, [online](https://example.org)].", false)
	want := `<em>See</em> Rick Roe, <span>“An Article,”</span> <em>Journal</em>, 1999, 3, <a href="https://example.org">online</a>.`
	if notes := noteTexts(got); notes["1"] != want {
		t.Errorf("note\n%s\nwant\n%s", notes["1"], want)
	}
}
