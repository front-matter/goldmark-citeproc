# Changelog

All notable changes to this project are documented in this file. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the
project uses [Semantic Versioning](https://semver.org/). Before v1.0.0, minor
versions may change the API.

## [0.2.5] - 2027-01-01

### Fixed

- `commonmeta.Convert "schemaorg"` writes valid Schema.org without empty
  fields: the blog or journal is in `isPartOf`, not `periodical`. Requires
  commonmeta v0.36.1.

## [0.2.4] - 2027-01-01

### Added

- `commonmeta.Convert` takes the style and the locale of a formatted
  citation: `commonmeta.Convert "citation" $work (dict "style" "ieee")`.

## [0.2.3] - 2027-01-01

### Added

- The embedded styles `chicago-author-date`, `harvard-cite-them-right`,
  `ieee` and `vancouver-nlm`, and the locales `en-GB` and `fr-FR`, from
  citeproc v0.3.3.

### Changed

- Requires citeproc v0.3.3, with the official APA and MLA styles of
  February 2026. In APA, software without an author is cited by its
  publisher, and datasets are labelled "[Data set]". See citeproc's
  [changelog](https://github.com/front-matter/citeproc/blob/main/CHANGELOG.md)
  for all changes and fixes.

## [0.2.2] - 2026-12-31

### Added

- The Hugo build has template functions for scholarly metadata from
  [commonmeta](https://github.com/front-matter/commonmeta):
  `commonmeta.Convert` writes the metadata of a page as BibTeX, RIS,
  CSL-JSON, Schema.org or formatted citation, and `commonmeta.EncodeDOI`
  generates a DOI.

## [0.2.1] - 2026-12-30

### Added

- Markdown in prefixes and suffixes, as in Pandoc: `[*see* @doe2020, p. 3,
  **emphasis** added]`. Emphasis and strong emphasis are passed to citeproc
  as CSL rich text; code spans, links and autolinks are added to its
  output. Block syntax stays text.
- Pandoc's superscript (`^2^`), subscript (`~2~`), small caps
  (`[nasa]{.smallcaps}`), strikeout (`~~x~~`) and other spans (`[x]{.y}`)
  in prefixes and suffixes.
- `Citation.HTML` returns the formatted citation with the code and links of
  its affixes, for custom renderers.
- Pandoc's bracketed spans around citations, `[@doe2020]{.x #id key=v}`, as
  `Span` nodes: `<span id="id" class="x" data-key="v">Doe (2020)</span>`. As
  in Pandoc, the citation inside is in-text, and the span binds tighter
  than emphasis. Attribute names that aren't HTML attributes, and event
  handlers, get `data-`.
- `-@doe2020` outside brackets, an in-text citation with the author
  suppressed: "(2020)".
- CSL YAML bibliographies: `ParseYAML`, and `.yaml` and `.yml` files in
  Hugo's `bibliography`. As in Pandoc, text fields are Markdown.
- Inline `references` in front matter: `ParseReferences`, and `references`
  in Hugo, which turns citations on. An inline reference replaces one with
  the same key in the `bibliography`.
- `WithNotesAfterPunctuation` (`notes-after-punctuation` in Hugo front
  matter). Off, a footnote reference stays before the punctuation that
  follows it: "growing¹.".
- Locators without a comma, `[@doe2020 p. 3]`, a label in braces,
  `[@doe2020 {p. x}]`, and `{}` for no locator.

### Changed

The output now follows Pandoc 3.15 more closely. These change existing
pages:

- Links from citations to the bibliography are off by default. Turn them on
  with `WithLinkCitations(true)` or `link-citations: true`. They no longer
  include the author of an in-text citation.
- The HTML of citations and entries is Pandoc's: `<em>`, `<strong>`,
  `<span class="smallcaps">` and `<u>` for citeproc-js's `<i>`, `<b>` and
  inline styles; quoted titles are in a `<span>`.
- `WithReferenceSectionTitle` adds `<h1 class="unnumbered"
  id="bibliography">`, not an `<h2>` with an id from the title.
- An `@` starts a citation unless it follows a letter, a digit or `.`:
  also in `*@doe2020*`, `x/@doe2020`, `[@doe2020](url)` and
  `[@doe2020; more]`.
- An unknown key is shown inside its citation: "(Roe, 2019;
  **doe2020?**)".
- A cite with a prefix or suffix keeps its place when the style sorts
  cites, and an in-text citation in a numeric style is "(1)", without the
  author.
- A superscript citation has no space before it. A footnote reference
  follows all the punctuation after it ("growing).¹"), also after an author
  in the text ("Doe,¹").
- `data-entry-spacing` and `data-line-spacing` are written only if the
  style sets them to other than 1.
- In Hugo, if several `bibliography` files have the same key, the last one
  is used, as in Pandoc, not the first.
- `Cite.Prefix` and `Cite.Rest` hold the Markdown source; entities and
  backslash escapes are no longer resolved in them.
- Requires citeproc v0.3.1.

### Fixed

- An in-text citation in MLA without a locator was followed by "[CSL STYLE
  ERROR: …]".
- Text that looks like a CSL tag, `&lt;i&gt;` in a prefix or suffix, was
  read as one.

## [0.2.0] - 2026-12-30

### Added

- Note styles, such as `chicago-notes-bibliography`: citations in the text
  move into footnotes of their own, numbered together with the document's
  footnotes, as Pandoc does. The footnote reference follows punctuation,
  a narrative citation leaves the author in the text, and citations in
  the user's footnotes stay there, in parentheses. `Citation.IsNote`
  reports a citation that was moved.

### Changed

- Requires citeproc v0.3.0.

## [0.1.1] - 2026-12-25

### Added

- `hugo/build.sh` builds Hugo v0.170.0 with the extension, without a fork.
  Pages turn citations on with a `bibliography` in their front matter and
  set Pandoc's other metadata keys (`csl`, `lang`, `nocite`,
  `link-citations`, …). Unknown keys are reported as Hugo warnings with the
  file and line; a bibliography or style that can't be loaded fails the
  build. See [hugo/README.md](hugo/README.md).

## [0.1.0] - 2026-12-25

The first release.

### Added

- A goldmark extension that renders Pandoc-style citations with citeproc
  v0.2.1: `[@key]`, several cites with prefixes, locators and suffixes,
  `[-@key]`, in-text `@key` and `@key [p. 3]`, and keys in braces.
  Citations may span lines. Email addresses, links and Quarto
  cross-references are not citations.
- Locator labels are read with the locale's terms, and braces force a
  locator.
- The bibliography replaces a `<div id="refs"></div>` or `::: {#refs}`
  placeholder, or is appended. The HTML uses Pandoc's classes and ids.
- Options named after Pandoc's metadata (`WithItems`, `WithStyle`,
  `WithLocale`, `WithNocite`, `WithLinkCitations`, `WithLinkBibliography`,
  `WithSuppressBibliography`, `WithReferenceSectionTitle`, `WithDisabled`),
  for all documents or, with `WithDocumentOptions`, for one.
- Unknown keys render as **key?** and are reported as a `*Warning` with the
  line number, wrapping `ErrUnknownKey`.

[0.2.5]: https://github.com/front-matter/goldmark-citeproc/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/front-matter/goldmark-citeproc/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/front-matter/goldmark-citeproc/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/front-matter/goldmark-citeproc/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/front-matter/goldmark-citeproc/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/front-matter/goldmark-citeproc/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/front-matter/goldmark-citeproc/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/front-matter/goldmark-citeproc/releases/tag/v0.1.0
