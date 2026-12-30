// This file is added to Hugo's markup/goldmark package by ../build.sh. It wires goldmark-citeproc into Hugo: one
// extension for all pages, and per-page options from front matter.

package goldmark

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/front-matter/citeproc"
	citation "github.com/front-matter/goldmark-citeproc"
	"github.com/gohugoio/hugo/common/hmaps"
	"github.com/gohugoio/hugo/markup/converter"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/parser"
)

// newCitationExtension returns the extension shared by all pages. It is
// off unless a page turns it on (setCitationOptions), so "@name" on other
// pages stays text.
func newCitationExtension(_ converter.ProviderConfig) goldmark.Extender {
	return citation.New(citation.WithDisabled(true))
}

// setCitationOptions sets the citation options of one page from its front
// matter, using Pandoc's metadata keys.
func setCitationOptions(pc parser.Context, dctx converter.DocumentContext, pcfg converter.ProviderConfig) {
	doc, ok := dctx.Document.(interface{ Params() hmaps.Params })
	if !ok {
		return
	}
	name := dctx.Filename
	if name == "" {
		name = dctx.DocumentName
	}
	opts, err := citationOptions(doc.Params(), pcfg.Conf.WorkingDir(), func(err error) {
		pcfg.Logger.Warnf("citations: %s: %s", name, err)
	})
	if err != nil {
		pcfg.Logger.Errorf("citations: %s: %s", name, err)
		return
	}
	if opts == nil {
		return
	}
	opts = append(opts, citation.WithWarnings(func(err error) {
		pcfg.Logger.Warnf("citations: %s: %s", name, err)
	}))
	citation.WithDocumentOptions(pc, opts...)
}

// citationOptions maps front matter to options. It returns nil if the page
// doesn't use citations: it needs a bibliography, inline references, or
// citeproc: true.
// Paths are looked up in assets/, then in the project directory.
func citationOptions(params hmaps.Params, workDir string, warn func(error)) ([]citation.Option, error) {
	references := inlineReferences(params["references"])
	enabled := params["bibliography"] != nil || references != nil
	if v, ok := params["citeproc"].(bool); ok {
		enabled = v
	}
	if !enabled {
		return nil, nil
	}
	opts := []citation.Option{citation.WithDisabled(false)}

	var items *citeproc.Items
	if paths := stringList(params["bibliography"]); len(paths) > 0 {
		var err error
		if items, err = loadItems(workDir, paths, warn); err != nil {
			return nil, err
		}
	}
	if references != nil {
		inline, err := citation.ParseReferences(references)
		if err != nil {
			return nil, err
		}
		for _, w := range inline.Warnings() {
			warn(fmt.Errorf("references: %w", w))
		}
		// As in Pandoc, an inline reference replaces one of the files.
		items = citeproc.MergeItems(items, inline)
	}
	if items != nil {
		opts = append(opts, citation.WithItems(items))
	}
	if csl, ok := params["csl"].(string); ok && csl != "" {
		style, err := loadStyle(workDir, csl)
		if err != nil {
			return nil, err
		}
		opts = append(opts, citation.WithStyle(style))
	}
	if lang, ok := params["lang"].(string); ok && lang != "" {
		opts = append(opts, citation.WithLocale(localeTag(lang)))
	}
	if keys := nociteKeys(params["nocite"]); len(keys) > 0 {
		opts = append(opts, citation.WithNocite(keys...))
	}
	for key, opt := range map[string]func(bool) citation.Option{
		"link-citations":          citation.WithLinkCitations,
		"link-bibliography":       citation.WithLinkBibliography,
		"notes-after-punctuation": citation.WithNotesAfterPunctuation,
		"suppress-bibliography":   citation.WithSuppressBibliography,
	} {
		if v, ok := params[key].(bool); ok {
			opts = append(opts, opt(v))
		}
	}
	if title, ok := params["reference-section-title"].(string); ok && title != "" {
		opts = append(opts, citation.WithReferenceSectionTitle(title))
	}
	return opts, nil
}

// inlineReferences returns v, Pandoc's inline references, if it is a list
// that starts with a mapping with an id; another "references" key of a
// site is not ours.
func inlineReferences(v any) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice || rv.Len() == 0 {
		return nil
	}
	first := reflect.ValueOf(rv.Index(0).Interface())
	if first.Kind() != reflect.Map {
		return nil
	}
	for _, k := range first.MapKeys() {
		if strings.EqualFold(fmt.Sprint(k.Interface()), "id") {
			return v
		}
	}
	return nil
}

// stringList reads a front matter value that is a string or a list of
// strings.
func stringList(v any) []string {
	switch v := v.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []string:
		return v
	case []any:
		var out []string
		for _, e := range v {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

var nociteKeyRe = regexp.MustCompile(`@(\{[^}]+\}|[^\s,;]+)`)

// nociteKeys reads Pandoc's nocite, "@a, @b" or "@*", as keys.
func nociteKeys(v any) []string {
	var keys []string
	for _, s := range stringList(v) {
		for _, m := range nociteKeyRe.FindAllStringSubmatch(s, -1) {
			keys = append(keys, strings.Trim(m[1], "{}"))
		}
	}
	return keys
}

// localeTag turns a language code such as "en-us" or "de" into the tag of
// a CSL locale file ("en-US"; "de" is left for the style's default).
func localeTag(lang string) string {
	lang, region, ok := strings.Cut(strings.ReplaceAll(lang, "_", "-"), "-")
	if !ok {
		return strings.ToLower(lang)
	}
	return strings.ToLower(lang) + "-" + strings.ToUpper(region)
}

// resolve finds path in assets/, then in the project directory.
func resolve(workDir, path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}
	for _, dir := range []string{filepath.Join(workDir, "assets"), workDir} {
		p := filepath.Join(dir, filepath.FromSlash(path))
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("%q not found in assets/ or the project directory", path)
}

// loadStyle loads an embedded style by name ("apa"), or a .csl file.
func loadStyle(workDir, csl string) (*citeproc.Style, error) {
	if !strings.HasSuffix(csl, ".csl") && !strings.ContainsAny(csl, `/\`) {
		style, err := citeproc.LoadStyle(citeproc.Styles(), csl)
		if !errors.Is(err, citeproc.ErrUnknownStyle) {
			return style, err
		}
	}
	p, err := resolve(workDir, csl)
	if err != nil {
		return nil, fmt.Errorf("csl: %w", err)
	}
	// LoadStyle caches parsed styles by content.
	return citeproc.LoadStyle(os.DirFS(filepath.Dir(p)), filepath.Base(p))
}

// itemsCache holds parsed bibliographies, keyed by their files' paths,
// sizes and modification times, so each is parsed once per build and
// again only when it changes (hugo server).
var itemsCache sync.Map // string → *itemsEntry

type itemsEntry struct {
	once  sync.Once
	items *citeproc.Items
	err   error
}

// loadItems parses the files of a bibliography as one item set.
func loadItems(workDir string, paths []string, warn func(error)) (*citeproc.Items, error) {
	var files, key []string
	for _, path := range paths {
		p, err := resolve(workDir, path)
		if err != nil {
			return nil, fmt.Errorf("bibliography: %w", err)
		}
		fi, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("bibliography: %w", err)
		}
		files = append(files, p)
		key = append(key, fmt.Sprintf("%s:%d:%d", p, fi.Size(), fi.ModTime().UnixNano()))
	}
	v, _ := itemsCache.LoadOrStore(strings.Join(key, "|"), &itemsEntry{})
	e := v.(*itemsEntry)
	e.once.Do(func() {
		e.items, e.err = parseItems(files, warn)
	})
	return e.items, e.err
}

// parseItems parses CSL-JSON and CSL YAML (.yaml, .yml) files and joins
// them. As in Pandoc, the last file that has a key is used for it.
func parseItems(files []string, warn func(error)) (*citeproc.Items, error) {
	var sets []*citeproc.Items
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("bibliography: %w", err)
		}
		parse := citeproc.ParseItems
		switch strings.ToLower(filepath.Ext(p)) {
		case ".yaml", ".yml":
			parse = citation.ParseYAML
		}
		items, err := parse(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("bibliography %s: %w", p, err)
		}
		for _, w := range items.Warnings() {
			warn(fmt.Errorf("bibliography %s: %w", filepath.Base(p), w))
		}
		sets = append(sets, items)
	}
	if len(sets) == 1 {
		return sets[0], nil
	}
	return citeproc.MergeItems(sets...), nil
}
