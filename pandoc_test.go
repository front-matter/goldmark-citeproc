package citation_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/front-matter/citeproc"
	citation "github.com/front-matter/goldmark-citeproc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/parser"
)

// supStyle is a numeric style whose citations are superscripts.
const supStyle = `<style xmlns="http://purl.org/net/xbiblio/csl" class="in-text" version="1.0">
  <citation><layout vertical-align="sup" delimiter=","><text variable="citation-number"/></layout></citation>
  <bibliography><layout><text variable="title"/></layout></bibliography>
</style>`

// render converts md with the test items and opts, with the extension's
// defaults otherwise, and heading ids as Hugo makes them.
func render(t *testing.T, md string, opts ...citation.Option) string {
	t.Helper()
	m := goldmark.New(
		goldmark.WithExtensions(citation.New(append([]citation.Option{citation.WithItems(testItems(t))}, opts...)...)),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
	var b bytes.Buffer
	if err := m.Convert([]byte(md), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The defaults and options that follow Pandoc 3.15.
func TestPandocDefaults(t *testing.T) {
	sup, err := citeproc.ParseStyle([]byte(supStyle))
	if err != nil {
		t.Fatal(err)
	}
	vancouver, err := citeproc.LoadStyle(citeproc.Styles(), "vancouver")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, md string
		opts     []citation.Option
		want     string
	}{
		// link-citations is off by default.
		{"no links", "Text [@roe1999].", nil,
			`<p>Text <span class="citation" data-cites="roe1999">(Roe, 1999)</span>.</p>`},
		// A superscript citation follows the word, before the punctuation.
		{"superscript", "Growing [@roe1999]. More\n[@roe1999], here.", []citation.Option{citation.WithStyle(sup)},
			`<p>Growing<span class="citation" data-cites="roe1999"><sup>1</sup></span>. More<span class="citation" data-cites="roe1999"><sup>1</sup></span>, here.</p>`},
		{"linked superscript", "Growing [@roe1999].", []citation.Option{citation.WithStyle(sup), citation.WithLinkCitations(true)},
			`<p>Growing<span class="citation" data-cites="roe1999"><sup><a href="#ref-roe1999" role="doc-biblioref">1</a></sup></span>.</p>`},
		// A numeric style has no author to put in the text.
		{"numeric narrative", "As @roe1999 says.", []citation.Option{citation.WithStyle(vancouver)},
			`<p>As <span class="citation" data-cites="roe1999">(1)</span> says.</p>`},
		{"superscript narrative", "As @roe1999 says.", []citation.Option{citation.WithStyle(sup)},
			`<p>As<span class="citation" data-cites="roe1999"><sup>1</sup></span> says.</p>`},
		{"markup in affixes", "[~~no~~ [a]{.b #c k=v} &lt;i&gt; @roe1999]", nil,
			`(<del>no</del> <span id="c" class="b" data-k="v">a</span> &lt;i&gt; Roe, 1999)`},
		{"special classes", "[@roe1999]{.underline} [@roe1999]{.smallcaps .x}", nil,
			`<p><u><span class="citation" data-cites="roe1999">Roe (1999)</span></u> <span class="x"><span class="smallcaps"><span class="citation" data-cites="roe1999">Roe (1999)</span></span></span></p>`},
		// Only spacings other than 1 are written.
		{"default spacing", "[@roe1999]", []citation.Option{citation.WithStyle(vancouver)},
			`<div id="refs" class="references csl-bib-body" role="list">`},
		{"section title", "[@roe1999]\n\n# Bibliography", []citation.Option{citation.WithReferenceSectionTitle("References")},
			`<h1 class="unnumbered" id="bibliography-1">References</h1>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, tt.md, tt.opts...)
			if !strings.Contains(got, tt.want) {
				t.Errorf("got\n%s\nwant it to contain\n%s", got, tt.want)
			}
		})
	}
}

// With notes-after-punctuation off, the footnote reference stays before
// the punctuation, as in Pandoc.
func TestNotesBeforePunctuation(t *testing.T) {
	got, _ := convertNotes(t, "Growing [@roe1999]. More [@roe1999], here.", false, citation.WithNotesAfterPunctuation(false))
	want := `<p>Growing<span class="citation" data-cites="roe1999">` + ref("1") + `</span>. More<span class="citation" data-cites="roe1999">` + ref("2") + `</span>, here.</p>`
	if first := firstLine(got); first != want {
		t.Errorf("got\n%s\nwant\n%s", first, want)
	}
}

// The punctuation that a footnote reference goes after, in Pandoc 3.15.
func TestNotesPunctuation(t *testing.T) {
	cite := `<span class="citation" data-cites="roe1999">` + ref("1") + `</span>`
	for md, want := range map[string]string{
		"x [@roe1999]). y":  "x)." + cite + " y",
		"x [@roe1999]?! y":  "x?!" + cite + " y",
		"x [@roe1999]… y":   "x…" + cite + " y",
		"x [@roe1999]— y":   "x" + cite + "— y",
		"x [@roe1999]$ y":   "x" + cite + "$ y",
		"x [@roe1999],\ny":  "x," + cite + "\ny",
		"As @roe1999, he":   `As <span class="citation" data-cites="roe1999">Rick Roe,` + ref("1") + "</span> he",
		"*By @roe1999*, he": `<em>By <span class="citation" data-cites="roe1999">Rick Roe` + ref("1") + "</span></em>, he",
		"As @nope, he":      `As,<span class="citation" data-cites="nope">` + ref("1") + "</span> he",
	} {
		got, _ := convertNotes(t, md, false)
		if !strings.HasPrefix(got, "<p>"+want+"</p>") {
			t.Errorf("%q: got\n%s\nwant\n%s", md, got, want)
		}
	}
}
