# Hugo with citations

A build of [Hugo](https://gohugo.io) v0.170.0 with goldmark-citeproc, for sites that want Pandoc-style citations before Hugo supports them, and with template functions for scholarly metadata from [commonmeta](https://github.com/front-matter/commonmeta). It is not a fork. `build.sh` downloads Hugo's module at the version in `go.mod`, makes a patched copy in a temporary directory and compiles Hugo's `main` package against that copy:

- `patch/citations.go` is added to Hugo's `markup/goldmark` package. It maps a page's front matter to goldmark-citeproc options, loads bibliographies and styles, and reports warnings through Hugo's logger.
- `patch/convert.go.patch` adds two calls to `markup/goldmark/convert.go`. One registers the extension, and the other sets each page's options on its parser context.
- `patch/commonmeta` is added to Hugo's template functions, and `patch/tplimplinit.go.patch` registers it.

```bash
./build.sh            # writes bin/hugo; needs Go 1.27, no cgo
./bin/hugo version    # hugo v0.170.0-<goldmark-citeproc commit> …
```

The [releases](https://github.com/front-matter/goldmark-citeproc/releases) have a binary for Linux (amd64), built by `.github/workflows/release.yml` when a version is tagged.

Everything else is stock Hugo, so this works as a drop-in replacement for the standard (non-extended) Hugo binary. To move to a newer Hugo, change the version in `go.mod` and run `./build.sh`. If a patch doesn't apply, update it.

## Metadata functions

`commonmeta.Convert FORMAT METADATA` returns the metadata of a work, a map with the keys of the [commonmeta schema](https://commonmeta.org), as `bibtex`, `ris`, `csl` (CSL-JSON), `schemaorg` (JSON-LD) or `citation` (a formatted reference, as HTML). A key that the schema doesn't have is an error. A `citation` is in APA style, unless a map with options follows, with the name of an embedded `style` and a `locale`: `commonmeta.Convert "citation" $work (dict "style" "ieee" "locale" "en-GB")`.

```go-html-template
{{ $work := dict
  "id" "https://doi.org/10.5555/abc"
  "type" "BlogPost"
  "title" .Title
  "date_published" (.Date.Format "2006-01-02")
  "contributors" (slice (dict
    "type" "Person"
    "person" (dict "given_name" "Jane" "family_name" "Doe")
    "roles" (slice "Author")))
  "container" (dict "type" "Blog" "title" site.Title) }}
<pre>{{ commonmeta.Convert "bibtex" $work }}</pre>
```

`commonmeta.EncodeDOI PREFIX` returns a new random DOI as URL, for example in an archetype: `doi: {{ commonmeta.EncodeDOI "10.5555" }}`. The DOI is not registered. The function asks doi.org whether the DOI is taken, so don't use it in templates that run in every build.

## Front matter

Citations are off unless a page has a `bibliography` or `references` (or `citeproc: true`), so `@name` elsewhere on a site stays plain text. The keys are Pandoc's:

| Key | Meaning |
|---|---|
| `bibliography` | CSL-JSON or CSL YAML (`.yaml`, `.yml`) file(s), looked up in `assets/`, then in the project directory. The last file that has a key is used for it |
| `references` | inline references, a list with the fields of CSL YAML. They replace those with the same `id` in the `bibliography`. A list whose first entry has no `id` is ignored |
| `csl` | an embedded style (`apa`, `chicago-author-date`, `chicago-notes-bibliography`, `harvard-cite-them-right`, `ieee`, `modern-language-association`, `nlm-citation-sequence`, `vancouver`, `vancouver-nlm`) or a `.csl` file. A note style puts citations in footnotes |
| `lang` | the locale: `en-US`, `en-GB`, `de-DE`, `es-ES` or `fr-FR` |
| `nocite` | `"@*"` for all items, or `"@a, @b"` |
| `link-citations`, `suppress-bibliography` | `false` by default |
| `link-bibliography`, `notes-after-punctuation` | `true` by default |
| `reference-section-title` | an `<h1>` above the bibliography |
| `citeproc` | `false` turns citations off, `true` turns them on without a bibliography |

```markdown
---
title: Featured works
bibliography: bibliography/works.json
nocite: "@*"
---

<div id="refs"></div>
```

A page whose body is empty is never converted. So a page that only lists `nocite` items needs the `<div id="refs"></div>` placeholder, as above. Each bibliography file is parsed once per build, and parsed again only when the file changes. Unknown keys and invalid items are reported as warnings, with the file name. A bibliography or style that can't be loaded is reported as an error, which fails the build.

Inline references look like this:

```markdown
---
title: Notes
references:
- id: doe2020
  type: book
  title: Open *Science*
  author: [{family: Doe, given: Jane}]
  issued: 2020
---

As @doe2020 writes, …
```
