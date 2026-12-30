package citation_test

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"

	citation "github.com/front-matter/goldmark-citeproc"
)

const refs = `[
 {"id": "doe2020a", "type": "book", "title": "Antelopes", "publisher": "Acme",
  "author": [{"family": "Doe", "given": "Jane"}], "issued": {"date-parts": [[2020]]}},
 {"id": "doe2020b", "type": "book", "title": "Zebras", "publisher": "Acme",
  "author": [{"family": "Doe", "given": "Jane"}], "issued": {"date-parts": [[2020]]}},
 {"id": "roe1999", "type": "article-journal", "title": "An article", "container-title": "Journal",
  "author": [{"family": "Roe", "given": "Rick"}], "issued": {"date-parts": [[1999]]}, "page": "1-9"},
 {"id": "https://doi.org/10.5555/1", "type": "book", "title": "By DOI", "publisher": "Acme",
  "author": [{"family": "Poe", "given": "Edgar"}], "issued": {"date-parts": [[2010]]}},
 {"id": "uncited", "type": "book", "title": "Never cited", "author": [{"family": "Zed"}], "issued": {"date-parts": [[2001]]}}
]`

func testItems(t testing.TB) *citeproc.Items {
	t.Helper()
	items, err := citeproc.ParseItems(strings.NewReader(refs))
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// convert renders md with the extension and Linkify, which must not turn
// citations into mailto links, and returns the HTML and the warnings.
func convert(t testing.TB, md string, opts ...citation.Option) (string, []error) {
	t.Helper()
	var warnings []error
	// Most tests check links to the entries, which are off by default.
	opts = append([]citation.Option{
		citation.WithItems(testItems(t)),
		citation.WithLinkCitations(true),
		citation.WithWarnings(func(err error) { warnings = append(warnings, err) }),
	}, opts...)
	m := goldmark.New(
		goldmark.WithExtensions(extension.Linkify, citation.New(opts...)),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
	var out bytes.Buffer
	if err := m.Convert([]byte(md), &out); err != nil {
		t.Fatal(err)
	}
	return out.String(), warnings
}

// firstLine returns the output up to the bibliography.
func firstLine(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	return first
}

func TestCitations(t *testing.T) {
	tests := []struct {
		name, md, want string
	}{
		{"parenthetical", "Text [@roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		// APA sorts the cites; each cite links to its own entry.
		{"two items with locator and prefix", "Text [see @roe1999, p. 3; @doe2020a].",
			`<p>Text <span class="citation" data-cites="roe1999 doe2020a">(see <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a>; <a href="#ref-doe2020a" role="doc-biblioref">Doe, 2020</a>)</span>.</p>`},
		{"suppress author", "Roe says [-@roe1999].",
			`<p>Roe says <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span>.</p>`},
		{"narrative", "As @roe1999 shows.",
			`<p>As <span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span> shows.</p>`},
		{"narrative with locator", "As @roe1999 [p. 33] shows.",
			`<p>As <span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999, p. 33</a>)</span> shows.</p>`},
		{"narrative at start of line", "@roe1999 shows.",
			`<p><span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span> shows.</p>`},
		{"trailing punctuation is not part of the key", "As shown by @roe1999.",
			`<p>As shown by <span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span>.</p>`},
		{"key in braces", "Text [@{https://doi.org/10.5555/1}].",
			`<p>Text <span class="citation" data-cites="https://doi.org/10.5555/1">(<a href="#ref-https://doi.org/10.5555/1" role="doc-biblioref">Poe, 2010</a>)</span>.</p>`},
		{"year suffixes across the document", "First [@doe2020a], then [@doe2020b].",
			`<p>First <span class="citation" data-cites="doe2020a">(<a href="#ref-doe2020a" role="doc-biblioref">Doe, 2020a</a>)</span>, then <span class="citation" data-cites="doe2020b">(<a href="#ref-doe2020b" role="doc-biblioref">Doe, 2020b</a>)</span>.</p>`},
		{"locator with suffix", "Text [@roe1999, pp. 3-5, emphasis added].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, pp. 3–5</a>, emphasis added)</span>.</p>`},
		{"suffix without locator", "Text [@roe1999, and elsewhere].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>, and elsewhere)</span>.</p>`},
		{"braces force a locator", "Text [@roe1999{ii, A}, suffix].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, pp. ii, A</a>, suffix)</span>.</p>`},
		{"chapter", "Text [@roe1999, chap. 2].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, Chapter 2</a>)</span>.</p>`},
		// CSL's micro-HTML in affixes is kept; other HTML is escaped.
		{"micro-HTML in prefix", "Text [<i>see</i> @roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<em>see</em> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"other HTML in prefix is escaped", `Text [<script>x</script><b onclick="x">y</b> @roe1999].`,
			`<p>Text <span class="citation" data-cites="roe1999">(&lt;script&gt;x&lt;/script&gt;&lt;b onclick="x"&gt;y&lt;/b&gt; <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"entities and escapes in affixes", `Text [this &amp; \[that\] @roe1999, p. 3 &lt;3].`,
			`<p>Text <span class="citation" data-cites="roe1999">(this &amp; [that] <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a> &lt;3)</span>.</p>`},
		// Markdown in prefixes and suffixes.
		{"emphasis in affixes", "Text [*see* @roe1999, p. 3, **emphasis** added].",
			`<p>Text <span class="citation" data-cites="roe1999">(<em>see</em> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a>, <strong>emphasis</strong> added)</span>.</p>`},
		{"locator without a comma", "Text [@roe1999 p. 3] [@roe1999 {p. x}, y] [@roe1999 {}, 3] [@roe1999 and 3 more].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a>)</span> ` +
				`<span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. x</a>, y)</span> ` +
				`<span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>, 3)</span> ` +
				`<span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a> and 3 more)</span>.</p>`},
		// Code and links, which CSL lacks, as Pandoc writes them.
		{"code and link in affixes", "Text [`a<b` and [a *link*](<https://example.org/a b> \"T\") @roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<code>a&lt;b</code> and <a href="https://example.org/a%20b" title="T">a <em>link</em></a> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"autolinks in affixes", "Text [<https://example.org> or <me@example.org> @roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="https://example.org">https://example.org</a> or <a href="mailto:me@example.org">me@example.org</a> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"dangerous link in affix", "Text [[x](javascript:alert(1)) @roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<a>x</a> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"emphasis in a narrative suffix", "As @roe1999 [p. 3, _my_ emphasis] shows.",
			`<p>As <span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999, p. 3</a>, <em>my</em> emphasis)</span> shows.</p>`},
		// Pandoc's superscript, subscript and small caps.
		{"pandoc inlines in affixes", "Text [see H~2~O and E=mc^2^ in @roe1999, p. 3, [nasa]{.smallcaps}].",
			`<p>Text <span class="citation" data-cites="roe1999">(see H<sub>2</sub>O and E=mc<sup>2</sup> in <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a>, <span class="smallcaps">nasa</span>)</span>.</p>`},
		// Block syntax stays text; an escaped asterisk is literal.
		{"no blocks in affixes", `Text [# 1. \*not\* @roe1999].`,
			`<p>Text <span class="citation" data-cites="roe1999">(# 1. *not* <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"emphasis across lines", "Text [*see\nalso* @roe1999].",
			`<p>Text <span class="citation" data-cites="roe1999">(<em>see also</em> <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>`},
		{"citation across lines", "Text [see\n@roe1999, p. 3].",
			`<p>Text <span class="citation" data-cites="roe1999">(see <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999, p. 3</a>)</span>.</p>`},
		{"unknown key", "Text [@nope].",
			`<p>Text <span class="citation" data-cites="nope">(<strong>nope?</strong>)</span>.</p>`},
		{"unknown and known key", "Text [@nope; @roe1999].",
			`<p>Text <span class="citation" data-cites="nope roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>; <strong>nope?</strong>)</span>.</p>`},

		// Not citations.
		{"email", "Write to me@example.org.",
			`<p>Write to <a href="mailto:me@example.org">me@example.org</a>.</p>`},
		{"link", "A [@roe1999](https://example.org) link.",
			`<p>A <a href="https://example.org"><span class="citation" data-cites="roe1999">Roe (<span>1999</span>)</span></a> link.</p>`},
		{"reference link", "A [@roe1999][x] link.\n\n[x]: https://example.org",
			`<p>A <a href="https://example.org"><span class="citation" data-cites="roe1999">Roe (<span>1999</span>)</span></a> link.</p>`},
		{"cross-reference", "See @fig-1 and [@tbl-2].", `<p>See @fig-1 and [@tbl-2].</p>`},
		{"bracket with a part that is not a cite", "Text [@roe1999; more].", `<p>Text [<span class="citation" data-cites="roe1999">Roe (<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span>; more].</p>`},
		{"bare at", "An @ sign and [@].", `<p>An @ sign and [@].</p>`},
		{"code span", "Code `[@roe1999]`.", `<p>Code <code>[@roe1999]</code>.</p>`},
		{"escaped at", `Text \@roe1999.`, `<p>Text @roe1999.</p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := convert(t, tt.md)
			if first := firstLine(got); first != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", first, tt.want)
			}
		})
	}
}

func TestLinkCitationsOff(t *testing.T) {
	got, _ := convert(t, "Text [@roe1999].", citation.WithLinkCitations(false))
	want := `<p>Text <span class="citation" data-cites="roe1999">(Roe, 1999)</span>.</p>`
	if first := firstLine(got); first != want {
		t.Errorf("got:\n%s\nwant:\n%s", first, want)
	}
}

func TestBibliography(t *testing.T) {
	got, warnings := convert(t, "First [@doe2020b], then @roe1999 and [@nope].\n")
	want := `<div id="refs" class="references csl-bib-body hanging-indent" data-entry-spacing="0" data-line-spacing="2" role="list">
<div id="ref-doe2020b" class="csl-entry" role="listitem">Doe, J. (2020). <em>Zebras</em>. Acme.</div>
<div id="ref-roe1999" class="csl-entry" role="listitem">Roe, R. (1999). An article. <em>Journal</em>, 1–9.</div>
</div>
`
	if !strings.HasSuffix(got, want) {
		t.Errorf("got:\n%s\nwant suffix:\n%s", got, want)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %q", warnings)
	}
	var w *citation.Warning
	if !errors.As(warnings[0], &w) || !errors.Is(w, citation.ErrUnknownKey) || w.Key != "nope" || w.Line != 1 {
		t.Errorf("warning = %#v", warnings[0])
	}
}

func TestBibliographyPlacement(t *testing.T) {
	tests := []struct {
		name, md string
		opts     []citation.Option
		want     string
	}{
		{"appended", "Text [@roe1999].\n\nMore.\n", nil,
			"<p>More.</p>\n<div id=\"refs\""},
		{"html placeholder", "Text [@roe1999].\n\n<div id=\"refs\"></div>\n\nMore.\n", nil,
			"</p>\n<div id=\"refs\" class=\"references csl-bib-body hanging-indent\" data-entry-spacing=\"0\" data-line-spacing=\"2\" role=\"list\">\n<div id=\"ref-roe1999\" class=\"csl-entry\" role=\"listitem\">Roe, R. (1999). An article. <em>Journal</em>, 1–9.</div>\n</div>\n<p>More.</p>\n"},
		{"fenced div placeholder", "Text [@roe1999].\n\n::: {#refs}\n:::\n\nMore.\n", nil,
			"</p>\n<div id=\"refs\" class=\"references csl-bib-body hanging-indent\" data-entry-spacing=\"0\" data-line-spacing=\"2\" role=\"list\">\n<div id=\"ref-roe1999\" class=\"csl-entry\" role=\"listitem\">Roe, R. (1999). An article. <em>Journal</em>, 1–9.</div>\n</div>\n<p>More.</p>\n"},
		{"section title", "Text [@roe1999].\n\n<div id=\"refs\"></div>\n",
			[]citation.Option{citation.WithReferenceSectionTitle("References")},
			"</p>\n<h1 class=\"unnumbered\" id=\"bibliography\">References</h1>\n<div id=\"refs\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := goldmark.New(
				goldmark.WithExtensions(citation.New(append([]citation.Option{citation.WithItems(testItems(t))}, tt.opts...)...)),
				goldmark.WithParserOptions(parser.WithAutoHeadingID()),
				goldmark.WithRendererOptions(html.WithUnsafe()),
			)
			var out bytes.Buffer
			if err := m.Convert([]byte(tt.md), &out); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !strings.Contains(got, tt.want) {
				t.Errorf("got:\n%s\nwant to contain:\n%s", got, tt.want)
			}
			if n := strings.Count(got, `id="refs"`); n != 1 {
				t.Errorf("%d bibliographies in:\n%s", n, got)
			}
		})
	}
}

func TestNoBibliography(t *testing.T) {
	tests := []struct {
		name, md string
		opts     []citation.Option
	}{
		{"no citations", "Plain text.\n\n<div id=\"refs\"></div>\n", nil},
		{"only unknown keys", "Text [@nope].", nil},
		{"suppressed", "Text [@roe1999].\n\n<div id=\"refs\"></div>\n",
			[]citation.Option{citation.WithSuppressBibliography(true)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := convert(t, tt.md, tt.opts...)
			if strings.Contains(got, "refs") {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestNocite(t *testing.T) {
	got, warnings := convert(t, "Text [@roe1999].", citation.WithNocite("uncited", "missing"))
	if !strings.Contains(got, `id="ref-uncited"`) || !strings.Contains(got, `id="ref-roe1999"`) {
		t.Errorf("got:\n%s", got)
	}
	if len(warnings) != 1 || !errors.Is(warnings[0], citation.ErrUnknownKey) {
		t.Errorf("warnings = %q", warnings)
	}

	got, _ = convert(t, "No citations.", citation.WithNocite("*"))
	if n := strings.Count(got, `class="csl-entry"`); n != 5 {
		t.Errorf("%d entries in:\n%s", n, got)
	}
}

func TestWarningLine(t *testing.T) {
	_, warnings := convert(t, "# Title\n\nText\nmore [@roe1999] and\n[@nope].\n")
	if len(warnings) != 1 {
		t.Fatalf("warnings = %q", warnings)
	}
	if got, want := warnings[0].Error(), `line 5: citation: unknown key "nope"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDocumentOptions(t *testing.T) {
	ext := citation.New(citation.WithItems(testItems(t)))
	m := goldmark.New(goldmark.WithExtensions(ext))

	style, err := citeproc.LoadStyle(citeproc.Styles(), "vancouver")
	if err != nil {
		t.Fatal(err)
	}
	render := func(md string, opts ...citation.Option) string {
		pc := parser.NewContext()
		citation.WithDocumentOptions(pc, opts...)
		var out bytes.Buffer
		if err := m.Convert([]byte(md), &out, parser.WithContext(pc)); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	if got := render("Text [@roe1999].", citation.WithStyle(style), citation.WithLinkCitations(false)); !strings.Contains(got, `data-cites="roe1999">(1)</span>`) {
		t.Errorf("vancouver: got:\n%s", got)
	}
	// The next document is back to the extension's options.
	if got := render("Text [@roe1999]."); !strings.Contains(got, "Roe, 1999") {
		t.Errorf("default: got:\n%s", got)
	}
	if got := render("Text [@roe1999] and me@example.org.", citation.WithDisabled(true)); got != "<p>Text [@roe1999] and me@example.org.</p>\n" {
		t.Errorf("disabled: got:\n%s", got)
	}
	// The locator label is read with the German locale's terms.
	if got := render("Text [@roe1999, Kap. 3].", citation.WithLocale("de-DE"), citation.WithNocite("doe2020a")); !strings.Contains(got, "(Roe, 1999, Kapitel 3)") || !strings.Contains(got, "ref-doe2020a") {
		t.Errorf("de-DE: got:\n%s", got)
	}
}

func TestNoItems(t *testing.T) {
	m := goldmark.New(goldmark.WithExtensions(citation.New()))
	var out bytes.Buffer
	if err := m.Convert([]byte("Text [@roe1999]."), &out); err != nil {
		t.Fatal(err)
	}
	want := "<p>Text <span class=\"citation\" data-cites=\"roe1999\">(<strong>roe1999?</strong>)</span>.</p>\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

// Other extensions must not break citations, and citations must not
// break them.
func TestWithOtherExtensions(t *testing.T) {
	m := goldmark.New(goldmark.WithExtensions(
		extension.GFM, extension.Footnote, extension.Typographer,
		citation.New(citation.WithItems(testItems(t))),
	))
	md := "\"Quoted\" text [see @roe1999, p. 3].[^1]\n\n[^1]: A note citing @doe2020a.\n\n- [ ] task\n"
	var out bytes.Buffer
	if err := m.Convert([]byte(md), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"&ldquo;Quoted&rdquo; text",
		`(see Roe, 1999, p. 3)`,
		`<a href="#fn:1" class="footnote-ref" role="doc-noteref">1</a>`,
		`data-cites="doe2020a"`,
		`<input disabled="" type="checkbox"> task`,
		`id="ref-doe2020a"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// One Extender serves documents on many goroutines, as in Hugo.
func TestConcurrent(t *testing.T) {
	m := goldmark.New(goldmark.WithExtensions(citation.New(citation.WithItems(testItems(t)))))
	want := ""
	var wg sync.WaitGroup
	results := make([]string, 16)
	for i := range results {
		wg.Go(func() {
			var out bytes.Buffer
			if err := m.Convert([]byte("A [@doe2020a], [@doe2020b] and @roe1999."), &out); err != nil {
				t.Error(err)
			}
			results[i] = out.String()
		})
	}
	wg.Wait()
	want = results[0]
	for i, r := range results {
		if r != want {
			t.Errorf("result %d differs:\n%s\nwant:\n%s", i, r, want)
		}
	}
}

func FuzzConvert(f *testing.F) {
	for _, s := range []string{
		"[@a]", "[see @a, p. 3; -@b]", "@a [p. 1]", "@{x}", "[@a\n@b]", "[[@a]]", `[\]@a]`, "[@a](x)", "@", "[@",
		"[@a]{.x}", "*a [b* @a]{#i k=v}", "[^x^ ~~y~~ [z]{.smallcaps} @a]", "[~a\\ ~ @a, ^[b]{.nocase}^]", "[[@a]{.in} *b]{.out}*", "[-@a]{}", "-@a", "[@a\n]{.x\n}",
	} {
		f.Add(s)
	}
	items := testItems(f)
	m := goldmark.New(goldmark.WithExtensions(extension.GFM, citation.New(citation.WithItems(items))))
	f.Fuzz(func(t *testing.T, md string) {
		var out bytes.Buffer
		if err := m.Convert([]byte(md), &out); err != nil {
			t.Fatal(err)
		}
	})
}
