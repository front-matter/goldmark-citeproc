[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Reference](https://pkg.go.dev/badge/github.com/front-matter/goldmark-citeproc.svg)](https://pkg.go.dev/github.com/front-matter/goldmark-citeproc)

# goldmark-citeproc

goldmark-citeproc is a [goldmark](https://github.com/yuin/goldmark) extension that renders [Pandoc-style citations](https://pandoc.org/MANUAL.html#citations) with [citeproc](https://github.com/front-matter/citeproc), a CSL processor written in Go. goldmark is the Markdown parser in [Hugo](https://gohugo.io), so the same Markdown renders with Hugo, Pandoc and Quarto.

It is pure Go (no cgo). Its only dependencies are goldmark and citeproc, and citeproc needs nothing beyond the standard library and `golang.org/x/text`. This is an early release. The API may change before v1.0.

## Usage

```bash
go get github.com/front-matter/goldmark-citeproc   # requires Go 1.27
```

```go
import (
	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark"

	citation "github.com/front-matter/goldmark-citeproc"
)

style, err := citeproc.LoadStyle(citeproc.Styles(), "apa") // or citeproc.ParseStyle(data)
items, err := citeproc.ParseItems(bibFile)                // CSL-JSON, e.g. from Zotero

md := goldmark.New(goldmark.WithExtensions(
	citation.New(
		citation.WithItems(items),
		citation.WithStyle(style),       // default: the embedded APA style
		citation.WithLocale("en-US"),
		citation.WithWarnings(func(err error) { log.Println(err) }),
	),
))
err = md.Convert([]byte("As @doe2020 [p. 12] argues [see also @roe1999]."), &buf)
```

```html
<p>As <span class="citation" data-cites="doe2020"><a href="#ref-doe2020" role="doc-biblioref">Doe</a> (<a href="#ref-doe2020" role="doc-biblioref">2020, p. 12</a>)</span> argues <span class="citation" data-cites="roe1999">(see also <a href="#ref-roe1999" role="doc-biblioref">Roe, 1999</a>)</span>.</p>
<div id="refs" class="references csl-bib-body hanging-indent" data-entry-spacing="0" data-line-spacing="2" role="list">
<div id="ref-doe2020" class="csl-entry" role="listitem">Doe, J. (2020). <i>A book</i>. Acme.</div>
…
</div>
```

The HTML uses Pandoc's classes and ids, so CSS written for Pandoc output works. Styles and items are immutable and can be shared, and the extension is safe for concurrent use. Each document gets its own citeproc `Processor`, so numbering, year suffixes ("2020a") and disambiguation take the whole document into account.

### Citation syntax

| Markdown | APA output |
|---|---|
| `[@doe2020]` | (Doe, 2020) |
| `[@doe2020; @roe1999]` | (Doe, 2020; Roe, 1999) |
| `[see @doe2020, pp. 33-35, emphasis added]` | (see Doe, 2020, pp. 33–35, emphasis added) |
| `[-@doe2020]` or `-@doe2020` | (2020) |
| `@doe2020` | Doe (2020) |
| `@doe2020 [chap. 3]` | Doe (2020, Chapter 3) |
| `[@doe2020{ii, A}]` | braces force a locator |
| `@{https://doi.org/10.5555/1}` | a key with other characters |
| `[@doe2020]{.x #id key=v}` | `<span id="id" class="x" data-key="v">Doe (2020)</span>`, a span |

These follow Pandoc's rules:

- Keys start with a letter, digit or `_`. Trailing punctuation is not part of the key (`@doe2020.`).
- Locator labels are read with the locale's terms (`p.`, `chap.`, and in German `S.`, `Kap.`). A bare number is a page.
- Citations may span lines.
- Prefixes and suffixes are inline Markdown: `[*see* @doe2020, p. 3, **emphasis** added]`. Emphasis, code, links and autolinks work, and so do Pandoc's superscript (`^2^`), subscript (`~2~`), small caps (`[nasa]{.smallcaps}`) and `[iPhone]{.nocase}`. Other spans keep their text; strikeout (`~~x~~`) too, since CSL can't express it. CSL's own markup (`<i>`, `<b>`, `<sup>`, `<sub>`, `<span class="nocase">`, …) is kept, and other HTML is escaped. Block syntax (`# x`) stays text.
- These are not citations: email addresses (`me@example.org`), links (`[@doe](url)`), and Quarto cross-references (`@fig-1`, `[@tbl-2]`).

An unknown key renders as **doe2020?** and is reported to the `WithWarnings` function as a `*citation.Warning` that includes the line number. Use `errors.Is(err, citation.ErrUnknownKey)` to find these.

### Bibliography

The bibliography lists the cited items, and those added with `WithNocite` (`"*"` adds all of them). It replaces a placeholder if the document has one:

```markdown
<div id="refs"></div>
```

or Pandoc's fenced div:

```markdown
::: {#refs}
:::
```

Otherwise it is appended to the end of the document.

### Spans

Pandoc has no attributes on citations. It reads `[@doe2020]{.x}` as a bracketed span, `[...]{attributes}`, around an in-text citation, and so does this extension:

```markdown
[@doe2020]{.x #id key=v}      → <span id="id" class="x" data-key="v">Doe (2020)</span>
[see @doe2020, p. 3]{.x}      → <span class="x">see Doe (2020), p. 3</span>
[-@doe2020]{lang=de}          → <span lang="de">(2020)</span>
```

The brackets belong to the span, so the citation inside is in-text, not parenthetical. The span's content is Markdown, and the span binds tighter than emphasis around it, as a link does. Attribute names that are not HTML attributes get `data-` (`key=v` becomes `data-key="v"`), and so do event handlers (`onclick`), so that a span can't run scripts. Only spans that contain a citation are parsed; `[text]{.x}` stays text. The `{` must follow the `]` directly.

### Note styles

A note style, such as `chicago-notes-bibliography`, puts citations in footnotes, as Pandoc does:

```markdown
Open science is growing [@doe2020, 33]. @roe2019 disagrees.[^1]

[^1]: A note citing [@roe2019, 5].
```

- A citation in the text becomes a footnote of its own. The space before it is dropped, and the footnote reference follows any punctuation after it: "growing.¹".
- A narrative citation (`@roe2019`) leaves the author's name in the text, followed by the reference. The footnote has the rest of the citation.
- A citation inside your own footnote stays where it is. It is written in parentheses, without the final period.
- Citation footnotes and your own are numbered together, in document order. Positions follow that order: the first citation of an item is in full, later ones are short, and "ibid." if the style uses it.
- The footnotes come after the bibliography. If the document uses goldmark's footnote extension (`extension.Footnote`, which Hugo turns on by default), its renderer and options apply to citation footnotes too. Without it, the extension renders them with the footnote extension's defaults.

### Options

Options to `New` apply to every document. The names follow Pandoc's metadata keys.

| Option | Pandoc metadata | Default |
|---|---|---|
| `WithItems` | `bibliography`, `references` | none: every key is unknown |
| `WithStyle` | `csl` | embedded APA |
| `WithLocale`, `WithLocales` | `lang` | the style's default locale, else `en-US` |
| `WithNocite` | `nocite` | none |
| `WithLinkCitations` | `link-citations` | `true` |
| `WithLinkBibliography` | `link-bibliography` | `true` |
| `WithSuppressBibliography` | `suppress-bibliography` | `false` |
| `WithReferenceSectionTitle` | `reference-section-title` | none: no heading |
| `WithDisabled` | `citeproc: false` (Quarto) | `false` |
| `WithWarnings` | | warnings are dropped |

A program that renders many documents can set one document's own options on its `parser.Context`. They apply on top of the options given to `New`:

```go
pc := parser.NewContext()
citation.WithDocumentOptions(pc,
	citation.WithItems(pageItems),
	citation.WithLocale("de-DE"),
	citation.WithNocite("*"),
)
err = md.Convert(src, &buf, parser.WithContext(pc))
```

## Hugo

Stock Hugo can't load third-party goldmark extensions, so for now this needs a custom Hugo build. [hugo/](hugo/) builds one: Hugo v0.170.0 with this extension and per-page options from front matter, without a fork. [citeproc's docs/hugo-citations.md](https://github.com/front-matter/citeproc/blob/main/docs/hugo-citations.md) has the background and the plan to propose the extension to Hugo. The integration needs three small changes to `markup/goldmark/convert.go`:

1. Add `citation.New(...)` to the extension list in `newMarkdown`, ahead of Linkify, when it is enabled in the site configuration. The site's default style and bibliography are loaded once per build.
2. In `newParserContext`, call `citation.WithDocumentOptions` with the page's front matter (`bibliography`, `csl`, `lang`, `nocite`, …). The page is available from the converter's `DocumentContext`. Hugo resolves `bibliography` and `csl` through its resources (`assets/`, module mounts). It should parse each CSL-JSON file once and share it between pages.
3. Report `WithWarnings` warnings through Hugo's logger, with the page's file name. `Warning.Line` counts lines from the start of the content, after the front matter.

The citations are resolved in an AST transformer, during Hugo's `Parse` step, and stored on the nodes. Hugo's separate `Render` step therefore needs no change. Theme render hooks for citations and the bibliography would be a later addition. The `Citation` and `Bibliography` nodes already expose what such hooks need: `Keys`, `Rendered`, and `Bibliography().Entries` and `.Meta`.

## Not yet supported

Compared with Pandoc 3.15:

- Bibliography formats other than CSL-JSON. Pandoc also reads BibTeX, BibLaTeX, CSL YAML and RIS. In Hugo, `bibliography` and `csl` can't be URLs.
- `notes-after-punctuation: false`. In note styles, the footnote reference always follows the punctuation ("growing.¹"); Pandoc then keeps it before ("growing¹.").
- `citation-abbreviations`.
- Bracketed spans without a citation (`[text]{.x}`). Spans with a citation are parsed as Pandoc does.
- Output other than HTML. The extension's renderers write HTML, so it doesn't work with a Markdown renderer such as goldmark-markdown. A custom renderer can use citeproc's Text format through `Citation.Rendered().Format`, and its Markdown format once a citeproc release has it. Code and links in prefixes and suffixes then show as placeholder characters, because only `Citation.HTML` restores them.
- Inline `references` in Hugo front matter. See [hugo/README.md](hugo/README.md).

Differences from Pandoc 3.15:

- `link-citations` is on by default; in Pandoc it is off.
- `reference-section-title` adds an `<h2>` whose id comes from the title. Pandoc adds `<h1 class="unnumbered" id="bibliography">`.
- An unknown key renders as **doe2020?**. Pandoc keeps the style's punctuation around it: (**doe2020?**).
- A bracket that holds a citation and other text, `[@doe2020; more]`, stays text. Pandoc reads the citation in it as in-text: [Doe (2020); more].
- An `@` after `-`, `/`, `_` or a quotation mark (`x-@doe`, `"@doe"`) is not a citation. Pandoc treats it as one, and only letters, digits and `.` before the `@` stop it. The stricter rule keeps things like `https://example.org/@user` from becoming citations.
- A superscript citation in an in-text style keeps the space before it ("growing ¹."). Pandoc drops it ("growing¹.").
- In note styles, footnotes use goldmark's markup (`fn:1`, `div.footnotes`), not Pandoc's (`fn1`, `section.footnotes`).
- The bibliography always has `data-entry-spacing`; Pandoc writes it, and `data-line-spacing`, only when the style sets them.
- Span attributes use goldmark's attribute syntax, which is stricter than Pandoc's: a value with punctuation must be quoted (`onclick="f(1)"`). Event handlers get `data-`, so that a span can't run scripts; Pandoc writes them as they are.
- In prefixes and suffixes, text that looks like a CSL tag is read as one, even if escaped (`&lt;i&gt;`), because CSL's rich text has no escape. Strikeout and the attributes of other spans are dropped, since CSL can't express them, and small caps are written as citeproc's `style="font-variant:small-caps;"` span instead of Pandoc's `class="smallcaps"`.

## License

[MIT](LICENSE). The embedded CSL styles and locales come with citeproc and are licensed by the [CSL project](https://citationstyles.org/) under CC BY-SA 3.0.
