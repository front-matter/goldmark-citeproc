// Package citation is a goldmark extension that renders Pandoc-style
// citations with the citeproc CSL processor
// (github.com/front-matter/citeproc).
//
// It recognises Pandoc's citation syntax:
//
//	[@doe2020]                      parenthetical: (Doe, 2020)
//	[see @doe2020, p. 33; @roe1999] several cites, prefix and locator
//	[-@doe2020]                     suppress the author: (2020)
//	@doe2020                        in-text: Doe (2020)
//	@doe2020 [p. 33]                in-text with a locator: Doe (2020, p. 33)
//	@{https://doi.org/10.5555/1}    a key with other characters, in braces
//
// After parsing, an AST transformer registers every citation of the
// document with one citeproc.Processor, in document order, so that
// disambiguation, year suffixes and numbering see the whole document.
// The bibliography replaces a `<div id="refs"></div>` (or `::: {#refs}`
// `:::`) placeholder, or is appended to the document. The HTML uses
// Pandoc's classes and ids (span.citation, div#refs, div#ref-<key>), so
// CSS written for Pandoc output works.
//
// # Usage
//
//	style, _ := citeproc.LoadStyle(citeproc.Styles(), "apa")
//	items, _ := citeproc.ParseItems(bibFile) // CSL-JSON; parse once, share
//	md := goldmark.New(goldmark.WithExtensions(
//		citation.New(citation.WithItems(items), citation.WithStyle(style)),
//	))
//
// Options given to New apply to all documents. A caller that renders many
// documents, such as Hugo, sets a document's own references, style and
// front matter settings with WithDocumentOptions on its parser.Context.
// The extension is safe for concurrent use.
//
// Unknown keys render as "**key?**", as in Pandoc, and are reported to
// the function set with WithWarnings as a *Warning wrapping ErrUnknownKey.
//
// A note style (citeproc.Style.IsNote) moves each citation in the text
// into a footnote of its own, numbered together with the document's
// footnotes, as Pandoc does. A narrative citation leaves the author in
// the text. Citations within footnotes stay there, in parentheses.
//
// Prefixes and suffixes are inline Markdown: "[*see* @doe2020, p. 3,
// **emphasis** added]". Emphasis is passed to citeproc as CSL rich text;
// code and links, which CSL lacks, are added to its output. Custom
// renderers get the result from Citation.HTML.
//
// Pandoc's bracketed spans that contain a citation, "[@doe2020]{.x}",
// become Span nodes with the attributes: in Pandoc, the brackets belong to
// the span and the citation is in-text. "-@doe2020" is an in-text
// citation with the author suppressed.
package citation
