package citation

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// Priorities of the parts of the extension. The inline parser runs ahead
// of goldmark's link parser (200), so it sees "[@key]" before the link
// parser claims the "[", and ahead of Linkify.
const (
	parserPriority      = 150
	transformerPriority = 100
	rendererPriority    = 100
	// footnoteRendererPriority is lower than the footnote extension's
	// (500), so that its renderer, with the user's options, wins.
	footnoteRendererPriority = 1000
)

// Extender is the goldmark extension. It is safe for concurrent use: the
// options given to New are read-only, and each document gets its own
// citeproc Processor.
type Extender struct {
	defaults Config
}

// New returns the extension, with options that apply to all documents.
// Per-document options are set with WithDocumentOptions.
func New(opts ...Option) *Extender {
	c := defaultConfig()
	for _, o := range opts {
		o(&c)
	}
	return &Extender{defaults: c}
}

// Extend implements goldmark.Extender.
func (e *Extender) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithInlineParsers(util.Prioritized(&citationParser{e}, parserPriority)),
		parser.WithASTTransformers(util.Prioritized(&transformer{e}, transformerPriority)),
	)
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(&htmlRenderer{}, rendererPriority),
		// Note styles put citations in footnotes; this renders them if
		// the footnote extension is not used.
		util.Prioritized(extension.NewFootnoteHTMLRenderer(), footnoteRendererPriority),
	))
}

var configKey = parser.NewContextKey()

// cachedConfig returns the document's Config, computing it once per
// parser.Context.
func (e *Extender) cachedConfig(pc parser.Context) Config {
	if c, ok := pc.Get(configKey).(*Config); ok {
		return *c
	}
	c := e.config(pc)
	pc.Set(configKey, &c)
	return c
}
