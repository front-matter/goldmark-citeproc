package citation_test

import (
	"testing"
)

// roe is the in-text citation of roe1999, as convert renders it.
const roe = `<span class="citation" data-cites="roe1999"><a href="#ref-roe1999" role="doc-biblioref">Roe</a> (<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span>`

// The expected output follows Pandoc 3.14.
func TestSpans(t *testing.T) {
	tests := []struct {
		name, md, want string
	}{
		// A bracketed span around an in-text citation: the brackets
		// belong to the span, so the citation is "Roe (1999)".
		{"attributes", `A [@roe1999]{.foo #bar key="v"}.`,
			`<p>A <span id="bar" class="foo" data-key="v">` + roe + `</span>.</p>`},
		{"text in the span", "[see @roe1999, p. 3]{.x}",
			`<p><span class="x">see ` + roe + `, p. 3</span></p>`},
		{"two citations", "[@roe1999; @roe1999]{.x}",
			`<p><span class="x">` + roe + `; ` + roe + `</span></p>`},
		{"markdown and a locator", "[*see* @roe1999 [p. 3]]{.x}",
			`<p><span class="x"><em>see</em> <span class="citation" data-cites="roe1999"><a href="#ref-roe1999" role="doc-biblioref">Roe</a> (<a href="#ref-roe1999" role="doc-biblioref">1999, p. 3</a>)</span></span></p>`},
		{"suppress author", "[-@roe1999]{lang=de}",
			`<p><span lang="de"><span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span></span></p>`},
		{"no attributes", "[@roe1999]{}",
			`<p><span>` + roe + `</span></p>`},
		{"nested", "[[@roe1999]{.in} b]{.out}",
			`<p><span class="out"><span class="in">` + roe + `</span> b</span></p>`},
		// The span binds tighter than emphasis, as a link does.
		{"emphasis across the start", "*a [b* @roe1999]{.x}",
			`<p>*a <span class="x">b* ` + roe + `</span></p>`},
		{"emphasis across the end", "[@roe1999 *a]{.x} b*",
			`<p><span class="x">` + roe + ` *a</span> b*</p>`},
		{"emphasis around", "**a [*b* @roe1999]{.x} c**",
			`<p><strong>a <span class="x"><em>b</em> ` + roe + `</span> c</strong></p>`},
		// An event handler can't run: it becomes a data- attribute.
		{"event handler", "[@roe1999]{onclick=\"alert(1)\" style=\"color: red\" aria-label=x}",
			`<p><span data-onclick="alert(1)" style="color: red" aria-label="x">` + roe + `</span></p>`},
		{"escaped value", `[@roe1999]{title="a&quot;<b>"}`,
			`<p><span title="a&amp;quot;&lt;b&gt;">` + roe + `</span></p>`},
		// Not spans.
		{"no citation", "[text only]{.x}", `<p>[text only]{.x}</p>`},
		{"space before the attributes", "x [@roe1999] {.x}",
			`<p>x <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span> {.x}</p>`},
		{"unclosed attributes", "[@roe1999]{.x",
			`<p><span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>{.x</p>`},
		{"link", "[@roe1999](u){.x}", `<p><a href="u">@roe1999</a>{.x}</p>`},
		{"after an in-text citation", "@roe1999{.y}", `<p>` + roe + `{.y}</p>`},
		// "-@key" outside a span: in-text, author suppressed.
		{"bare suppress author", "Text -@roe1999 here.",
			`<p>Text <span class="citation" data-cites="roe1999">(<a href="#ref-roe1999" role="doc-biblioref">1999</a>)</span> here.</p>`},
		{"dash in a word", "me-@roe1999 x", `<p>me-@roe1999 x</p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := convert(t, tt.md)
			if first := firstLine(got); first != tt.want {
				t.Errorf("got\n%s\nwant\n%s", first, tt.want)
			}
		})
	}
}

// In a note style, the citation in a span moves to a footnote; the span
// keeps the author.
func TestSpansNotes(t *testing.T) {
	got, _ := convertNotes(t, "Text [@roe1999]{.x} and [-@roe1999]{.y}.", false)
	want := `<p>Text <span class="x"><span class="citation" data-cites="roe1999">Rick Roe` + ref("1") +
		`</span></span> and <span class="y"><span class="citation" data-cites="roe1999">` + ref("2") + `</span></span>.</p>`
	if first := firstLine(got); first != want {
		t.Errorf("got\n%s\nwant\n%s", first, want)
	}
	if notes := noteTexts(got); notes["1"] != "“An Article,” <i>Journal</i>, 1999, 1–9." || notes["2"] != "“An Article.”" {
		t.Errorf("notes %q", notes)
	}
}
