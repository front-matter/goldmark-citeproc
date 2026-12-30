package citation_test

import (
	"strings"
	"testing"
	"time"

	"github.com/front-matter/citeproc"
	citation "github.com/front-matter/goldmark-citeproc"
)

// entry renders the bibliography entry of the only item in items, in APA.
func entry(t *testing.T, items *citeproc.Items) string {
	t.Helper()
	style, err := citeproc.LoadStyle(citeproc.Styles(), "apa")
	if err != nil {
		t.Fatal(err)
	}
	p, err := citeproc.NewProcessor(style, items, citeproc.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Nocite("*"); err != nil {
		t.Fatal(err)
	}
	entries := p.Bibliography().Entries
	if len(entries) != 1 {
		t.Fatalf("%d entries", len(entries))
	}
	return entries[0].Format(citeproc.PandocHTML)
}

// The entries are Pandoc 3.15's for the same references, but where noted.
func TestParseYAML(t *testing.T) {
	for _, tt := range []struct{ name, fields, want string }{
		{"markdown", `title: "A *starred* title with H~2~O, x^2^, **b**, [Caps]{.smallcaps}, [iPhone]{.nocase} & <i>tag</i>"`,
			`<em>A <em>starred</em> title with H<sub>2</sub>O, x<sup>2</sup>, <strong>b</strong>, <span class="smallcaps">Caps</span>, <span class="nocase">iPhone</span> &amp; <em>tag</em></em>.`},
		// Pandoc keeps code, links and strikeout as such.
		{"text only", "title: \"`code` [link](u) <https://x.org> ~~del~~ a < b\"", `<em>code link https://x.org del a &lt; b</em>.`},
		{"scalars as written", "title: 1.10\n  edition: 2", `<em>1.10</em> (2nd ed.).`},
		{"boolean", "title: true", `<em>true</em>.`},
		{"names", "title: T\n  author:\n  - {family: Doe, given: Jane}\n  - literal: The *Group*\n  issued: 2020", `Doe, J., &amp; The Group. (2020). <em>T</em>.`},
		{"one name", "title: T\n  author: {family: Doe, given: Jane}\n  issued: 2020", `Doe, J. (2020). <em>T</em>.`},
		{"name strings", "title: T\n  author: [Jane Doe, 'Doe, Jane']\n  issued: 2020", `Jane Doe, &amp; Doe, Jane. (2020). <em>T</em>.`},
		// Pandoc drops the "*" of a DOI.
		{"identifiers", "title: T\n  DOI: 10.1/a_*b*_c", `<em>T</em>. https://doi.org/10.1/a_*b*_c`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			items, err := citation.ParseYAML(strings.NewReader("---\nreferences:\n- id: a\n  type: book\n  " + tt.fields + "\n...\n"))
			if err != nil {
				t.Fatal(err)
			}
			got := strings.NewReplacer(" (n.d.).", "").Replace(entry(t, items))
			if got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestParseYAMLDates(t *testing.T) {
	for issued, want := range map[string]string{
		`2020-03-04`:              "2020, March 4",
		`"2020-03-04"`:            "2020, March 4",
		`2015`:                    "2015",
		`"2014-01/2014-03"`:       "2014, January–March",
		`2013~`:                   "ca. 2013",
		`"2020-21"`:               "2020, Spring",
		`{year: 2012, season: 1}`: "2012, Spring",
		`{year: 2012, month: 3, day: 4, circa: true}`: "ca. 2012, March 4",
		`{date-parts: [[2011, 1], [2012, 2]]}`:        "2011–2012, January–February",
		`{raw: "2010-05"}`:                            "2010, May",
		`{literal: "in *press*"}`:                     "in press",
		`[{year: 2017}, {year: 2018}]`:                "2017–2018",
		`[2017, 2018]`:                                "2017–2018",  // Pandoc: n.d.
		`circa 1900`:                                  "circa 1900", // Pandoc: n.d.
	} {
		items, err := citation.ParseYAML(strings.NewReader("- id: a\n  type: article-newspaper\n  title: T\n  issued: " + issued + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := entry(t, items); got != "<em>T</em>. ("+want+")." {
			t.Errorf("issued: %s: got %q, want %q", issued, got, want)
		}
	}
}

func TestParseYAMLStructure(t *testing.T) {
	parse := func(s string) (*citeproc.Items, error) { return citation.ParseYAML(strings.NewReader(s)) }
	items, err := parse("d: &d\n  type: book\n  title: Base\nreferences:\n- <<: *d\n  id: 1\n- id: b\n  title: B\n")
	if err != nil {
		t.Fatal(err)
	}
	if it, err := items.Lookup("1"); err != nil || it.Var("title") != "Base" || it.Type() != "book" {
		t.Errorf("merge key: %v, %v", it, err)
	}
	// Warnings have the line of the reference in the YAML.
	if w := items.Warnings(); len(w) != 1 || w[0].Line != 7 {
		t.Errorf("warnings %v", w)
	}
	if items, err := parse(""); err != nil || items.Len() != 0 {
		t.Errorf("empty: %v, %v", items, err)
	}
	for _, bad := range []string{"title: x\n", "just text\n", "- a\n- b\n", "a: [", "references: {id: a}\n"} {
		if _, err := parse(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// Front matter comes in the types of its decoder.
func TestParseReferences(t *testing.T) {
	type params map[string]any
	items, err := citation.ParseReferences([]params{{
		"id": 7, "type": "book", "title": "The *title*", "doi": "10.1/x_y_z", "volume": 1234567.0,
		"author": []any{map[any]any{"family": "Doe", "given": "Jane"}},
		"issued": time.Date(2020, 3, 4, 0, 0, 0, 0, time.UTC),
	}})
	if err != nil {
		t.Fatal(err)
	}
	it, err := items.Lookup("7")
	if err != nil {
		t.Fatal(err)
	}
	if it.Var("DOI") != "10.1/x_y_z" || it.Var("volume") != "1234567" {
		t.Errorf("DOI %q, volume %q", it.Var("DOI"), it.Var("volume"))
	}
	if got, want := entry(t, items), "Doe, J. (2020). <em>The <em>title</em></em> (Vol. 1234567). https://doi.org/10.1/x_y_z"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if items, err := citation.ParseReferences(nil); err != nil || items.Len() != 0 {
		t.Errorf("nil: %v, %v", items, err)
	}
	if _, err := citation.ParseReferences("x"); err == nil {
		t.Error("a string: no error")
	}
}

func FuzzParseYAML(f *testing.F) {
	f.Add("- id: a\n  title: \"*x* [y]{.z}\"\n  issued: {year: 2020}\n  author: [{literal: b}]\n")
	f.Add("references:\n- &a {id: a, issued: [2019, 2020]}\n- *a\n")
	f.Fuzz(func(_ *testing.T, s string) {
		_, _ = citation.ParseYAML(strings.NewReader(s)) // must not panic
	})
}
