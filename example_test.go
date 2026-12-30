package citation_test

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/parser"

	citation "github.com/front-matter/goldmark-citeproc"
)

const exampleItems = `[
  {"id": "doe2020", "type": "book", "title": "A book", "publisher": "Acme",
   "author": [{"family": "Doe", "given": "Jane"}], "issued": {"date-parts": [[2020]]}}
]`

func Example() {
	items, err := citeproc.ParseItems(strings.NewReader(exampleItems))
	if err != nil {
		panic(err)
	}
	md := goldmark.New(goldmark.WithExtensions(
		citation.New(citation.WithItems(items), citation.WithLinkCitations(false)),
	))
	var out bytes.Buffer
	if err := md.Convert([]byte("As @doe2020 [p. 12] argues, it works [see @doe2020]."), &out); err != nil {
		panic(err)
	}
	fmt.Print(out.String())
	// Output:
	// <p>As <span class="citation" data-cites="doe2020">Doe (2020, p. 12)</span> argues, it works <span class="citation" data-cites="doe2020">(see Doe, 2020)</span>.</p>
	// <div id="refs" class="references csl-bib-body hanging-indent" data-entry-spacing="0" data-line-spacing="2" role="list">
	// <div id="ref-doe2020" class="csl-entry" role="listitem">Doe, J. (2020). <em>A book</em>. Acme.</div>
	// </div>
}

// A caller that renders many documents, such as Hugo, sets each
// document's settings on its parser.Context.
func ExampleWithDocumentOptions() {
	items, err := citeproc.ParseItems(strings.NewReader(exampleItems))
	if err != nil {
		panic(err)
	}
	md := goldmark.New(goldmark.WithExtensions(citation.New(citation.WithItems(items))))

	// From the page's front matter: suppress-bibliography: true, lang: de-DE.
	pc := parser.NewContext()
	citation.WithDocumentOptions(pc,
		citation.WithSuppressBibliography(true),
		citation.WithLocale("de-DE"),
		citation.WithLinkCitations(false),
	)
	var out bytes.Buffer
	if err := md.Convert([]byte("Siehe [@doe2020, S. 3]."), &out, parser.WithContext(pc)); err != nil {
		panic(err)
	}
	fmt.Print(out.String())
	// Output:
	// <p>Siehe <span class="citation" data-cites="doe2020">(Doe, 2020, S. 3)</span>.</p>
}
