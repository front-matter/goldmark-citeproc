package citation

import (
	"io/fs"

	"github.com/front-matter/citeproc"
	"github.com/yuin/goldmark/parser"
)

// Config holds the settings for rendering citations. The names follow
// Pandoc's metadata keys (bibliography, csl, lang, nocite, link-citations,
// …), so a caller such as Hugo can map front matter onto them directly.
type Config struct {
	// Items are the references, parsed once with citeproc.ParseItems and
	// shared between documents (Pandoc's bibliography).
	Items *citeproc.Items
	// Style is the citation style (Pandoc's csl); nil means the embedded
	// APA style.
	Style *citeproc.Style
	// Locale is the output locale, e.g. "en-US" (Pandoc's lang); empty
	// means the style's default locale, else "en-US".
	Locale string
	// Locales holds locale files ("locales-<tag>.xml"); nil means
	// citeproc's embedded locales.
	Locales fs.FS
	// Nocite lists keys to add to the bibliography without citing them;
	// "*" adds all items.
	Nocite []string
	// LinkCitations links each citation to its bibliography entry (off
	// by default, as in Pandoc).
	LinkCitations bool
	// LinkBibliography makes URLs and DOIs in the bibliography links.
	LinkBibliography bool
	// SuppressBibliography renders citations without a bibliography.
	SuppressBibliography bool
	// ReferenceSectionTitle, if set, adds a heading above the
	// bibliography, as Pandoc does: <h1 class="unnumbered"
	// id="bibliography">.
	ReferenceSectionTitle string
	// NotesAfterPunctuation puts the footnote reference of a note style
	// after the punctuation that follows a citation ("growing.¹"); off,
	// it stays before it ("growing¹."). On by default, as in Pandoc.
	NotesAfterPunctuation bool
	// Disabled turns citation processing off: "[@key]" and "@key" are
	// left to the other parsers (Quarto's citeproc: false).
	Disabled bool
	// Warn receives problems that don't stop rendering, such as unknown
	// keys (see Warning); nil drops them.
	Warn func(error)
}

// defaultConfig returns the settings before any Option is applied.
func defaultConfig() Config {
	return Config{LinkBibliography: true, NotesAfterPunctuation: true}
}

// Option changes a Config. Options are passed to New for all documents,
// or to WithDocumentOptions for one document.
type Option func(*Config)

// WithItems sets the references.
func WithItems(items *citeproc.Items) Option { return func(c *Config) { c.Items = items } }

// WithStyle sets the citation style.
func WithStyle(style *citeproc.Style) Option { return func(c *Config) { c.Style = style } }

// WithLocale sets the output locale, e.g. "de-DE".
func WithLocale(locale string) Option { return func(c *Config) { c.Locale = locale } }

// WithLocales sets the file system holding the locale files.
func WithLocales(fsys fs.FS) Option { return func(c *Config) { c.Locales = fsys } }

// WithNocite adds items to the bibliography without citing them; "*" adds
// all items.
func WithNocite(keys ...string) Option {
	return func(c *Config) { c.Nocite = append(c.Nocite, keys...) }
}

// WithLinkCitations turns links from citations to bibliography entries on
// or off (default off).
func WithLinkCitations(on bool) Option { return func(c *Config) { c.LinkCitations = on } }

// WithLinkBibliography turns links for URLs and DOIs in the bibliography on
// or off (default on).
func WithLinkBibliography(on bool) Option { return func(c *Config) { c.LinkBibliography = on } }

// WithSuppressBibliography leaves out the bibliography.
func WithSuppressBibliography(on bool) Option {
	return func(c *Config) { c.SuppressBibliography = on }
}

// WithReferenceSectionTitle adds a heading above the bibliography.
func WithReferenceSectionTitle(title string) Option {
	return func(c *Config) { c.ReferenceSectionTitle = title }
}

// WithNotesAfterPunctuation puts footnote references after the
// punctuation that follows a citation (default on).
func WithNotesAfterPunctuation(on bool) Option {
	return func(c *Config) { c.NotesAfterPunctuation = on }
}

// WithDisabled turns citation processing off.
func WithDisabled(on bool) Option { return func(c *Config) { c.Disabled = on } }

// WithWarnings sets the function that receives warnings.
func WithWarnings(warn func(error)) Option { return func(c *Config) { c.Warn = warn } }

var docOptionsKey = parser.NewContextKey()

// WithDocumentOptions sets options for the one document parsed with pc.
// They apply on top of the options given to New. This is how a caller
// such as Hugo passes a page's bibliography, style and front matter:
//
//	pc := parser.NewContext()
//	citation.WithDocumentOptions(pc, citation.WithItems(pageItems), citation.WithLocale("de-DE"))
//	md.Convert(src, &buf, parser.WithContext(pc))
func WithDocumentOptions(pc parser.Context, opts ...Option) {
	prev, _ := pc.Get(docOptionsKey).([]Option)
	pc.Set(docOptionsKey, append(prev[:len(prev):len(prev)], opts...))
	pc.Set(configKey, nil) // recompute the cached Config
}

// config returns the settings for the document parsed with pc.
func (e *Extender) config(pc parser.Context) Config {
	c := e.defaults
	if pc == nil {
		return c
	}
	opts, _ := pc.Get(docOptionsKey).([]Option)
	if len(opts) == 0 {
		return c
	}
	c.Nocite = append([]string(nil), c.Nocite...)
	for _, o := range opts {
		o(&c)
	}
	return c
}
